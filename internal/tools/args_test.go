package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

var everything = policy.Policy{AllowVMs: []string{"lab"}, AllowInput: true, AllowPower: policy.Actions{All: true}, AllowCheckpoint: policy.Actions{All: true}, AllowExec: true}

// logged returns an audit log and a function that reads the records written so far.
func logged(t *testing.T) (*audit.Logger, func() []audit.Record) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	l, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l, func() (records []audit.Record) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(b)) {
			var r audit.Record
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				t.Fatal(err)
			}
			records = append(records, r)
		}
		return records
	}
}

func TestInvalidArguments(t *testing.T) {
	const secret = "s3cret"
	for _, c := range []struct {
		tool, args, want string
		vm               string // in the record
	}{
		{"vm_type", `{"vm":"lab","text":["s3cret"]}`, "text must be a text", "lab"},
		{"vm_type", `{"vm":"lab","text":"x","s3cret":1}`, "unknown argument; the tool takes: layout, slow, text, vm", "lab"},
		{"vm_type", `{"vm":"lab","text":"x","slow":"s3cret"}`, "slow must be true or false", "lab"},
		{"vm_type", `{"vm":"lab","text":"x","layout":"s3cret"}`, "layout must be one of: us, jp", "lab"},
		{"vm_type", `{"vm":["s3cret"],"text":"x"}`, "vm must be a text", ""},
		{"vm_type", `{"text":"s3cret"}`, "vm is required", ""},
		{"vm_type", `"s3cret"`, "the arguments must be a JSON object", ""},
		{"vm_type", `["s3cret"]`, "the arguments must be a JSON object", ""},
		{"vm_type", `null`, "vm is required", ""},
		{"vm_key", `{"vm":"lab","key":"a","layout":""}`, "layout must be one of: us, jp", "lab"},
		{"vm_mouse", `{"vm":"lab","action":"s3cret","x":1,"y":1}`, "action must be one of: move, click, double_click, right_click, scroll, drag", "lab"},
		{"vm_mouse", `{"vm":"lab","action":"click","x":-1,"y":1}`, "x must be an integer of 0 or more", "lab"},
		{"vm_mouse", `{"vm":"lab","action":"click","x":1,"y":1.5}`, "y must be an integer of 0 or more", "lab"},
		{"vm_mouse", `{"vm":"lab","action":"click","x":1,"y":1e300}`, "y must be an integer of 0 or more", "lab"},
		{"vm_mouse", `{"vm":"lab","action":"scroll","x":1,"y":1,"scroll":51}`, "scroll must be an integer from -50 to 50", "lab"},
		{"vm_power", `{"vm":"lab","action":"s3cret"}`, "action must be one of: start, shutdown, restart, turn_off, save, pause, resume", "lab"},
		{"vm_checkpoint_create", `{"vm":"lab","name":""}`, "name must be a text of 1 to 100 characters", "lab"},
		{"vm_checkpoint_create", `{"vm":"lab","name":"` + strings.Repeat("あ", 101) + `"}`, "name must be a text of 1 to 100 characters", "lab"},
		{"vm_exec", `{"vm":"lab","script":"s3cret","timeout_seconds":0}`, "timeout_seconds must be an integer from 1 to 600", "lab"},
		{"vm_exec", `{"vm":"lab","script":"s3cret","timeout_seconds":-1}`, "timeout_seconds must be an integer from 1 to 600", "lab"},
		{"vm_exec", `{"vm":"lab","script":"s3cret","timeout_seconds":601}`, "timeout_seconds must be an integer from 1 to 600", "lab"},
		{"vm_exec", `{"vm":"lab","script":"s3cret","timeout_seconds":null}`, "timeout_seconds must be an integer from 1 to 600", "lab"},
		{"vm_list", `{"s3cret":"s3cret"}`, "unknown argument; the tool takes none", ""},
		{"tweezers_help", `{"topic":"s3cret"}`, "topic must be one of: " + strings.Join(helpTopics, ", "), ""},
	} {
		t.Run(c.tool+" "+c.want, func(t *testing.T) {
			l, records := logged(t)
			f, m := &fake{}, &manager{}
			d := manageDeps(m, everything)
			d.Worker, d.Audit = f, l
			res, text := call(t, connect(t, d), c.tool, json.RawMessage(c.args))
			if !res.IsError || text != c.want {
				t.Errorf("got %q, want %q", text, c.want)
			}
			if len(f.calls)+len(m.calls) != 0 {
				t.Errorf("the worker was called: %+v %+v", f.calls, m.calls)
			}
			got := records()
			if len(got) != 1 || got[0].Tool != c.tool || got[0].VM != c.vm || got[0].Detail != "invalid arguments" || got[0].Error != c.want || got[0].Call == "" {
				t.Errorf("records: %+v", got)
			}
			if strings.Contains(text+got[0].Error+got[0].VM+got[0].Detail, secret) {
				t.Error("a value was quoted")
			}
		})
	}
}

// What only the SDK finds is refused without its error, which quotes the value.
func TestErrorOfTheSDK(t *testing.T) {
	l, records := logged(t)
	s := &server{mcp.NewServer(&mcp.Implementation{Name: "test"}, nil), Deps{}.offers, map[string]*jsonschema.Schema{}}
	addTool(s, &mcp.Tool{Name: "tool"}, func(context.Context, *mcp.CallToolRequest, screenshotIn) (*mcp.CallToolResult, any, error) {
		return nil, nil, errors.New("an error of the tool stays")
	})
	s.schemas["tool"] = &jsonschema.Schema{Properties: map[string]*jsonschema.Schema{"vm": {}, "wait": {}}}
	s.AddReceivingMiddleware(s.check(Deps{Audit: l}))
	ct, st := mcp.NewInMemoryTransports()
	if _, err := s.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	if res, text := call(t, cs, "tool", map[string]any{"vm": "lab", "wait": "s3cret"}); !res.IsError || text != errArguments.Error() {
		t.Errorf("got %q", text)
	}
	if res, text := call(t, cs, "tool", map[string]any{"vm": "lab"}); !res.IsError || text != "an error of the tool stays" {
		t.Errorf("got %q", text)
	}
	if got := records(); len(got) != 1 || got[0].Error != errArguments.Error() || got[0].VM != "lab" {
		t.Errorf("records: %+v", got)
	}
}

func TestTimeout(t *testing.T) {
	var got time.Duration
	d := manageDeps(&manager{}, everything)
	d.Exec = func(_ context.Context, _ worker.VM, s guest.Script, _ func()) (*guest.Result, error) {
		got = s.Timeout
		return &guest.Result{}, nil
	}
	cs := connect(t, d)
	for args, want := range map[string]time.Duration{
		`{"vm":"lab","script":"x"}`:                       defaultExecSeconds * time.Second,
		`{"vm":"lab","script":"x","timeout_seconds":1}`:   time.Second,
		`{"vm":"lab","script":"x","timeout_seconds":600}`: 600 * time.Second,
	} {
		if res, text := call(t, cs, "vm_exec", json.RawMessage(args)); res.IsError || got != want {
			t.Errorf("%s: %s, %s", args, got, text)
		}
	}
}

// What the schemas offer is what the tools accept.
func TestSchemasMatchTheTools(t *testing.T) {
	d, h, _ := deviceDeps()
	iso := testISO(t, t.TempDir())
	d.Policy.ISO = []string{filepath.Dir(iso)}
	c, _ := createDeps(t)
	d.Policy.AllowCreate, d.Policy.Templates, d.Policy.MaxVMs = true, c.Policy.Templates, 9
	h.create = c.Worker.(*createHost)
	d.Manage = h.create
	h.info.DVDs = []worker.DVD{{ID: "dvd", Path: iso}}
	d.Ready = func(context.Context, worker.VM) (bool, error) { return false, nil }
	cs := connect(t, d)
	list, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(list.Tools)
	if err != nil {
		t.Fatal(err)
	}
	var tools []struct {
		Name        string
		InputSchema *jsonschema.Schema
	}
	if err := json.Unmarshal(b, &tools); err != nil {
		t.Fatal(err)
	}
	base := map[string]map[string]any{
		"vm_type": {"vm": "lab", "text": "a"}, "vm_key": {"vm": "lab", "key": "a"}, "vm_mouse": {"vm": "lab", "x": 1, "y": 1, "action": "click", "scroll": 1},
		"vm_power": {"vm": "lab", "action": "start"}, "tweezers_help": {},
		"vm_create": {"name": "new", "template": "Win"},
	}
	var enums []string
	for _, tool := range tools {
		for name, p := range tool.InputSchema.Properties {
			if p.Enum == nil {
				continue
			}
			enums = append(enums, tool.Name+"."+name)
			for _, value := range p.Enum {
				args := map[string]any{name: value}
				if tool.Name == "vm_create" {
					h.create.vms = nil
				} else if strings.HasPrefix(tool.Name, "vm_") {
					args["vm"] = "lab"
				}
				h.state = "running"
				switch value {
				case "resume":
					h.state = "paused"
				case "off":
					h.state = "off"
				case "restarted":
					args["since"] = "2020-01-01T00:00:00Z"
				case "insert":
					args["iso"] = iso
				case "connect":
					args["switch"] = "new"
				case "dynamic", "static":
					args["memory_startup_mb"] = 512
				case "drag":
					args["to_x"], args["to_y"] = 0, 0
				}
				for k, v := range base[tool.Name] {
					if k != name {
						args[k] = v
					}
				}
				if res, text := call(t, cs, tool.Name, args); res.IsError {
					t.Errorf("%s refused %v: %s", tool.Name, args, text)
				}
			}
		}
		// A limit on these could make a client show the value in its own error.
		for _, name := range append([]string{"key"}, SecretArgs...) {
			if p := tool.InputSchema.Properties[name]; p != nil && (p.Enum != nil || p.MinLength != nil || p.MaxLength != nil || p.Pattern != "") {
				t.Errorf("%s has a limit on %s", tool.Name, name)
			}
		}
	}
	slices.Sort(enums)
	if want := []string{"tweezers_help.topic", "vm_configure.memory_mode", "vm_create.disk_mode", "vm_create.secure_boot", "vm_dvd.action", "vm_key.layout", "vm_mouse.action", "vm_network.action", "vm_power.action", "vm_type.layout", "vm_wait.until"}; !slices.Equal(enums, want) {
		t.Errorf("enums: %q", enums)
	}
}

// failing is a worker that fails at one operation.
type failing struct {
	fake
	op string
}

func (f *failing) Call(ctx context.Context, req worker.Request) (*worker.Response, error) {
	if req.Op == f.op {
		if req.Ended != nil {
			req.Ended()
		}
		return nil, errors.New("the VM is not running")
	}
	return f.fake.Call(ctx, req)
}

func TestFailuresAreRecorded(t *testing.T) {
	const unread = "the input was sent, but the screen could not be read: the VM is not running"
	const unreadJSON = `{"vm":"lab","sent":true,"screen_error":"the VM is not running"}`
	for _, c := range []struct {
		op, tool string
		args     map[string]any
		isError  bool
		want     string // error in the second record
	}{
		{"screen", "vm_screenshot", map[string]any{"vm": "lab"}, true, "the VM is not running"},
		{"screen", "vm_key", map[string]any{"vm": "lab", "key": "enter"}, false, unread},
		{"keys", "vm_key", map[string]any{"vm": "lab", "key": "enter"}, true, "the VM is not running"},
	} {
		l, records := logged(t)
		cs := connect(t, Deps{Worker: &failing{op: c.op}, Audit: l, Policy: everything})
		res, text := call(t, cs, c.tool, c.args)
		if res.IsError != c.isError || !strings.EqualFold(strings.TrimSuffix(text, unreadJSON), c.want) || strings.HasSuffix(text, unreadJSON) == res.IsError {
			t.Errorf("%s: error %v: %s", c.tool, res.IsError, text)
		}
		call(t, cs, "vm_list", nil)
		got := records()
		if len(got) != 3 {
			t.Fatalf("%s: records: %+v", c.tool, got)
		}
		if got[0].Error != "" || got[1].Error != c.want || got[1].VMID != labID || got[1].Detail != got[0].Detail {
			t.Errorf("%s: records: %+v", c.tool, got)
		}
		if got[0].Call != got[1].Call || got[1].Call == got[2].Call || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9]+$`).MatchString(got[0].Call) {
			t.Errorf("%s: calls: %+v", c.tool, got)
		}
	}
}

func TestUnknownTool(t *testing.T) {
	if _, err := connect(t, Deps{Worker: &fake{}}).CallTool(t.Context(), &mcp.CallToolParams{Name: "nope"}); err == nil {
		t.Error("no error")
	}
}
