package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/session"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/tools"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const secret = "Pa55word"

func TestWaitTimeout(t *testing.T) {
	var out bytes.Buffer
	c := newCall(IO{Out: &out})
	*c.field = "reached"
	res := &mcp.CallToolResult{StructuredContent: map[string]any{"reached": false, "state": "off"}}
	if code, err := c.print(res); code != 3 || err != nil || out.String() != "false\n" {
		t.Errorf("got %d, %v, %q", code, err, out.String())
	}
}

// host stands in for the worker and the guest, and keeps what reaches them.
type host struct {
	mu       sync.Mutex
	requests []worker.Request
	scripts  []string
	release  chan struct{} // ends the script "slow"
}

func (h *host) Call(_ context.Context, req worker.Request) (*worker.Response, error) {
	if req.Ended != nil {
		defer req.Ended()
		req.Ended = nil
	}
	switch req.Op {
	case "list":
		return &worker.Response{VMs: []worker.VM{{ID: "id-1", Name: "lab", State: "running"}, {ID: "id-2", Name: "prod", State: "running"}}}, nil
	case "status":
		return &worker.Response{Status: &worker.Status{State: "running"}}, nil
	case "screen":
		return &worker.Response{Screen: &worker.Screen{Width: 1, Height: 1, RGB565: []byte{0, 0}, Settled: true}}, nil
	}
	h.requests = append(h.requests, req)
	return &worker.Response{}, nil
}

func (h *host) exec(_ context.Context, _ worker.VM, script guest.Script, started func()) (*guest.Result, error) {
	h.mu.Lock()
	h.scripts = append(h.scripts, script.Text)
	h.mu.Unlock()
	switch script.Text {
	case "fail":
		return nil, errors.New("the guest refused")
	case "slow":
		started()
		<-h.release
	}
	return &guest.Result{Stdout: "<テスト>\n"}, nil
}

// serve runs a session with the tools of tweezers for the VM "lab". It returns the host and the audit log.
func serve(t *testing.T, name string, p policy.Policy) (*host, string) {
	t.Helper()
	if os.Getenv(session.EnvDir) == "" {
		dir, err := os.MkdirTemp("", "tw") // t.TempDir is too long for a socket
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		t.Setenv(session.EnvDir, filepath.Join(dir, "s"))
	}
	log := filepath.Join(t.TempDir(), "audit.jsonl")
	logger, err := audit.Open(log)
	if err != nil {
		t.Fatal(err)
	}
	h := &host{release: make(chan struct{})}
	p.AllowVMs = []string{"lab"}
	server := tools.NewServer(tools.Deps{Worker: h, Manage: h, Exec: h.exec, Policy: p, Audit: logger, AnswerWithin: time.Second})
	ctx, cancel := context.WithCancel(context.Background())
	ready, ended := make(chan struct{}), make(chan error, 1)
	go func() { ended <- session.Serve(ctx, session.State{Name: name}, server, func() { close(ready) }) }()
	select {
	case <-ready:
	case err := <-ended:
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Error("the session did not end")
		}
		logger.Close()
	})
	return h, log
}

// tweezers runs "tweezers call" or "tweezers tools".
func tweezers(stdin string, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	std := IO{In: strings.NewReader(stdin), Out: &out, Err: &errOut}
	if args[0] == "tools" {
		code = Tools(args[1:], std)
	} else {
		code = Call(args[1:], std)
	}
	return code, out.String(), errOut.String()
}

func write(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSecretsReachOnlyTheGuest(t *testing.T) {
	h, log := serve(t, "default", policy.Policy{AllowInput: true, AllowExec: true})
	var printed strings.Builder
	run := func(wantCode int, stdin string, args ...string) {
		t.Helper()
		code, out, errOut := tweezers(stdin, args...)
		printed.WriteString(out + errOut)
		if code != wantCode {
			t.Errorf("%q: exit code %d, want %d: %s", args, code, wantCode, errOut)
		}
	}
	// A line ending and a byte order mark, which PowerShell adds, are not typed.
	run(0, "", "call", "vm_type", "vm=lab", "text=@"+write(t, "\ufeff"+secret+"\r\n"))
	run(0, secret+"\n", "call", "vm_type", "text=@-", "vm=lab")
	run(0, `{"vm":"lab","text":"`+secret+`"}`, "call", "vm_type", "--json", "-")
	run(0, "", "call", "vm_exec", "vm=lab", "script=@"+write(t, "echo "+secret+"\r\n"))
	run(0, "echo "+secret, "call", "vm_exec", "vm=lab", "script=@-")
	run(1, "fail", "call", "vm_exec", "vm=lab", "script=@-")
	reached := len(h.requests)

	for _, args := range [][]string{
		{"vm_type", "vm=lab", "text=" + secret},
		{"vm_type", "vm=lab", "text=@@" + secret},
		{"vm_type", "vm=lab", "text=@" + secret}, // a password that starts with @
		{"vm_exec", "vm=lab", "script=" + secret},
		{"vm_type", "vm=lab", secret},
		{"vm_type", "vm=lab", secret + "=1"},
		{"vm_type", "vm=lab", "--" + secret},
		{"vm_type", "vm=lab", "--json=" + secret},
		{secret, "vm=lab"},
		{"vm_mouse", "vm=lab", "action=click", "x=" + secret, "y=1"},
		{"vm_screenshot", "vm=lab", "wait=" + secret},
		{"vm_exec", "vm=lab", "--field", secret, "script=@-"},
		{"vm_screenshot", "vm=lab", "--image", secret + `\` + secret + ".png"},
	} {
		run(2, "x", append([]string{"call"}, args...)...)
	}
	for _, object := range []string{`{"vm":"lab","` + secret + `":1}`, `{"vm":"lab","text":["` + secret + `"]}`, `"` + secret + `"`, `{"text":"` + secret + `"}`, "null", secret} {
		run(2, object, "call", "vm_type", "--json", "-")
	}
	run(2, "", "tools", secret)

	if len(h.requests) != reached || len(h.scripts) != 3 {
		t.Errorf("a wrong command line reached the host: %+v, %q", h.requests, h.scripts)
	}
	for _, r := range h.requests {
		if r.Text != secret {
			t.Errorf("typed %q", r.Text)
		}
	}
	if h.scripts[0] != "echo "+secret+"\r\n" || h.scripts[1] != "echo "+secret {
		t.Errorf("scripts: %q", h.scripts)
	}
	b, err := os.ReadFile(log)
	if err != nil || len(b) == 0 {
		t.Fatalf("audit log: %v", err)
	}
	if strings.Contains(string(b), secret) || strings.Contains(printed.String(), secret) {
		t.Errorf("a secret was written:\n%s\n%s", &printed, b)
	}
}

// The arguments that must not be on a command line are found by their names.
func TestSecretArgsExist(t *testing.T) {
	serve(t, "default", policy.Policy{})
	_, out, _ := tweezers("", "tools", "--schema", "vm_type", "vm_exec")
	var list []struct {
		Name        string
		InputSchema struct{ Properties map[string]any }
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list) != 2 {
		t.Fatalf("%v: %s", err, out)
	}
	for _, tool := range list {
		want := map[string]string{"vm_type": "text", "vm_exec": "script"}[tool.Name]
		if tool.InputSchema.Properties[want] == nil || !slices.Contains(tools.SecretArgs, want) {
			t.Errorf("%s has no secret argument %s", tool.Name, want)
		}
	}
}

func TestPolicyAndAuditLog(t *testing.T) {
	h, log := serve(t, "default", policy.Policy{AllowInput: true})
	for _, c := range []struct {
		code int
		want string
		args []string
	}{
		{0, "", []string{"vm_key", "vm=LAB", "key=ctrl+=", "layout=us"}},
		{1, "does not exist or is not allowed", []string{"vm_key", "vm=prod", "key=enter"}},
		{1, "--allow-power", []string{"vm_power", "vm=lab", "action=start"}},
		{1, "--allow-exec", []string{"vm_exec", "vm=lab", "script=@-"}},
		{1, "--allow-checkpoint", []string{"vm_checkpoint_list", "vm=lab"}},
	} {
		if code, _, errOut := tweezers("x", append([]string{"call"}, c.args...)...); code != c.code || !strings.Contains(errOut, c.want) {
			t.Errorf("%q: exit code %d, %s", c.args, code, errOut)
		}
	}
	if len(h.requests) != 1 || h.requests[0].Op != "keys" || h.requests[0].Scancode != 0x0D || h.requests[0].VM != "id-1" {
		t.Errorf("the host got %+v", h.requests)
	}
	b, _ := os.ReadFile(log)
	var got []string
	for line := range strings.Lines(string(b)) {
		var r audit.Record
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		refused := ""
		if r.Error != "" {
			refused = " refused"
		}
		got = append(got, r.Tool+" "+r.VM+" "+r.VMID+refused)
	}
	want := []string{"vm_key LAB id-1", "vm_key prod  refused", "vm_power lab  refused", "vm_exec lab  refused", "vm_checkpoint_list lab  refused"}
	if !slices.Equal(got, want) {
		t.Errorf("audit log:\n  got  %q\n  want %q", got, want)
	}
}

func TestResults(t *testing.T) {
	serve(t, "default", policy.Policy{AllowInput: true, AllowExec: true, AllowPower: policy.Actions{Names: []string{"start"}}})
	images := filepath.Join(os.Getenv(session.EnvDir), "default.images")
	own := filepath.Join(t.TempDir(), "own.png")
	if err := os.WriteFile(own, []byte("an older image that is longer than the new one ..............................................."), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		code   int
		out    string
		errOut string
		args   []string
	}{
		{0, `{"hidden":1,"permitted":{"checkpoint":[],"copy_from":[],"copy_limit_mb":1024,"copy_to":[],"create":false,"create_max_cpu":0,"create_max_memory_mb":0,"exec":true,"input":true,"iso":[],"max_cpu":0,"max_disk_gb":0,"max_memory_mb":0,"max_vms":0,"power":["start"],"switches":[],"templates":[]},"vms":[{"id":"id-1","name":"lab","state":"running"}]}` + "\n", "", []string{"vm_list"}},
		{0, "1\n", "", []string{"vm_list", "--field", "hidden"}},
		{0, "true\n", "", []string{"vm_wait", "vm=lab", "until=running", "--field", "reached"}},
		{0, `{"checkpoint":[],"copy_from":[],"copy_limit_mb":1024,"copy_to":[],"create":false,"create_max_cpu":0,"create_max_memory_mb":0,"exec":true,"input":true,"iso":[],"max_cpu":0,"max_disk_gb":0,"max_memory_mb":0,"max_vms":0,"power":["start"],"switches":[],"templates":[]}` + "\n", "", []string{"vm_list", "--field=permitted"}},
		{0, "<テスト>\n", "", []string{"vm_exec", "vm=lab", "script=@-", "timeout_seconds=5", "--field", "stdout"}},
		{0, "", "", []string{"vm_exec", "vm=lab", "script=@-", "--field", "stderr"}},
		{0, `{"failed":false,"state":"done","stdout":"<テスト>\n"}` + "\n", "", []string{"vm_exec", "vm=lab", "script=@-"}},
		{0, "lab: 1x1 pixels\nimage: " + filepath.Join(images, "0001.png") + "\n", "", []string{"vm_screenshot", "vm=lab", "wait=true"}},
		{0, "lab: 1x1 pixels\nimage: " + filepath.Join(images, "0002.png") + "\n", "", []string{"vm_mouse", "vm=lab", "action=click", "x=0", "y=0"}},
		{0, "lab: 1x1 pixels\nimage: " + own + "\n", "", []string{"vm_key", "vm=lab", "key=enter", "--image", own}},
		{0, "true\n", "image: " + filepath.Join(images, "0003.png"), []string{"vm_mouse", "vm=lab", "action=click", "x=0", "y=0", "--field", "settled"}},
		{0, "1\n", "image: " + own, []string{"vm_screenshot", "vm=lab", "--field", "width", "--image", own}},
		{0, "", "image: ", []string{"vm_screenshot", "vm=lab", "--field", "settled"}},
		{0, "The VM is running; the guest may still be starting.\n", "", []string{"vm_power", "vm=lab", "action=start"}},
		{0, "done\n", "", []string{"vm_power", "vm=lab", "action=start", "--field", "state"}},
		{0, "", "", []string{"vm_power", "vm=lab", "action=start", "--field", "operation"}},
		{2, "", "no such value", []string{"vm_power", "vm=lab", "action=start", "--field", "stdout"}},
		{2, "", "timeout_seconds must be an integer from 1 to 600", []string{"vm_exec", "vm=lab", "script=@-", "timeout_seconds=0"}},
		{2, "", "timeout_seconds must be an integer from 1 to 600", []string{"vm_exec", "vm=lab", "script=@-", "timeout_seconds=601"}},
		{0, "<テスト>\n", "", []string{"vm_exec", "vm=lab", "script=@-", "timeout_seconds=600", "--field", "stdout"}},
		{2, "", "x must be an integer of 0 or more", []string{"vm_mouse", "--json", write(t, `{"vm":"lab","action":"click","x":1.5,"y":0}`)}},
		{2, "", "y is required", []string{"vm_mouse", "vm=lab", "action=click", "x=0"}},
		{2, "", "vm is given more than once", []string{"vm_screenshot", "vm=lab", "vm=lab"}},
		{2, "", "only once", []string{"vm_exec", "vm=@-", "script=@-"}},
		{2, "", "comes before", []string{"vm=lab", "vm_screenshot"}},
		{2, "", "no such value", []string{"vm_screenshot", "vm=lab", "--field", "stdout"}},
		{2, "", "folder does not exist", []string{"vm_screenshot", "vm=lab", "--image", filepath.Join(images, "x", "y.png")}},
		{2, "", "this is a folder", []string{"vm_screenshot", "vm=lab", "--image", images}},
	} {
		code, out, errOut := tweezers("x", append([]string{"call"}, c.args...)...)
		if code != c.code || out != c.out || !strings.Contains(errOut, c.errOut) || c.errOut == "" && errOut != "" {
			t.Errorf("%q: exit code %d\n  %q\n  %q\nwant %q", c.args, code, out, errOut, c.out)
		}
	}
	for _, path := range []string{filepath.Join(images, "0001.png"), own} {
		if b, err := os.ReadFile(path); err != nil || !bytes.HasPrefix(b, []byte("\x89PNG")) || !bytes.HasSuffix(b, []byte("IEND\xaeB`\x82")) {
			t.Errorf("%s is not a PNG image: %v", path, err)
		}
	}
	if code, out, errOut := tweezers("", "call", "tweezers_help", "topic=limits", "--image", own); code != 0 || !strings.Contains(out, "# Limits") || !strings.Contains(errOut, "no image") {
		t.Errorf("--image without an image: exit code %d, %s", code, errOut)
	}
}

// An operation that goes on is told apart from one that returned nothing.
func TestUnfinishedOperation(t *testing.T) {
	h, _ := serve(t, "default", policy.Policy{AllowExec: true})
	type result struct {
		code        int
		out, errOut string
	}
	results := make([]result, 3)
	var wg sync.WaitGroup
	for i, field := range []string{"", "operation", "stdout"} {
		wg.Go(func() {
			args := []string{"call", "vm_exec", "vm=lab", "script=@-"}
			if field != "" {
				args = append(args, "--field", field)
			}
			code, out, errOut := tweezers("slow", args...)
			results[i] = result{code, out, errOut}
		})
	}
	wg.Wait()
	var number struct{ Operation, State string }
	if r := results[0]; r.code != ExitUnfinished || r.errOut != "" || json.Unmarshal([]byte(r.out), &number) != nil || number.State != "running" || number.Operation == "" {
		t.Errorf("no field: %+v", r)
	}
	if r := results[1]; r.code != ExitUnfinished || r.errOut != "" || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9]+\n$`).MatchString(r.out) {
		t.Errorf("operation: %+v", r)
	}
	if r := results[2]; r.code != ExitUnfinished || r.out != "" || json.Unmarshal([]byte(r.errOut), &number) != nil || number.Operation == "" {
		t.Errorf("stdout: %+v", r)
	}
	id := "operation=" + strings.TrimSpace(results[1].out)
	if code, out, errOut := tweezers("", "call", "vm_operation_status", id, "--field", "state"); code != ExitUnfinished || out != "running\n" || errOut != "" {
		t.Errorf("status: exit code %d, %q, %q", code, out, errOut)
	}
	close(h.release)
	if code, out, errOut := tweezers("", "call", "vm_operation_status", id, "wait=true", "--field", "stdout"); code != 0 || out != "<テスト>\n" || errOut != "" {
		t.Errorf("finished: exit code %d, %q, %q", code, out, errOut)
	}
	if code, _, errOut := tweezers("", "call", "vm_operation_cancel", id); code != ExitFailure || !strings.Contains(errOut, "has ended already") {
		t.Errorf("cancel: exit code %d, %q", code, errOut)
	}
}

// Every tool can be called from the shell.
func TestEveryToolHasTypesOfTheCommandLine(t *testing.T) {
	serve(t, "default", policy.Policy{})
	_, out, _ := tweezers("", "tools", "--schema")
	var list []struct {
		Name        string
		InputSchema struct {
			Properties map[string]struct{ Type any }
		}
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list) < 14 {
		t.Fatalf("%v: %d tools", err, len(list))
	}
	for _, tool := range list {
		for name, p := range tool.InputSchema.Properties {
			if p.Type != "string" && p.Type != "integer" && p.Type != "boolean" {
				t.Errorf("%s: %s has the type %v, which convert does not know", tool.Name, name, p.Type)
			}
		}
	}
	if _, out, _ := tweezers("", "tools"); strings.Count(out, "\n") != len(list) || !strings.Contains(out, "vm_type               Type text into a VM as keystrokes.\n") {
		t.Errorf("tools: %s", out)
	}
	if _, out, _ := tweezers("", "tools", "--instructions"); !strings.Contains(out, "vm_list") {
		t.Errorf("instructions: %s", out)
	}
}

func TestSessions(t *testing.T) {
	t.Setenv(session.EnvDir, "")
	os.Unsetenv(session.EnvDir)
	serve(t, "a", policy.Policy{AllowInput: true})
	serve(t, "b", policy.Policy{})
	for name, code := range map[string]int{"a": 0, "b": 1, "c": ExitNoSession} {
		if got, _, errOut := tweezers("", "call", "vm_key", "--session", name, "vm=lab", "key=enter"); got != code {
			t.Errorf("session %s: exit code %d: %s", name, got, errOut)
		}
	}
	if code, _, _ := tweezers("", "tools"); code != ExitNoSession {
		t.Errorf("tools without a session: exit code %d", code)
	}
	t.Setenv(session.EnvName, "a")
	if code, _, errOut := tweezers("", "call", "vm_key", "vm=lab", "key=enter"); code != 0 {
		t.Errorf("session of the environment variable: exit code %d: %s", code, errOut)
	}
}

func TestLostConnection(t *testing.T) {
	dir, err := os.MkdirTemp("", "tw")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv(session.EnvDir, filepath.Join(dir, "s"))
	server := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	mcp.AddTool(server, &mcp.Tool{Name: "end"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		cancel()
		<-ctx.Done()
		time.Sleep(200 * time.Millisecond)
		return nil, nil, nil
	})
	ready, ended := make(chan struct{}), make(chan error, 1)
	go func() { ended <- session.Serve(ctx, session.State{Name: "default"}, server, func() { close(ready) }) }()
	<-ready
	if code, _, errOut := tweezers("", "call", "end"); code != ExitNoSession || !strings.Contains(errOut, "lost") {
		t.Errorf("exit code %d: %s", code, errOut)
	}
	if err := <-ended; err != nil {
		t.Error(err)
	}
}
