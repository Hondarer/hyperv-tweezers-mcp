package tools

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const labID, prodID = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0", "11111111-2222-3333-4444-555555555555"

type fake struct{ calls []worker.Request }

func (f *fake) Call(_ context.Context, req worker.Request) (*worker.Response, error) {
	if req.Ended != nil {
		defer req.Ended()
		req.Ended = nil // the tests compare the requests
	}
	f.calls = append(f.calls, req)
	switch req.Op {
	case "list":
		return &worker.Response{VMs: []worker.VM{{ID: labID, Name: "lab", State: "running"}, {ID: prodID, Name: "prod", State: "running"}}}, nil
	case "checkpoints":
		return &worker.Response{Checkpoints: []worker.Checkpoint{
			{ID: "c-1", Name: "user's"}, {ID: "c-2", Name: "mine", Own: true}, {ID: "c-3", Name: "twin", Own: true}, {ID: "c-4", Name: "twin", Own: true}}}, nil
	case "screen":
		return &worker.Response{Screen: &worker.Screen{Width: 1, Height: 1, RGB565: []byte{0, 0}, Settled: true}}, nil
	}
	if req.Op == "type" {
		return &worker.Response{Typed: cmp.Or(req.Layout, "characters")}, nil
	}
	return &worker.Response{}, nil
}

// inputs returns the operations sent other than list and screen.
func (f *fake) inputs() []worker.Request {
	return slices.DeleteFunc(slices.Clone(f.calls), func(r worker.Request) bool { return r.Op == "list" || r.Op == "screen" })
}

func connect(t *testing.T, d Deps) *mcp.ClientSession {
	t.Helper()
	ct, st := mcp.NewInMemoryTransports()
	if _, err := NewServer(d).Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, tool string, args any) (*mcp.CallToolResult, string) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	text := ""
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text += tc.Text
		}
	}
	return res, text
}

func TestListHidesOtherVMs(t *testing.T) {
	cs := connect(t, Deps{Worker: &fake{}, Policy: policy.Policy{AllowVMs: []string{"lab"}}})
	_, text := call(t, cs, "vm_list", nil)
	if !strings.Contains(text, `"lab"`) || strings.Contains(text, "prod") || !strings.Contains(text, `"hidden":1`) {
		t.Errorf("vm_list: %s", text)
	}
}

func TestInput(t *testing.T) {
	f := &fake{}
	cs := connect(t, Deps{Worker: f, Policy: policy.Policy{AllowVMs: []string{"lab"}, AllowInput: true}})
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"vm_type", map[string]any{"vm": "lab", "text": "a~ "}},
		{"vm_key", map[string]any{"vm": "lab", "key": "win+r"}},
		{"vm_key", map[string]any{"vm": strings.ToUpper(labID), "key": "ctrl+alt+delete"}},
		{"vm_mouse", map[string]any{"vm": "lab", "x": 3, "y": 4, "action": "scroll", "scroll": -2}},
	} {
		res, text := call(t, cs, c.tool, c.args)
		if _, ok := res.Content[len(res.Content)-1].(*mcp.ImageContent); res.IsError || len(res.Content) != 3 || !ok || res.StructuredContent != nil {
			t.Errorf("%s: %s", c.tool, text)
		}
	}
	want := []string{"type", "keys", "ctrl_alt_del", "mouse"}
	got := f.inputs()
	if len(got) != len(want) {
		t.Fatalf("operations: %+v", got)
	}
	for i, r := range got {
		if r.Op != want[i] || r.VM != labID {
			t.Errorf("operation %d: %+v", i, r)
		}
	}
}

func TestRefused(t *testing.T) {
	allowed := policy.Policy{AllowVMs: []string{"lab"}, AllowInput: true}
	viewOnly := policy.Policy{AllowVMs: []string{"lab"}}
	for name, c := range map[string]struct {
		p    policy.Policy
		tool string
		args map[string]any
	}{
		"type while input is disabled":  {viewOnly, "vm_type", map[string]any{"vm": "lab", "text": "a"}},
		"key while input is disabled":   {viewOnly, "vm_key", map[string]any{"vm": "lab", "key": "enter"}},
		"mouse while input is disabled": {viewOnly, "vm_mouse", map[string]any{"vm": "lab", "x": 1, "y": 1, "action": "click"}},
		"type to another VM":            {allowed, "vm_type", map[string]any{"vm": "prod", "text": "a"}},
		"screenshot of another VM":      {allowed, "vm_screenshot", map[string]any{"vm": prodID}},
		"new line":                      {allowed, "vm_type", map[string]any{"vm": "lab", "text": "a\n"}},
		"tab":                           {allowed, "vm_type", map[string]any{"vm": "lab", "text": "a\t"}},
		"delete character":              {allowed, "vm_type", map[string]any{"vm": "lab", "text": "a\u007f"}},
		"joined emoji":                  {allowed, "vm_type", map[string]any{"vm": "lab", "text": "👨\u200d👩"}},
		"text direction":                {allowed, "vm_type", map[string]any{"vm": "lab", "text": "a\u202eb"}},
		"line separator":                {allowed, "vm_type", map[string]any{"vm": "lab", "text": "a\u2028b"}},
		"not ASCII with a layout":       {allowed, "vm_type", map[string]any{"vm": "lab", "text": "あ", "layout": "jp"}},
		"unknown layout":                {allowed, "vm_type", map[string]any{"vm": "lab", "text": "a", "layout": "de"}},
		"empty text":                    {allowed, "vm_type", map[string]any{"vm": "lab", "text": ""}},
		"long text":                     {allowed, "vm_type", map[string]any{"vm": "lab", "text": strings.Repeat("a", maxText+1)}},
		"long text that is not ASCII":   {allowed, "vm_type", map[string]any{"vm": "lab", "text": strings.Repeat("あ", maxText+1)}},
		"symbol without its layout":     {allowed, "vm_key", map[string]any{"vm": "lab", "key": "ctrl+["}},
		"symbol with shift":             {allowed, "vm_key", map[string]any{"vm": "lab", "key": "ctrl+?", "layout": "us"}},
		"key with an unknown layout":    {allowed, "vm_key", map[string]any{"vm": "lab", "key": "a", "layout": "de"}},
		"unknown key":                   {allowed, "vm_key", map[string]any{"vm": "lab", "key": "nope"}},
		"drag without end":              {allowed, "vm_mouse", map[string]any{"vm": "lab", "x": 1, "y": 1, "action": "drag"}},
		"scroll without steps":          {allowed, "vm_mouse", map[string]any{"vm": "lab", "x": 1, "y": 1, "action": "scroll"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fake{}
			res, text := call(t, connect(t, Deps{Worker: f, Policy: c.p}), c.tool, c.args)
			if !res.IsError {
				t.Errorf("accepted: %s", text)
			}
			for _, r := range f.calls {
				if r.Op != "list" {
					t.Errorf("the worker was called: %+v", r)
				}
			}
		})
	}
}

func TestKeyLayout(t *testing.T) {
	ctrl := []uint32{0x11}
	for _, c := range []struct {
		args map[string]any
		want worker.Request
	}{
		{map[string]any{"key": "ctrl+/"}, worker.Request{Modifiers: ctrl, Scancode: 0x35}},
		{map[string]any{"key": "ctrl+[", "layout": "us"}, worker.Request{Modifiers: ctrl, Scancode: 0x1A}},
		{map[string]any{"key": "ctrl+[", "layout": "jp"}, worker.Request{Modifiers: ctrl, Scancode: 0x1B}},
		{map[string]any{"key": "ctrl+c", "layout": "jp"}, worker.Request{Modifiers: ctrl, Key: 0x43}},
	} {
		f := &fake{}
		c.args["vm"] = "lab"
		res, text := call(t, connect(t, Deps{Worker: f, Policy: policy.Policy{AllowVMs: []string{"lab"}, AllowInput: true}}), "vm_key", c.args)
		if res.IsError || text != "lab: 1x1 pixels"+`{"vm":"lab","sent":true,"width":1,"height":1,"settled":true}` {
			t.Errorf("%v: %s", c.args, text)
		}
		c.want.Op, c.want.VM = "keys", labID
		if got := f.inputs(); len(got) != 1 || !reflect.DeepEqual(got[0], c.want) {
			t.Errorf("%v: sent %+v", c.args, got)
		}
	}
}

func TestType(t *testing.T) {
	const image = "lab: 1x1 pixels; the text was sent as "
	for _, c := range []struct {
		args        map[string]any
		want        worker.Request
		typed, text string
	}{
		{map[string]any{"text": "a"}, worker.Request{Text: "a"}, "characters", image + "characters"},
		{map[string]any{"text": "日本語 €😀𠮷❤️"}, worker.Request{Text: "日本語 €😀𠮷❤️"}, "characters", image + "characters"},
		{map[string]any{"text": strings.Repeat("😀", maxText), "slow": true}, worker.Request{Text: strings.Repeat("😀", maxText), Slow: true}, "characters", image + "characters"},
		{map[string]any{"text": "a", "layout": "jp", "slow": true}, worker.Request{Text: "a", Layout: "jp", Slow: true}, "jp", image + "key presses of the jp layout"},
	} {
		f := &fake{}
		c.args["vm"] = "lab"
		res, text := call(t, connect(t, Deps{Worker: f, Policy: policy.Policy{AllowVMs: []string{"lab"}, AllowInput: true}}), "vm_type", c.args)
		if res.IsError || text != c.text+`{"vm":"lab","sent":true,"typed":"`+c.typed+`","width":1,"height":1,"settled":true}` {
			t.Errorf("%v: %s", c.args, text)
		}
		c.want.Op, c.want.VM = "type", labID
		if got := f.inputs(); len(got) != 1 || !reflect.DeepEqual(got[0], c.want) {
			t.Errorf("%v: sent %+v", c.args, got)
		}
	}
}

// The image and the JSON stand next to each other: a structured result would hide the image from some agents.
func TestScreenshot(t *testing.T) {
	cs := connect(t, Deps{Worker: &fake{}, Policy: policy.Policy{AllowVMs: []string{"lab"}}})
	for wait, want := range map[bool]string{false: `{"vm":"lab","width":1,"height":1}`, true: `{"vm":"lab","width":1,"height":1,"settled":true}`} {
		res, text := call(t, cs, "vm_screenshot", map[string]any{"vm": "lab", "wait": wait})
		if res.IsError || res.StructuredContent != nil || len(res.Content) != 3 || text != "lab: 1x1 pixels"+want {
			t.Errorf("wait %v: %s", wait, text)
		}
	}
	list, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if fields := ScreenFields(tool.Name); fields != nil && (tool.OutputSchema != nil || !slices.Contains(fields, "screen_error")) {
			t.Errorf("%s: %q, %v", tool.Name, fields, tool.OutputSchema)
		}
		open := slices.Contains([]string{"vm_type", "vm_key", "vm_mouse", "vm_exec", "vm_network", "vm_create"}, tool.Name)
		if got := tool.Annotations.OpenWorldHint; got == nil || *got != open {
			t.Errorf("%s: openWorldHint %v, want %v", tool.Name, got, open)
		}
	}
}

func TestHideDisabledTools(t *testing.T) {
	const always = "tweezers_doctor tweezers_help vm_info vm_list vm_screenshot vm_wait"
	for name, c := range map[string]struct {
		p    policy.Policy
		want string
	}{
		"view only":      {policy.Policy{}, always},
		"input":          {policy.Policy{AllowInput: true}, always + " vm_key vm_mouse vm_type"},
		"scripts":        {policy.Policy{AllowExec: true}, always + " vm_exec vm_operation_cancel vm_operation_status"},
		"power":          {policy.Policy{AllowPower: policy.Actions{Names: []string{"start", "shutdown"}}}, always + " vm_operation_status vm_power"},
		"list":           {policy.Policy{AllowCheckpoint: policy.Actions{Names: []string{"list"}}}, always + " vm_checkpoint_list"},
		"one checkpoint": {policy.Policy{AllowCheckpoint: policy.Actions{Names: []string{"apply"}}}, always + " vm_checkpoint_apply vm_operation_status"},
		"create":         {policy.Policy{AllowCreate: true}, always + " vm_create vm_delete vm_operation_status"},
	} {
		t.Run(name, func(t *testing.T) {
			c.p.AllowVMs = []string{"lab"}
			d := manageDeps(&manager{}, c.p)
			d.HideDisabled = true
			cs := connect(t, d)
			list, err := cs.ListTools(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, tool := range list.Tools {
				names = append(names, tool.Name)
			}
			want := strings.Fields(c.want)
			slices.Sort(want)
			slices.Sort(names)
			if !slices.Equal(names, want) {
				t.Errorf("tools %q, want %q", names, want)
			}
			if name == "power" {
				if res, text := call(t, cs, "vm_power", map[string]any{"vm": "lab", "action": "turn_off"}); !res.IsError || text != "action must be one of: start, shutdown" {
					t.Errorf("turn_off: %s", text)
				}
			}
			if _, text := call(t, cs, "tweezers_help", nil); !strings.Contains(text, "--hide-disabled-tools") {
				t.Error("the help does not tell that tools are hidden")
			}
		})
	}
}

func TestAuditHidesText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	l, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	cs := connect(t, Deps{Worker: &fake{}, Audit: l, Policy: policy.Policy{AllowVMs: []string{"lab"}, AllowInput: true}})
	call(t, cs, "vm_type", map[string]any{"vm": "lab", "text": "s3cret"})
	call(t, cs, "vm_type", map[string]any{"vm": "lab", "text": "s3cret\n"})
	call(t, cs, "vm_type", map[string]any{"vm": "lab", "text": "s3cretあ", "layout": "us"})
	call(t, cs, "vm_key", map[string]any{"vm": "lab", "key": "s3cret"})
	call(t, cs, "vm_key", map[string]any{"vm": "lab", "key": "s3cret++"})
	call(t, cs, "vm_key", map[string]any{"vm": "lab", "key": "enter"})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "\n"); n != 6 {
		t.Errorf("%d records, want 6", n)
	}
	if strings.Contains(string(data), "s3cret") || !strings.Contains(string(data), "6 characters") || !strings.Contains(string(data), "7 characters") {
		t.Errorf("audit log: %s", data)
	}
}

func TestNoInputWithoutAudit(t *testing.T) {
	l, err := audit.Open(filepath.Join(t.TempDir(), "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	l.Close() // every write fails from here on
	f := &fake{}
	cs := connect(t, Deps{Worker: f, Audit: l, Policy: policy.Policy{AllowVMs: []string{"lab"}, AllowInput: true}})
	if res, _ := call(t, cs, "vm_key", map[string]any{"vm": "lab", "key": "enter"}); !res.IsError || len(f.inputs()) != 0 {
		t.Errorf("input was sent without a record: %+v", f.inputs())
	}
}
