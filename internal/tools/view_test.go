package tools

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

func TestInfo(t *testing.T) {
	d, h, _ := deviceDeps()
	path := testISO(t, t.TempDir())
	d.Policy.ISO = []string{filepath.Dir(path)}
	h.info.Status = worker.Status{State: "running", Started: "2026-01-01T00:00:00Z"}
	h.info.Unavailable = []string{"disks", "services"}
	h.info.Guest = &worker.Guest{OSName: "guest"}
	h.info.DVDs = []worker.DVD{{ID: "1"}, {ID: "2", Path: path}, {ID: "3", Path: filepath.Join(t.TempDir(), "private.iso")}}
	res, msg := call(t, connect(t, d), "vm_info", map[string]any{"vm": "lab"})
	if res.IsError {
		t.Fatal(msg)
	}
	for _, want := range []string{`"uptime_seconds":0`, `"reported_by_guest"`, `"os_name":"guest"`, `"switch_name":"old"`, `"startup_mb":512`, `"state":"empty"`, `"state":"allowed"`, `"state":"other"`, `sample.ISO`, `"unavailable":["disks","services"]`} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %s in %s", want, msg)
		}
	}
	h.info.Kernel, h.info.Guest = "linux", nil
	h.info.Networks[0].MAC = "00155D010203"
	h.info.Unavailable = []string{"guest"}
	if _, msg := call(t, connect(t, d), "vm_info", map[string]any{"vm": "lab"}); !strings.Contains(msg, `"reported_by_guest":{"kernel":"linux"}`) || strings.Contains(msg, "unavailable") || strings.Contains(msg, "00155D") {
		t.Errorf("only the kernel is known: %s", msg)
	}
	if strings.Contains(msg, "private") || strings.Contains(msg, `"disks":`) || strings.Contains(msg, `"services":`) {
		t.Error(msg)
	}
}

func TestRestart(t *testing.T) {
	d, h, m := deviceDeps()
	cs := connect(t, d)
	out, res, msg := callJSON(t, cs, "vm_power", map[string]any{"vm": "lab", "action": "restart"})
	if res.IsError || out.Started != "2026-01-01T00:00:00Z" || len(m.calls) != 1 {
		t.Fatal(msg)
	}
	h.statuses = []worker.Status{
		{State: "running", Started: "2026-01-01T00:00:03Z", Heartbeat: "ok"},
		{State: "running", Started: "2026-01-01T00:00:04Z", Heartbeat: "no_contact"},
		{State: "running", Started: "2026-01-01T00:00:05Z", Heartbeat: "ok"},
	}
	res, msg = call(t, cs, "vm_wait", map[string]any{"vm": "lab", "until": "restarted", "since": out.Started, "timeout_seconds": 1})
	if res.IsError || !strings.Contains(msg, `"reached":true`) || !strings.Contains(msg, "00:00:05Z") {
		t.Error(msg)
	}
	for _, args := range []map[string]any{{"until": "restarted"}, {"until": "restarted", "since": "invalid"}, {"until": "off", "since": out.Started}, {"until": "running", "timeout_seconds": 0}, {"until": "running", "timeout_seconds": 51}} {
		args["vm"] = "lab"
		if res, msg := call(t, cs, "vm_wait", args); !res.IsError {
			t.Error(msg)
		}
	}
}

func TestWaitExec(t *testing.T) {
	for _, tt := range []struct {
		p     policy.Policy
		retry bool
		calls int
	}{
		{policy.Policy{}, false, 0},
		{policy.Policy{AllowExec: true}, false, 1},
		{policy.Policy{CopyTo: []string{"dir"}}, true, 2},
		{policy.Policy{CopyFrom: []string{"dir"}}, true, 2},
	} {
		d, _, _ := deviceDeps()
		d.Policy = tt.p
		d.Policy.AllowVMs = []string{"lab"}
		calls := 0
		d.Ready = func(context.Context, worker.VM) (bool, error) {
			calls++
			if calls == 1 {
				return tt.retry, errors.New("sign-in failed")
			}
			return false, nil
		}
		res, msg := call(t, connect(t, d), "vm_wait", map[string]any{"vm": "lab", "until": "exec"})
		if calls != tt.calls || res.IsError == tt.retry {
			t.Errorf("calls %d, want %d: %s", calls, tt.calls, msg)
		}
	}
}

func TestWaitTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d, h, _ := deviceDeps()
		d.PollInterval = 0
		h.statuses = []worker.Status{{State: "off"}, {State: "running", Heartbeat: "no_contact"}}
		_, out, err := d.waitVM(t.Context(), nil, waitIn{VM: "lab", Until: "heartbeat", Timeout: 2})
		if err != nil || out.Reached || out.State != "running" || out.Heartbeat != "no_contact" {
			t.Errorf("%+v %v", out, err)
		}
		h.changes = make([]bool, 5)
		h.screen = &worker.Screen{ID: "current", Width: 1, Height: 1, RGB565: []byte{0, 0}, Settled: true}
		res, _, err := d.screenshot(t.Context(), nil, screenshotIn{VM: "lab", ChangedSince: "old", Timeout: 1})
		if err != nil {
			t.Fatal(err)
		}
		msg := res.Content[1].(*mcp.TextContent).Text
		if !strings.Contains(msg, `"changed":false`) || !strings.Contains(msg, `"image":"current"`) {
			t.Error(msg)
		}
	})
}

func TestScreenRegion(t *testing.T) {
	d, h, _ := deviceDeps()
	h.changes = []bool{false, true}
	h.screen = &worker.Screen{ID: "next", Width: 3, Height: 2, RGB565: []byte{0, 0, 0, 248, 0, 0, 0, 0, 31, 0, 0, 0}, Settled: true}
	cs := connect(t, d)
	args := map[string]any{"vm": "lab", "x": 1, "y": 0, "width": 1, "height": 2, "changed_since": "old"}
	res, msg := call(t, cs, "vm_screenshot", args)
	if res.IsError || !strings.Contains(msg, "vm_mouse") || !strings.Contains(msg, `"changed":true`) || !strings.Contains(msg, `"width":3`) || !strings.Contains(msg, `"image":"next"`) {
		t.Fatal(msg)
	}
	img, err := png.Decode(bytes.NewReader(res.Content[2].(*mcp.ImageContent).Data))
	if err != nil || img.Bounds().Dx() != 1 || img.Bounds().Dy() != 2 {
		t.Fatal(msg, err)
	}
	r, _, _, _ := img.At(0, 0).RGBA()
	_, _, b, _ := img.At(0, 1).RGBA()
	if r != 65535 || b != 65535 {
		t.Error("wrong pixels")
	}
	for _, req := range h.calls[1:] {
		if req.Region == nil || req.Region.X != 1 || req.Op == "screen_changed" && req.Since != "old" || req.Op == "screen" && (req.Since != "" || req.SettleMs != 600) {
			t.Errorf("%+v", req)
		}
	}
	for _, bad := range []map[string]any{{"x": 0}, {"x": 2, "y": 0, "width": 2, "height": 1}, {"x": 0, "y": 1, "width": 1, "height": 2}, {"changed_since": "expired"}, {"timeout_seconds": 1}, {"changed_since": "old", "timeout_seconds": 51}} {
		bad["vm"] = "lab"
		if res, msg := call(t, cs, "vm_screenshot", bad); !res.IsError {
			t.Errorf("accepted %v: %s", bad, msg)
		}
	}
}

func TestDrag(t *testing.T) {
	d, h, _ := deviceDeps()
	h.screen = &worker.Screen{ID: "result", Width: 1, Height: 1, RGB565: []byte{0, 0}}
	cs := connect(t, d)
	for _, args := range []map[string]any{{"action": "drag", "to_x": 0}, {"action": "drag", "to_x": 0, "to_y": -1}, {"action": "click", "to_y": 0}, {"action": "click", "to_x": 0, "to_y": 0}} {
		args["vm"], args["x"], args["y"] = "lab", 0, 0
		if res, msg := call(t, cs, "vm_mouse", args); !res.IsError {
			t.Error(msg)
		}
	}
	for tool, args := range map[string]map[string]any{"vm_mouse": {"action": "drag", "x": 0, "y": 1, "to_x": 7, "to_y": 0}, "vm_type": {"text": "a"}, "vm_key": {"key": "a"}} {
		args["vm"] = "lab"
		if res, msg := call(t, cs, tool, args); res.IsError || !strings.Contains(msg, `"image":"result"`) {
			t.Error(msg)
		}
	}
	if len(h.inputs()) != 3 {
		t.Fatal(h.inputs())
	}
	for _, r := range h.inputs() {
		if r.Op == "mouse" && (r.Action != "drag" || r.ToX != 7 || r.ToY != 0) {
			t.Error(r)
		}
	}
}

func TestPausedVM(t *testing.T) {
	d, h, m := deviceDeps()
	h.state = "paused"
	cs := connect(t, d)
	for _, action := range []string{"start", "shutdown", "restart"} {
		if res, msg := call(t, cs, "vm_power", map[string]any{"vm": "lab", "action": action}); !res.IsError || !strings.Contains(msg, "resume") {
			t.Error(msg)
		}
	}
	for tool, args := range map[string]map[string]any{"vm_screenshot": {"vm": "lab"}, "vm_key": {"vm": "lab", "key": "enter"}} {
		if res, msg := call(t, cs, tool, args); !res.IsError || !strings.Contains(msg, "resume") {
			t.Error(msg)
		}
	}
	if len(m.calls) != 0 {
		t.Error(m.calls)
	}
	for _, action := range []string{"save", "resume"} {
		if res, msg := call(t, cs, "vm_power", map[string]any{"vm": "lab", "action": action}); res.IsError {
			t.Error(msg)
		}
	}
	h.state = "off"
	for _, action := range []string{"save", "resume", "pause"} {
		if res, msg := call(t, cs, "vm_power", map[string]any{"vm": "lab", "action": action}); !res.IsError {
			t.Error(msg)
		}
	}
}
