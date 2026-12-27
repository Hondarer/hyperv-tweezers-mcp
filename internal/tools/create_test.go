package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const newID = "22222222-3333-4444-5555-666666666666"

// createHost behaves like a host with one VM of the user. It creates and deletes the files of VMs like Hyper-V.
type createHost struct {
	t        *testing.T
	disks    string
	vms      []worker.VM
	tpm      bool
	image    worker.Disk
	fail     string // operation
	leave    string // file that a VM writes into its folder
	calls    []worker.Request
	accounts []string
}

func (h *createHost) Call(_ context.Context, r worker.Request) (*worker.Response, error) {
	if r.Op != "list" && r.Op != "host" && r.Op != "image" && r.Op != "switches" {
		h.calls = append(h.calls, r)
	}
	if r.Create != nil {
		// Hyper-V has written these before anything can fail.
		for _, dir := range []string{"Virtual Machines", "Snapshots"} {
			if err := os.Mkdir(filepath.Join(r.Create.Folder, dir), 0o777); err != nil {
				h.t.Error(err)
			}
		}
		for _, name := range []string{"disk.vhdx", h.leave} {
			if name != "" {
				if err := os.WriteFile(filepath.Join(r.Create.Folder, name), nil, 0o600); err != nil {
					h.t.Error(err)
				}
			}
		}
		for _, path := range []string{r.Create.Source, r.Create.ISO} {
			if path != "" && os.Rename(path, path+".moved") == nil {
				h.t.Errorf("%s could be replaced", path)
			}
		}
	}
	if h.fail == r.Op {
		return nil, errors.New("Hyper-V refused")
	}
	switch r.Op {
	case "list":
		return &worker.Response{VMs: h.vms}, nil
	case "host":
		return &worker.Response{Host: &worker.Host{DiskFolder: h.disks, TPM: h.tpm}}, nil
	case "image":
		return &worker.Response{Image: &h.image}, nil
	case "switches":
		return &worker.Response{Switches: []worker.Switch{{ID: labID, Name: "lan"}, {ID: prodID, Name: "other"}}}, nil
	case "create":
		h.vms = append(h.vms, worker.VM{ID: newID, Name: r.Create.Name, State: "off", Folder: r.Create.Folder,
			Mark: "Created by tweezers " + newID + "\nFolder: " + filepath.Base(r.Create.Folder) + "\nTemplate: " + r.Create.Template})
		return &worker.Response{Created: newID}, nil
	case "delete":
		h.vms = h.vms[:len(h.vms)-1]
	}
	return &worker.Response{}, nil
}

func createDeps(t *testing.T) (Deps, *createHost) {
	dir := t.TempDir()
	h := &createHost{t: t, disks: t.TempDir(), tpm: true, image: worker.Disk{Type: "dynamic", FileBytes: 1}, vms: []worker.VM{{ID: labID, Name: "lab", State: "running"}, {ID: prodID, Name: "prod", State: "off"}}}
	template := filepath.Join(dir, "win.vhdx")
	if err := os.WriteFile(template, []byte("x"), 0o400); err != nil {
		t.Fatal(err)
	}
	d := Deps{Worker: h, Manage: h, Policy: policy.Policy{AllowVMs: []string{"lab"}, AllowCreate: true, Templates: []policy.Template{{Name: "Win", Path: template}},
		ISO: []string{dir}, Switches: []string{"lan"}, MaxVMs: 2}}
	d.RemoveAccount = func(id string) (bool, error) {
		h.accounts = append(h.accounts, id)
		return true, nil
	}
	return d, h
}

func isoOf(t *testing.T, d Deps) string {
	t.Helper()
	return testISO(t, d.Policy.ISO[0])
}

// empty fails when a folder of a VM remains.
func empty(t *testing.T, h *createHost) {
	t.Helper()
	if entries, err := os.ReadDir(h.disks); err != nil || len(entries) != 0 {
		t.Errorf("files remain: %v, %v", entries, err)
	}
}

func TestCreate(t *testing.T) {
	d, h := createDeps(t)
	log, records := logged(t)
	d.Audit = log
	cs := connect(t, d)
	out, res, text := callJSON(t, cs, "vm_create", map[string]any{"name": "new", "template": "win", "tpm": true, "switch": "LAN"})
	if res.IsError || out.State != "done" || out.ID != newID || out.Name != "new" || out.Template != "Win" || out.Generation != 2 || out.CPU != 2 ||
		out.MemoryMB != 4096 || out.DiskMode != "differencing" || out.DiskGB != 0 || out.TPM == nil || !*out.TPM || out.Switch != "lan" {
		t.Fatalf("%s", text)
	}
	c := h.calls[0].Create
	if h.calls[0].Op != "create" || c.SecureBoot != "windows" || c.Switch != labID || c.FullCopy || c.Source == "" || c.ISO != "" || filepath.Dir(c.Folder) != filepath.Join(h.disks, "tweezers") {
		t.Errorf("sent %+v", c)
	}
	if strings.Contains(text, "win.vhdx") {
		t.Errorf("the result holds the path of the template: %s", text)
	}
	// It is usable although --allow-vm does not name it. The other VM is not.
	if _, list := call(t, cs, "vm_list", nil); !strings.Contains(list, `"created":true`) || !strings.Contains(list, `"template":"Win"`) || !strings.Contains(list, `"hidden":1`) || !strings.Contains(list, `"templates":["Win"]`) || strings.Contains(list, "win.vhdx") || strings.Contains(list, "Created by") {
		t.Errorf("vm_list: %s", list)
	}
	folder := c.Folder
	out, res, text = callJSON(t, cs, "vm_delete", map[string]any{"vm": "new"})
	if res.IsError || out.AccountRemoved == nil || !*out.AccountRemoved || out.Left != "" {
		t.Fatalf("%s", text)
	}
	if r := h.calls[1]; r.Op != "delete" || r.VM != newID || r.Path != folder || len(h.accounts) != 1 || h.accounts[0] != newID {
		t.Errorf("sent %+v, accounts %q", r, h.accounts)
	}
	empty(t, h)
	all := records()
	var details []string
	for _, r := range all {
		details = append(details, r.Tool+": "+r.Detail)
	}
	joined := strings.Join(details, "\n")
	for _, want := range []string{"vm_create: template Win differencing", "vm_create: created in ", "vm_delete: deleted, account removed true"} {
		if !strings.Contains(joined, want) {
			t.Errorf("%q is not recorded:\n%s", want, joined)
		}
	}
}

func TestCreateFromISO(t *testing.T) {
	d, h := createDeps(t)
	d.Policy.MaxCPU, d.Policy.MaxMemoryMB, d.Policy.MaxDiskMB = 1, 2049, 10<<10
	cs := connect(t, d)
	out, res, text := callJSON(t, cs, "vm_create", map[string]any{"name": "new", "iso": isoOf(t, d), "generation": 1})
	if res.IsError || out.CPU != 1 || out.MemoryMB != 2048 || out.DiskGB != 10 || out.DiskMode != "" || out.Template != "" || out.TPM == nil || *out.TPM || out.Switch != "" {
		t.Fatal(text)
	}
	if c := h.calls[0].Create; c.SecureBoot != "off" || c.ISO == "" || c.Source != "" || c.Switch != "" || c.DiskGB != 10 {
		t.Errorf("sent %+v", c)
	}
}

// Nothing of the host changes before the request is known to be possible.
func TestCreateRefused(t *testing.T) {
	win := func(more map[string]any) map[string]any {
		args := map[string]any{"name": "new", "template": "Win"}
		for k, v := range more {
			args[k] = v
		}
		return args
	}
	marked := func(name, mark string) worker.VM { return worker.VM{ID: newID, Name: name, Mark: mark} }
	for name, c := range map[string]struct {
		args   map[string]any
		change func(*Deps, *createHost)
		want   string
	}{
		"no permission":              {win(nil), func(d *Deps, _ *createHost) { d.Policy.AllowCreate = false }, "--allow-create"},
		"elevated":                   {win(nil), func(d *Deps, _ *createHost) { d.Elevated = true }, "elevated"},
		"neither source":             {map[string]any{"name": "new"}, nil, "either template or iso"},
		"both sources":               {win(map[string]any{"iso": `C:\a.iso`}), nil, "either template or iso"},
		"no name":                    {map[string]any{"template": "Win"}, nil, "name is required"},
		"blank name":                 {win(map[string]any{"name": " "}), nil, "visible characters"},
		"name with a line":           {win(map[string]any{"name": "a\nb"}), nil, "visible characters"},
		"name that is an ID":         {win(map[string]any{"name": newID}), nil, "form of an ID"},
		"long name":                  {win(map[string]any{"name": strings.Repeat("a", maxName+1)}), nil, "1 to 100"},
		"name of another VM":         {win(map[string]any{"name": "PROD"}), nil, "this name cannot be used"},
		"unknown template":           {win(map[string]any{"template": "none"}), nil, "not allowed"},
		"disk size of a template":    {win(map[string]any{"disk_gb": 1}), nil, "only for iso"},
		"disk mode of an ISO":        {map[string]any{"name": "new", "iso": `C:\a.iso`, "disk_mode": "full"}, nil, "only for template"},
		"large disk":                 {map[string]any{"name": "new", "iso": `C:\a.iso`, "disk_gb": 65}, nil, "--max-disk"},
		"ISO elsewhere":              {map[string]any{"name": "new", "iso": `C:\a.iso`}, nil, "--allow-iso"},
		"ISO without permission":     {map[string]any{"name": "new", "iso": `C:\a.iso`}, func(d *Deps, _ *createHost) { d.Policy.ISO = nil }, "--allow-iso"},
		"processors":                 {win(map[string]any{"cpu": 3}), nil, "--max-cpu"},
		"memory":                     {win(map[string]any{"memory_mb": 4098}), nil, "--max-memory"},
		"odd memory":                 {win(map[string]any{"memory_mb": 1025}), nil, "even"},
		"generation 1 with TPM":      {win(map[string]any{"generation": 1, "tpm": true}), nil, "generation 2"},
		"generation 1, secure boot":  {win(map[string]any{"generation": 1, "secure_boot": "linux"}), nil, "generation 2"},
		"generation 3":               {win(map[string]any{"generation": 3}), nil, "from 1 to 2"},
		"another switch":             {win(map[string]any{"switch": "other"}), nil, "not allowed"},
		"switches without permision": {win(map[string]any{"switch": "lan"}), func(d *Deps, _ *createHost) { d.Policy.Switches = nil }, "--allow-switch"},
		"too many": {win(nil), func(_ *Deps, h *createHost) {
			h.vms = append(h.vms, marked("a", "Created by tweezers "+newID), marked("b", "Creating by tweezers f"))
		}, "--max-vms"},
		"no certificate":            {win(map[string]any{"tpm": true}), func(_ *Deps, h *createHost) { h.tpm = false }, "Hyper-V Manager"},
		"differencing template":     {win(nil), func(_ *Deps, h *createHost) { h.image.Type = "differencing" }, "differencing disk"},
		"differencing, full copy":   {win(map[string]any{"disk_mode": "full"}), func(_ *Deps, h *createHost) { h.image.Type = "differencing" }, "differencing disk"},
		"no space for a full copy":  {win(map[string]any{"disk_mode": "full"}), func(_ *Deps, h *createHost) { h.image.FileBytes = 1 << 62 }, "free space"},
		"unreadable template":       {win(nil), func(_ *Deps, h *createHost) { h.fail = "image" }, "cannot read"},
		"template that is writable": {win(nil), func(d *Deps, _ *createHost) { os.Chmod(d.Policy.Templates[0].Path, 0o600) }, "read-only"},
		"missing template":          {win(nil), func(d *Deps, _ *createHost) { d.Policy.Templates[0].Path = `C:\secret\none.vhdx` }, "cannot be opened"},
		"missing folder":            {win(nil), func(d *Deps, h *createHost) { d.Policy.CreateDir = filepath.Join(h.disks, "none") }, "--create-dir"},
	} {
		t.Run(name, func(t *testing.T) {
			d, h := createDeps(t)
			if c.change != nil {
				c.change(&d, h)
			}
			res, text := call(t, connect(t, d), "vm_create", c.args)
			if !res.IsError || !strings.Contains(text, c.want) || strings.Contains(text, "secret") || strings.Contains(text, "win.vhdx") {
				t.Errorf("%t: %s", res.IsError, text)
			}
			if len(h.calls) != 0 {
				t.Errorf("sent %+v", h.calls)
			}
			empty(t, h)
		})
	}
}

func TestCreateFullCopyOfWritableTemplate(t *testing.T) {
	d, h := createDeps(t)
	if err := os.Chmod(d.Policy.Templates[0].Path, 0o600); err != nil {
		t.Fatal(err)
	}
	if res, text := call(t, connect(t, d), "vm_create", map[string]any{"name": "new", "template": "Win", "disk_mode": "full"}); res.IsError || !h.calls[0].Create.FullCopy {
		t.Error(text)
	}
}

func TestCreateCleansUp(t *testing.T) {
	d, h := createDeps(t)
	h.fail = "create"
	cs := connect(t, d)
	args := map[string]any{"name": "new", "template": "Win"}
	if res, text := call(t, cs, "vm_create", args); !res.IsError || !strings.Contains(text, "refused") || strings.Contains(text, "remain") {
		t.Error(text)
	}
	empty(t, h)
	h.leave = "unexpected.txt"
	if res, text := call(t, cs, "vm_create", args); !res.IsError || !strings.Contains(text, "Files remain in "+filepath.Join(h.disks, "tweezers")) {
		t.Error(text)
	}
}

func TestDeleteRefused(t *testing.T) {
	for name, c := range map[string]struct {
		vm     string
		change func(*Deps, *createHost)
		want   string
	}{
		"no permission":           {"lab", func(d *Deps, _ *createHost) { d.Policy.AllowCreate = false }, "--allow-create"},
		"elevated":                {"new", func(d *Deps, _ *createHost) { d.Elevated = true }, "elevated"},
		"a VM of the user":        {"lab", nil, "did not create"},
		"a VM not allowed":        {"prod", nil, ""},
		"a copy":                  {"new", func(_ *Deps, h *createHost) { h.vms[2].ID = "33333333-3333-4444-5555-666666666666" }, ""},
		"an unfinished VM":        {"new", func(_ *Deps, h *createHost) { h.vms[2].Mark = "Creating by tweezers f" }, ""},
		"moved":                   {"new", func(_ *Deps, h *createHost) { h.vms[2].Folder = h.disks }, "no longer in the folder"},
		"a mark without a folder": {"new", func(_ *Deps, h *createHost) { h.vms[2].Mark = "Created by tweezers " + newID }, "no longer in the folder"},
		"disk is a template": {"new", func(d *Deps, h *createHost) {
			d.Policy.Templates = append(d.Policy.Templates, policy.Template{Name: "b", Path: filepath.Join(h.vms[2].Folder, "disk.vhdx")})
		}, "used as a template"},
		"disk is read-only": {"new", func(_ *Deps, h *createHost) { os.Chmod(filepath.Join(h.vms[2].Folder, "disk.vhdx"), 0o400) }, "read-only file"},
	} {
		t.Run(name, func(t *testing.T) {
			d, h := createDeps(t)
			if res, text := call(t, connect(t, d), "vm_create", map[string]any{"name": "new", "template": "Win"}); res.IsError {
				t.Fatal(text)
			}
			folder := h.vms[2].Folder
			if c.change != nil {
				c.change(&d, h)
			}
			res, text := call(t, connect(t, d), "vm_delete", map[string]any{"vm": c.vm})
			if !res.IsError || !strings.Contains(text, c.want) || len(h.calls) != 1 || len(h.accounts) != 0 {
				t.Errorf("%s; sent %d, accounts %q", text, len(h.calls), h.accounts)
			}
			if _, err := os.Stat(filepath.Join(folder, "disk.vhdx")); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestDeleteReportsWhatRemains(t *testing.T) {
	d, h := createDeps(t)
	h.leave = "notes of the user.txt"
	d.RemoveAccount = func(string) (bool, error) { return false, errors.New("no access") }
	cs := connect(t, d)
	if res, text := call(t, cs, "vm_create", map[string]any{"name": "new", "template": "Win"}); res.IsError {
		t.Fatal(text)
	}
	folder := h.vms[2].Folder
	out, res, text := callJSON(t, cs, "vm_delete", map[string]any{"vm": "new"})
	if res.IsError || out.Left != folder || !strings.Contains(out.Message, "tweezers credential delete "+newID) || out.AccountRemoved == nil || *out.AccountRemoved {
		t.Errorf("%s", text)
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 1 || entries[0].Name() != h.leave {
		t.Errorf("%v, %v", entries, err)
	}
}

// Without --allow-create the mark permits nothing.
func TestCreatedVMNeedsThePermission(t *testing.T) {
	d, h := createDeps(t)
	if res, text := call(t, connect(t, d), "vm_create", map[string]any{"name": "new", "template": "Win"}); res.IsError {
		t.Fatal(text)
	}
	d.Policy.AllowCreate = false
	if res, text := call(t, connect(t, d), "vm_info", map[string]any{"vm": h.vms[2].ID}); !res.IsError {
		t.Error(text)
	}
}
