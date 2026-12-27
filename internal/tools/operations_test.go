package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

// slowHost runs operations that end when the test lets them.
type slowHost struct {
	begin chan struct{} // a value lets one operation leave the queue
	end   chan error    // a value ends one operation
}

func newSlowHost() *slowHost {
	return &slowHost{begin: make(chan struct{}, 100), end: make(chan error)}
}

func (h *slowHost) work(ctx context.Context, watch func(int)) error {
	select {
	case <-h.begin:
	case <-ctx.Done():
		return ctx.Err()
	}
	watch(-1)
	select {
	case err := <-h.end:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *slowHost) Call(ctx context.Context, req worker.Request) (*worker.Response, error) {
	if err := h.work(ctx, func(int) { req.Watch(-1); req.Watch(50) }); err != nil {
		return nil, err
	}
	return (&manager{}).Call(ctx, req)
}

func (h *slowHost) exec(ctx context.Context, _ worker.VM, script guest.Script, started func()) (*guest.Result, error) {
	if err := h.work(ctx, func(int) { started() }); err != nil {
		return nil, err
	}
	return &guest.Result{Stdout: "output of " + script.Text}, nil
}

func slowDeps(h *slowHost, answerWithin time.Duration) Deps {
	d := manageDeps(nil, everything)
	d.Manage, d.Exec, d.AnswerWithin = h, h.exec, answerWithin
	return d
}

// callJSON calls a tool and decodes its structured result.
func callJSON(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (operationResult, *mcp.CallToolResult, string) {
	t.Helper()
	res, text := call(t, cs, tool, args)
	var out operationResult
	if !res.IsError {
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("%s: %v: %s", tool, err, b)
		}
	}
	return out, res, text
}

func status(t *testing.T, cs *mcp.ClientSession, id string, wait bool) (operationResult, *mcp.CallToolResult, string) {
	t.Helper()
	return callJSON(t, cs, "vm_operation_status", map[string]any{"operation": id, "wait": wait})
}

// The result of an operation is the same, whether the call returned it or vm_operation_status did.
func TestLongOperations(t *testing.T) {
	const secret = "s3cret"
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"vm_power", map[string]any{"vm": "lab", "action": "shutdown"}},
		{"vm_checkpoint_create", map[string]any{"vm": "lab", "name": "x"}},
		{"vm_checkpoint_apply", map[string]any{"vm": "lab", "checkpoint": "mine"}},
		{"vm_checkpoint_delete", map[string]any{"vm": "lab", "checkpoint": "mine"}},
		{"vm_exec", map[string]any{"vm": "lab", "script": secret}},
	} {
		for _, fail := range []error{nil, errors.New("it went wrong")} {
			t.Run(fmt.Sprint(c.tool, " ", fail), func(t *testing.T) {
				quick := newSlowHost()
				quick.begin <- struct{}{}
				go func() { quick.end <- fail }()
				want, wantRes, wantText := callJSON(t, connect(t, slowDeps(quick, time.Minute)), c.tool, c.args)
				if want.Operation != "" || (want.State != "done") != (fail != nil) {
					t.Fatalf("quick: %+v, %s", want, wantText)
				}

				h := newSlowHost()
				d := slowDeps(h, 100*time.Millisecond)
				l, records := logged(t)
				d.Audit = l
				cs := connect(t, d)
				out, _, text := callJSON(t, cs, c.tool, c.args)
				id := out.Operation
				if out.State != "waiting" || id == "" || out.Elapsed == nil || out.Percent != nil || !strings.Contains(text, id) {
					t.Fatalf("the call returned %+v, %s", out, text)
				}
				h.begin <- struct{}{}
				for out.State == "waiting" {
					out, _, _ = status(t, cs, id, false)
				}
				if out.State != "running" || out.Operation != id || out.Tool != c.tool || out.VM != "lab" || (out.Percent != nil) != (c.tool != "vm_exec") {
					t.Errorf("running: %+v", out)
				}
				if out, _, _ = status(t, cs, id, true); out.State != "running" {
					t.Errorf("after waiting: %+v", out)
				}
				h.end <- fail
				for range 2 { // the result stays
					got, res, text := status(t, cs, id, true)
					if res.IsError != wantRes.IsError || res.IsError && text != wantText {
						t.Errorf("status: %s, want %s", text, wantText)
					}
					got.Operation, got.Tool, got.VM = "", "", ""
					a, _ := json.Marshal(got)
					b, _ := json.Marshal(want)
					if string(a) != string(b) {
						t.Errorf("status: %s, want %s", a, b)
					}
				}
				lines, failures := records(), 0
				for _, r := range lines {
					if r.Error != "" {
						failures++
						if r.Call != id || r.Tool != c.tool || r.Error != fail.Error() {
							t.Errorf("record of the failure: %+v", r)
						}
					}
					if r.Tool == "vm_operation_status" && (r.Detail != id || r.VMID != labID) {
						t.Errorf("record: %+v", r)
					}
					if strings.Contains(fmt.Sprint(r), secret) {
						t.Errorf("a script was recorded: %+v", r)
					}
				}
				if (failures == 1) != (fail != nil) || lines[0].Call != id {
					t.Errorf("records: %+v", lines)
				}
			})
		}
	}
}

// The state names the VM, also when the agent passed its ID.
func TestStatusNamesTheVM(t *testing.T) {
	cs := connect(t, slowDeps(newSlowHost(), time.Millisecond))
	out, _, _ := callJSON(t, cs, "vm_exec", map[string]any{"vm": labID, "script": "x"})
	if got, _, text := status(t, cs, out.Operation, false); got.VM != "lab" {
		t.Errorf("status: %s", text)
	}
}

// waitFor returns the state of an operation once it is the wanted one.
func waitFor(t *testing.T, cs *mcp.ClientSession, id, state string) {
	t.Helper()
	for range 1000 {
		if out, _, _ := status(t, cs, id, false); out.State == state {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("%s did not reach the state %s", id, state)
}

func TestCancelOperation(t *testing.T) {
	h := newSlowHost()
	cs := connect(t, slowDeps(h, 50*time.Millisecond))
	script := map[string]any{"vm": "lab", "script": "x"}
	stop := func(id string) (bool, string) {
		res, text := call(t, cs, "vm_operation_cancel", map[string]any{"operation": id})
		return !res.IsError, text
	}
	for _, state := range []string{"waiting", "running"} {
		out, _, _ := callJSON(t, cs, "vm_exec", script)
		if state == "running" {
			h.begin <- struct{}{}
			waitFor(t, cs, out.Operation, state)
		}
		if ok, text := stop(out.Operation); !ok || !strings.Contains(text, "was stopped") {
			t.Errorf("%s: %s", state, text)
		}
		if _, res, text := status(t, cs, out.Operation, true); !res.IsError || text != errStopped.Error() {
			t.Errorf("%s: status %s", state, text)
		}
		if ok, text := stop(out.Operation); ok || text != errEnded.Error() {
			t.Errorf("%s: second time: %s", state, text)
		}
	}

	power, _, _ := callJSON(t, cs, "vm_power", map[string]any{"vm": "lab", "action": "start"})
	if ok, text := stop(power.Operation); ok || !strings.Contains(text, "only vm_exec") {
		t.Errorf("vm_power: %s", text)
	}
	h.begin <- struct{}{}
	h.end <- nil
	if out, _, _ := status(t, cs, power.Operation, true); out.State != "done" {
		t.Errorf("vm_power: %+v", out)
	}
	if ok, text := stop("s3cret"); ok || strings.Contains(text, "s3cret") {
		t.Errorf("unknown: %s", text)
	}
	if _, res, text := status(t, cs, "s3cret", true); !res.IsError || strings.Contains(text, "s3cret") {
		t.Errorf("unknown: %s", text)
	}
}

// Before its number is returned, an operation ends with its call.
func TestCanceledCallEndsTheScript(t *testing.T) {
	h := newSlowHost()
	h.begin <- struct{}{}
	d := slowDeps(h, time.Minute)
	ended := make(chan error, 1)
	d.Exec = func(ctx context.Context, vm worker.VM, s guest.Script, started func()) (*guest.Result, error) {
		_, err := h.exec(ctx, vm, s, started)
		ended <- err
		return nil, err
	}
	cs := connect(t, d)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "vm_exec", Arguments: map[string]any{"vm": "lab", "script": "x"}}); err == nil {
		t.Error("the call succeeded")
	}
	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the script ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the script goes on")
	}
}

// After that it goes on when the connection ends, and another connection can read the result.
func TestOperationOutlivesTheConnection(t *testing.T) {
	h := newSlowHost()
	h.begin <- struct{}{}
	server := NewServer(slowDeps(h, 50*time.Millisecond))
	open := func() *mcp.ClientSession {
		ct, st := mcp.NewInMemoryTransports()
		if _, err := server.Connect(t.Context(), st, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		return cs
	}
	first := open()
	out, _, _ := callJSON(t, first, "vm_exec", map[string]any{"vm": "lab", "script": "x"})
	first.Close()
	second := open()
	defer second.Close()
	h.end <- nil
	got, res, text := status(t, second, out.Operation, true)
	if res.IsError || got.State != "done" || got.Stdout == nil || *got.Stdout != "output of x" {
		t.Errorf("%s", text)
	}
}

func TestOperationLimits(t *testing.T) {
	h := newSlowHost()
	d := slowDeps(h, time.Millisecond)
	d.ops = newOperations()
	d.ops.keep = 300 * time.Millisecond
	var ids []string
	exec := func() (execOut, error) {
		_, out, err := d.exec(t.Context(), nil, execIn{VM: "lab", Script: "x"})
		return out, err
	}
	for range maxUnfinished {
		out, err := exec()
		if err != nil || out.Operation == "" {
			t.Fatalf("%+v, %v", out, err)
		}
		ids = append(ids, out.Operation)
	}
	if _, err := exec(); err == nil || !strings.Contains(err.Error(), "20 operations are not finished") {
		t.Errorf("one more: %v", err)
	}
	end := func() {
		h.begin <- struct{}{}
		h.end <- nil
	}
	for range maxUnfinished {
		end()
	}
	// The operation that ends last pushes the oldest result out.
	known := func() (n int) {
		for _, id := range ids {
			if _, err := d.ops.find(id); err == nil {
				n++
			}
		}
		return n
	}
	out, err := exec()
	if err != nil {
		t.Fatal(err)
	}
	last, err := d.ops.find(out.Operation)
	if err != nil {
		t.Fatal(err)
	}
	end()
	<-last.done
	if n := known(); n != maxResults-1 {
		t.Errorf("%d older results are kept, want %d", n, maxResults-1)
	}
	// The time limits of all results end at about the same time, in any order.
	ids = append(ids, out.Operation)
	for range 100 {
		if known() == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if known() != 0 {
		t.Errorf("results are kept for longer than %s", d.ops.keep)
	}
}

func TestProgressNotifications(t *testing.T) {
	h := newSlowHost()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := NewServer(slowDeps(h, 300*time.Millisecond)).Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []*mcp.ProgressNotificationParams
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, &mcp.ClientOptions{
		ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, r.Params)
		},
	}).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	time.AfterFunc(100*time.Millisecond, func() { h.begin <- struct{}{} })
	params := &mcp.CallToolParams{Name: "vm_power", Arguments: map[string]any{"vm": "lab", "action": "start"}}
	params.SetProgressToken("p")
	res, err := cs.CallTool(t.Context(), params)
	if err != nil || res.IsError {
		t.Fatalf("%+v, %v", res, err)
	}
	out, _, _ := callJSON(t, cs, "vm_power", map[string]any{"vm": "lab", "action": "start"}) // asks for no progress
	if out.State != "waiting" {
		t.Errorf("%+v", out)
	}
	mu.Lock()
	defer mu.Unlock()
	var texts []string
	for i, p := range got {
		if p.ProgressToken != "p" || i > 0 && p.Progress <= got[i-1].Progress {
			t.Errorf("notification %d: %+v", i, p)
		}
		texts = append(texts, p.Message)
	}
	all := strings.Join(texts, "|")
	if len(got) < 4 || len(got) > progressSteps || !strings.HasPrefix(all, "waiting for its turn|") || !strings.HasSuffix(all, "|running in Hyper-V: 50%") {
		t.Errorf("notifications: %s", all)
	}
}

// Listing checkpoints does not wait for a long operation, which occupies Manage.
func TestListWhileAnOperationRuns(t *testing.T) {
	cs := connect(t, slowDeps(newSlowHost(), 50*time.Millisecond))
	callJSON(t, cs, "vm_checkpoint_create", map[string]any{"vm": "lab", "name": "x"})
	if res, text := call(t, cs, "vm_checkpoint_list", map[string]any{"vm": "lab"}); res.IsError || !strings.Contains(text, `"mine"`) {
		t.Errorf("vm_checkpoint_list: %s", text)
	}
}

func TestCancelNeedsPermission(t *testing.T) {
	d := slowDeps(newSlowHost(), time.Millisecond)
	d.ops = newOperations()
	_, out, err := d.exec(t.Context(), nil, execIn{VM: "lab", Script: "x"})
	if err != nil {
		t.Fatal(err)
	}
	d.Policy = policy.Policy{AllowVMs: []string{"lab"}}
	if _, _, err := d.operationCancel(t.Context(), nil, cancelIn{out.Operation}); err == nil || !strings.Contains(err.Error(), "--allow-exec") {
		t.Errorf("err = %v", err)
	}
}
