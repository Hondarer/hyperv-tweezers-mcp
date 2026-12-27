package tools

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

type deviceHost struct {
	fake
	state    string
	info     worker.Info
	switches []worker.Switch
	statuses []worker.Status
	screen   *worker.Screen
	changes  []bool
	create   *createHost
}

func deviceDeps() (Deps, *deviceHost, *manager) {
	m := &manager{}
	h := &deviceHost{state: "running", switches: []worker.Switch{{ID: labID, Name: "old"}, {ID: prodID, Name: "new"}}}
	h.info = worker.Info{Status: worker.Status{State: "off"}, Generation: 2, CPU: 8,
		Memory:   worker.Memory{Mode: "dynamic", StartupMB: 512, MinimumMB: 256, MaximumMB: 4096},
		Networks: []worker.Network{{ID: "a", Name: "ethernet", SwitchID: labID, SwitchName: "old"}}}
	d := manageDeps(m, everything)
	d.Worker = h
	d.PollInterval = time.Millisecond
	d.Policy.MaxCPU, d.Policy.MaxMemoryMB = 4, 1024
	d.Policy.Switches = []string{"old", "new"}
	return d, h, m
}

func (h *deviceHost) Call(ctx context.Context, r worker.Request) (*worker.Response, error) {
	if h.create != nil && (r.Op == "host" || r.Op == "image") {
		return h.create.Call(ctx, r)
	}
	res, err := h.fake.Call(ctx, r)
	switch r.Op {
	case "list":
		res.VMs[0].State = h.state
	case "info":
		res.Info = &h.info
	case "switches":
		res.Switches = h.switches
	case "status":
		res.Status = &worker.Status{State: h.state, Heartbeat: "ok", Started: "2026-01-01T00:00:00Z"}
		if len(h.statuses) > 0 {
			res.Status = &h.statuses[0]
			h.statuses = h.statuses[1:]
		}
	case "screen":
		if h.screen != nil {
			res.Screen = h.screen
		}
	case "screen_changed":
		if len(h.changes) == 0 {
			return nil, errors.New("unknown image; take a new screenshot")
		}
		res.Changed = &h.changes[0]
		h.changes = h.changes[1:]
	}
	return res, err
}

func TestConfigure(t *testing.T) {
	d, h, m := deviceDeps()
	log, records := logged(t)
	d.Audit = log
	cs := connect(t, d)
	for _, args := range []map[string]any{
		{}, {"cpu": 0}, {"cpu": 5}, {"memory_startup_mb": 513}, {"memory_minimum_mb": 514}, {"memory_maximum_mb": 510},
		{"memory_maximum_mb": 1026}, {"memory_mode": "static"}, {"memory_mode": "static", "memory_startup_mb": 512, "memory_minimum_mb": 256},
	} {
		args["vm"] = "lab"
		if res, msg := call(t, cs, "vm_configure", args); !res.IsError {
			t.Errorf("accepted %v: %s", args, msg)
		}
	}
	for _, state := range []string{"running", "paused", "saved"} {
		h.info.State = state
		if res, _ := call(t, cs, "vm_configure", map[string]any{"vm": "lab", "cpu": 1}); !res.IsError {
			t.Errorf("accepted %s", state)
		}
	}
	h.info.State = "off"
	if len(m.calls) != 0 {
		t.Fatalf("sent %+v", m.calls)
	}
	out, res, msg := callJSON(t, cs, "vm_configure", map[string]any{"vm": "lab", "cpu": 2, "memory_startup_mb": 768})
	if res.IsError || len(m.calls) != 1 || out.Before == nil || out.After == nil {
		t.Fatalf("%s %+v", msg, m.calls)
	}
	want := h.info.Memory
	want.StartupMB = 768
	if r := m.calls[0]; r.CPU != 2 || r.Memory == nil || *r.Memory != want || r.Op != "configure" || r.VM != labID {
		t.Errorf("sent %+v", r)
	}
	all := records()
	if detail := all[len(all)-1].Detail; !strings.Contains(detail, "512") || !strings.Contains(detail, "768") {
		t.Error(detail)
	}
	if res, msg := call(t, cs, "vm_configure", map[string]any{"vm": "lab", "memory_mode": "static", "memory_startup_mb": 1024}); res.IsError {
		t.Fatal(msg)
	}
	h.info.Memory = *m.calls[1].Memory
	if h.info.Memory.MinimumMB != 1024 || h.info.Memory.MaximumMB != 1024 {
		t.Error(h.info.Memory)
	}
	args := map[string]any{"vm": "lab", "memory_mode": "dynamic", "memory_startup_mb": 512, "memory_minimum_mb": 256}
	if res, _ := call(t, cs, "vm_configure", args); !res.IsError {
		t.Error("switched without maximum")
	}
	args["memory_maximum_mb"] = 1024
	if res, msg := call(t, cs, "vm_configure", args); res.IsError {
		t.Error(msg)
	}
}

func TestNetwork(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		allowed                []string
		state, adapter, target string
		ok                     bool
	}{
		{"connect", []string{"old", "new"}, "running", "ethernet", "new", true},
		{"disconnect", []string{labID}, "off", "a", "", true},
		{"missing current", []string{"new"}, "running", "a", "new", false},
		{"missing target", []string{"old"}, "running", "a", "new", false},
		{"ambiguous", []string{"old", "new"}, "running", "a", prodID, false},
		{"saved", []string{"old", "new"}, "saved", "a", "new", false},
		{"paused", []string{"old", "new"}, "paused", "a", "new", false},
		{"multiple", []string{"old", "new"}, "off", "", "new", false},
		{"disconnected", []string{prodID}, "off", "b", prodID, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d, h, m := deviceDeps()
			d.Policy.Switches = tt.allowed
			h.info.State = tt.state
			h.info.Networks = append(h.info.Networks, worker.Network{ID: "b", Name: "wifi"})
			if tt.name == "ambiguous" {
				h.switches = append(h.switches, worker.Switch{ID: "other", Name: "new"})
			}
			args := map[string]any{"vm": "lab", "adapter": tt.adapter, "action": "disconnect"}
			if tt.target != "" {
				args["action"], args["switch"] = "connect", tt.target
			}
			out, res, msg := callJSON(t, connect(t, d), "vm_network", args)
			if res.IsError == tt.ok || (len(m.calls) == 1) != tt.ok {
				t.Fatalf("%s %+v", msg, m.calls)
			}
			if !tt.ok {
				return
			}
			before, after, expect, id := "old", "new", labID, prodID
			if tt.target == "" {
				after, id = "", ""
			}
			if tt.adapter == "b" {
				before, expect = "", ""
			}
			if r := m.calls[0]; out.Before != before || out.After != after || r.Expect != expect || r.Switch != id || r.Device == "" {
				t.Errorf("%s %+v", msg, r)
			}
		})
	}
}

func testISO(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "sample.ISO")
	if err := os.WriteFile(path, []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

type checkISO struct {
	*manager
	t *testing.T
}

func (m checkISO) Call(ctx context.Context, r worker.Request) (*worker.Response, error) {
	if r.Path != "" {
		if f, err := os.OpenFile(r.Path, os.O_WRONLY, 0); err == nil {
			f.Close()
			m.t.Error("ISO writable during insertion")
		}
		if err := os.Rename(r.Path, r.Path+".moved"); err == nil {
			m.t.Error("ISO movable during insertion")
		}
	}
	return m.manager.Call(ctx, r)
}

func TestDVD(t *testing.T) {
	d, h, m := deviceDeps()
	d.Manage = checkISO{m, t}
	dir := t.TempDir()
	d.Policy.ISO = []string{dir}
	iso, outside := testISO(t, dir), testISO(t, t.TempDir())
	missing := filepath.Join(dir, "missing.iso")
	h.info.DVDs = []worker.DVD{{ID: "empty"}, {ID: "other", Path: outside}, {ID: "gone", Path: missing}, {ID: "allowed", Path: iso}}
	cs := connect(t, d)
	insert := func(path string) bool {
		res, _ := call(t, cs, "vm_dvd", map[string]any{"vm": "lab", "action": "insert", "iso": path})
		return !res.IsError
	}
	folder := filepath.Join(dir, "folder.iso")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{folder, missing, outside, "relative.iso", iso + ":stream.iso"} {
		if insert(path) {
			t.Errorf("accepted %s", path)
		}
	}
	if !insert(iso) || len(m.calls) != 1 || m.calls[0].Device != "gone" || m.calls[0].Expect != missing {
		t.Fatalf("insert %+v", m.calls)
	}
	if res, msg := call(t, cs, "vm_dvd", map[string]any{"vm": "lab", "action": "eject"}); res.IsError || len(m.calls) != 3 || m.calls[1].Device != "gone" || m.calls[2].Device != "allowed" {
		t.Fatalf("%s %+v", msg, m.calls)
	}
	h.info.DVDs = h.info.DVDs[:2]
	if !insert(iso) || m.calls[3].Device != "empty" {
		t.Error("empty drive not selected")
	}
	h.info.DVDs = h.info.DVDs[1:]
	if insert(iso) {
		t.Error("replaced other ISO")
	}
	if res, _ := call(t, cs, "vm_dvd", map[string]any{"vm": "lab", "action": "eject"}); !res.IsError {
		t.Error("ejected other ISO")
	}
	h.info.DVDs = nil
	h.info.Generation, h.info.State = 1, "running"
	if insert(iso) {
		t.Error("added drive while running")
	}
	h.info.State = "off"
	out, res, msg := callJSON(t, cs, "vm_dvd", map[string]any{"vm": "lab", "action": "insert", "iso": iso})
	if res.IsError || out.DriveAdded == nil || !*out.DriveAdded {
		t.Error(msg)
	}
	if err := os.Remove(iso); err != nil {
		t.Error(err)
	}
}

func TestISOLinks(t *testing.T) {
	dir := t.TempDir()
	// The temporary folder of the CI has a short name (8.3), and the tool resolves it.
	outside, err := filepath.EvalSymlinks(testISO(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(dir, "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, filepath.Dir(outside)).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
	link := filepath.Join(junction, filepath.Base(outside))
	d, h, m := deviceDeps()
	d.Policy.ISO = []string{dir}
	h.info.DVDs = []worker.DVD{{ID: "d", Path: link}}
	cs := connect(t, d)
	if res, _ := call(t, cs, "vm_dvd", map[string]any{"vm": "lab", "action": "insert", "iso": link}); !res.IsError || len(m.calls) != 0 {
		t.Error("followed a link outside")
	}
	if _, msg := call(t, cs, "vm_info", map[string]any{"vm": "lab"}); strings.Contains(strings.ToLower(msg), ".iso") || !strings.Contains(msg, "other") {
		t.Error(msg)
	}
	d.Policy.ISO = []string{junction}
	if res, msg := call(t, connect(t, d), "vm_dvd", map[string]any{"vm": "lab", "action": "insert", "iso": link}); res.IsError || len(m.calls) != 1 || !strings.EqualFold(m.calls[0].Path, outside) {
		t.Errorf("allowed junction: %s %+v", msg, m.calls)
	}
}

func TestChangeGoesOn(t *testing.T) {
	d, _, _ := deviceDeps()
	host := newSlowHost()
	d.Manage, d.AnswerWithin = host, 50*time.Millisecond
	log, records := logged(t)
	d.Audit = log
	cs := connect(t, d)
	out, _, msg := callJSON(t, cs, "vm_configure", map[string]any{"vm": "lab", "cpu": 2})
	if out.Operation == "" {
		t.Fatal(msg)
	}
	host.begin <- struct{}{}

	for out.State == "waiting" {
		out, _, _ = status(t, cs, out.Operation, false)
	}
	all := records()
	found := false
	for _, r := range all {
		if r.Tool == "vm_configure" && r.Call == out.Operation && strings.Contains(r.Detail, "before") && strings.Contains(r.Detail, "after") {
			found = true
		}
	}
	if !found {
		t.Errorf("configuration missing before the change: %+v", all)
	}
	close(host.end)
	for out.State == "running" {
		out, _, msg = status(t, cs, out.Operation, true)
	}
	if out.Before == nil || out.After == nil || out.State != "done" {
		t.Error(msg)
	}
}

func TestConfigurePermissions(t *testing.T) {
	for _, tt := range []struct {
		cpu, mb int
		args    map[string]any
		ok      bool
	}{
		{4, 0, map[string]any{"cpu": 2}, true},
		{0, 1024, map[string]any{"memory_startup_mb": 1024}, true},
		{4, 0, map[string]any{"cpu": 2, "memory_startup_mb": 512}, false},
		{0, 1024, map[string]any{"cpu": 2, "memory_startup_mb": 512}, false},
		{4, 0, map[string]any{"memory_mode": "dynamic"}, false},
	} {
		d, _, m := deviceDeps()
		d.Policy.MaxCPU, d.Policy.MaxMemoryMB = tt.cpu, tt.mb
		tt.args["vm"] = "lab"
		res, msg := call(t, connect(t, d), "vm_configure", tt.args)
		if res.IsError == tt.ok || (len(m.calls) == 1) != tt.ok {
			t.Errorf("%v: %s", tt, msg)
		}
	}
}

func TestDevicePermissions(t *testing.T) {
	d, _, m := deviceDeps()
	d.Policy = policy.Policy{AllowVMs: []string{"lab"}}
	cs := connect(t, d)
	for tool, args := range map[string]map[string]any{"vm_dvd": {"action": "eject"}, "vm_configure": {"cpu": 1}, "vm_network": {"action": "disconnect"}} {
		args["vm"] = "lab"
		if res, msg := call(t, cs, tool, args); !res.IsError || !strings.Contains(msg, "--") {
			t.Errorf("%s: %s", tool, msg)
		}
	}
	if len(m.calls) > 0 {
		t.Error(m.calls)
	}
}
