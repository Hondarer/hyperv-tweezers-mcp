package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/version"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

type fake struct {
	calls   []string
	fail    string
	version string
}

func (f *fake) Call(_ context.Context, req worker.Request) (*worker.Response, error) {
	f.calls = append(f.calls, strings.TrimSpace(req.Op+" "+req.VM))
	if f.fail == req.Op {
		return nil, errors.New("private VM")
	}
	switch req.Op {
	case "hello":
		return &worker.Response{Hello: &worker.Hello{Version: f.version}}, nil
	case "list":
		return &worker.Response{VMs: []worker.VM{{ID: "one", Name: "lab"}, {ID: "two", Name: "LAB"}, {ID: "three", Name: "private VM"}}}, nil
	case "status":
		return &worker.Response{Status: &worker.Status{State: "running", Heartbeat: "no_contact", Kernel: "linux"}}, nil
	case "info":
		return &worker.Response{Info: &worker.Info{Services: []worker.Service{{Name: "heartbeat", Enabled: true}, {Name: "shutdown"}, {Name: "key_value"}, {Name: "guest_service"}}, Guest: &worker.Guest{ComputerName: "private VM"}}}, nil
	case "switches":
		return &worker.Response{Switches: []worker.Switch{{Name: "lan"}, {Name: "dup"}, {Name: "dup"}}}, nil
	}
	panic(req.Op)
}

func TestChecks(t *testing.T) {
	for _, fail := range []string{"", "list", "switches", "status", "info", "accounts", "key"} {
		t.Run("fail "+fail, func(t *testing.T) {
			serverKey := "ssh-ed25519 AAAA"
			if fail == "key" {
				serverKey = ""
			}
			f := &fake{fail: fail}
			lookups := 0
			c := Config{Worker: f, Policy: policy.Policy{AllowVMs: []string{"Lab", "missing"}, AllowExec: true, Switches: []string{"LAN", "dup", "missing"}},
				Accounts: func() ([]cred.Credential, error) {
					lookups++
					if fail == "accounts" {
						return nil, errors.New("private user")
					}
					return []cred.Credential{{VMID: "ONE", User: "private user", VMName: "private VM", SSH: cred.SSH{HostKey: serverKey}}}, nil
				}}
			checks := c.Run(t.Context())
			if strings.Contains(fmt.Sprint(checks), "private") {
				t.Fatalf("leaked name: %v", checks)
			}
			for _, check := range checks {
				if check.Detail == "" || (check.Status != "ok" && check.Fix == "") {
					t.Errorf("incomplete check: %+v", check)
				}
			}
			want := func(item, status, detail string) {
				t.Helper()
				if !slices.ContainsFunc(checks, func(v Check) bool { return v.Item == item && v.Status == status && strings.Contains(v.Detail, detail) }) {
					t.Errorf("missing %s %s %s in %v", item, status, detail, checks)
				}
			}
			if fail == "switches" {
				want("--allow-switch", "error", "cannot list")
			} else {
				want(`--allow-switch "LAN"`, "ok", "found")
				want(`--allow-switch "dup"`, "error", "2 allowed")
				want(`--allow-switch "missing"`, "error", "does not exist")
			}
			slices.Sort(f.calls)
			if fail == "list" {
				want("Hyper-V", "error", "cannot list")
				want("--allow-vm", "warning", "skipped")
				if lookups != 0 || !slices.Equal(f.calls, []string{"hello", "list", "switches"}) {
					t.Errorf("calls %v, lookups %d", f.calls, lookups)
				}
				return
			}
			if lookups != 1 || !slices.Equal(f.calls, []string{"hello", "info one", "info two", "list", "status one", "status two", "switches"}) {
				t.Errorf("calls %v, lookups %d", f.calls, lookups)
			}
			want(`--allow-vm "Lab"`, "error", "multiple")
			want(`--allow-vm "missing"`, "error", "not found")
			const first = `VM "lab" (one) `
			if fail == "status" {
				want(first+"status", "error", "unavailable")
			} else {
				want(first+"state", "ok", "running")
				want(first+"heartbeat", "warning", "no_contact")
			}
			if fail == "info" {
				want(first+"services", "error", "unavailable")
			} else {
				want(first+"service heartbeat", "ok", "enabled")
				want(first+"service shutdown", "warning", "disabled")
				want(first+"service key_value", "warning", "cannot tell Windows from Linux")
				want(first+"service guest_service", "ok", "does not need it")
			}
			if fail == "accounts" {
				want(first+"account stored", "error", "unknown")
			} else {
				want(first+"account stored", "ok", "yes")
				want(`VM "LAB" (two) account stored`, "error", "no")
			}
			if fail == "key" {
				want(first+"SSH server key stored", "warning", "no")
			} else if fail != "accounts" && fail != "status" {
				want(first+"SSH server key stored", "ok", "yes")
			} else if strings.Contains(fmt.Sprint(checks), "SSH") {
				t.Errorf("a server key of an unknown guest: %v", checks)
			}
		})
	}
}

func TestWorkerVersion(t *testing.T) {
	for _, tt := range []struct{ fail, version, status, detail string }{
		{"", version.Version, "ok", "version " + version.Version},
		{"", "v2", "warning", `version "v2" differs from tweezers "` + version.Version + `"`},
		{"", "", "warning", "version unknown"},
		{"hello", "", "warning", "version unknown"},
	} {
		c := Config{Worker: &fake{fail: tt.fail, version: tt.version}}
		if !slices.ContainsFunc(c.Run(t.Context()), func(v Check) bool {
			return v.Item == "worker" && v.Status == tt.status && strings.Contains(v.Detail, tt.detail) && (v.Fix == "") == (tt.status == "ok")
		}) {
			t.Errorf("%+v: %v", tt, c.Run(t.Context()))
		}
	}
}

func TestAudit(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "existing")
	if err := os.WriteFile(file, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	readOnly := filepath.Join(dir, "read-only")
	if err := os.WriteFile(readOnly, nil, 0400); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing")
	for _, tt := range []struct{ path, status string }{
		{"", "ok"}, {file, "ok"}, {readOnly, "error"}, {dir, "error"}, {missing, "warning"}, {filepath.Join(missing, "log"), "error"},
	} {
		checks := Config{AuditLog: tt.path}.Run(t.Context())
		if !slices.ContainsFunc(checks, func(v Check) bool { return v.Item == "audit log" && v.Status == tt.status }) {
			t.Errorf("%s: %v", tt.path, checks)
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Errorf("missing: %v", err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "original" {
		t.Errorf("existing: %s, %v", b, err)
	}
}

type createHost struct {
	vms   []worker.VM
	host  *worker.Host
	calls int
}

func (h *createHost) Call(_ context.Context, r worker.Request) (*worker.Response, error) {
	h.calls++
	switch r.Op {
	case "list":
		return &worker.Response{VMs: h.vms}, nil
	case "host":
		if h.host == nil {
			return nil, errors.New("private")
		}
		return &worker.Response{Host: h.host}, nil
	}
	return nil, errors.New("private")
}

func TestCreateChecks(t *testing.T) {
	const id = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"
	disks := t.TempDir()
	base := filepath.Join(disks, "tweezers")
	folder := func(n string) string { return filepath.Join(base, "0000000"+n+"-0000-0000-0000-000000000000") }
	for _, n := range []string{"1", "2", "3"} {
		if err := os.MkdirAll(folder(n), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	readOnly, writable := filepath.Join(disks, "a.vhdx"), filepath.Join(disks, "b.vhdx")
	for path, mode := range map[string]os.FileMode{readOnly: 0o400, writable: 0o600} {
		if err := os.WriteFile(path, nil, mode); err != nil {
			t.Fatal(err)
		}
	}
	h := &createHost{host: &worker.Host{DiskFolder: disks}, vms: []worker.VM{
		{ID: "x", Name: "private VM"},
		{ID: id, Name: "new", Mark: "Created by tweezers " + id + "\nTemplate: Win", Folder: folder("1")},
		{ID: "y", Name: "half", Mark: "Creating by tweezers f", Folder: folder("2")},
	}}
	c := Config{Worker: h, Policy: policy.Policy{AllowCreate: true, AllowExec: true, MaxVMs: 2, Templates: []policy.Template{{Name: "Win", Path: readOnly}, {Name: "w", Path: writable}, {Name: "none", Path: filepath.Join(disks, "none.vhdx")}}},
		Accounts: func() ([]cred.Credential, error) {
			return []cred.Credential{{VMID: cred.TemplateID("win"), VMName: "win"}}, nil
		}}
	checks := c.Run(t.Context())
	if strings.Contains(fmt.Sprint(checks), "private") {
		t.Errorf("leaked name: %v", checks)
	}
	want := func(item, status, detail string) {
		t.Helper()
		if !slices.ContainsFunc(checks, func(v Check) bool {
			return v.Item == item && v.Status == status && strings.Contains(v.Detail, detail) && (status == "ok") == (v.Fix == "")
		}) {
			t.Errorf("missing %s %s %s in %v", item, status, detail, checks)
		}
	}
	want("--allow-vm", "ok", "created")
	want(`--allow-template "Win"`, "ok", "read-only")
	want(`--allow-template "w"`, "warning", "not read-only")
	want(`--allow-template "none"`, "error", "unavailable")
	want("--max-vms", "warning", "2 of 2")
	want(`unfinished VM "half"`, "warning", "00000002-")
	want("folder without a VM", "warning", "00000003-")
	want("virtual TPM", "ok", "not prepared")
	want(`VM "new" (`+id+`) account stored`, "ok", "template")
	if n := strings.Count(fmt.Sprint(checks), "folder without a VM"); n != 1 {
		t.Errorf("%d folders without a VM", n)
	}
	h.host = nil
	checks = c.Run(t.Context())
	want("host settings", "error", "cannot read")
	c.Policy = policy.Policy{AllowVMs: []string{"none"}}
	h.calls = 0
	if checks = c.Run(t.Context()); h.calls != 2 || strings.Contains(fmt.Sprint(checks), "create") {
		t.Errorf("checks without --allow-create: %v", checks)
	}
}
