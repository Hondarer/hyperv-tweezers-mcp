package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sys/windows"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/vmfolder"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/vmlock"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const createTimeoutMs = 60 * 60000 // a full copy of a template can take long

var (
	diskModes   = []string{"differencing", "full"}
	secureBoots = []string{"windows", "linux", "off"}
)

func (d Deps) addCreate(s *server) {
	addTool(s, &mcp.Tool{
		Name: "vm_create",
		Description: "Create a VM from a template or an ISO file that the user allowed, and leave it off. Start it with vm_power. " +
			"Without switch it has no network. Delete it with vm_delete when it is no longer needed." + goesOn,
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(true)},
	}, d.create, length("name", 1, maxName), oneOf("disk_mode", diskModes), oneOf("secure_boot", secureBoots),
		atLeast("disk_gb", 1), between("generation", 1, 2), atLeast("cpu", 1), atLeast("memory_mb", 32))
	addTool(s, &mcp.Tool{
		Name: "vm_delete",
		Description: "Delete a VM that tweezers created, with its disks, its checkpoints and its stored account. " +
			"A running VM is turned off without asking. Other VMs cannot be deleted." + goesOn,
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)},
	}, d.delete)
}

type createIn struct {
	Name       string `json:"name" jsonschema:"name of the new VM, up to 100 characters"`
	Template   string `json:"template,omitempty" jsonschema:"name of a template from vm_list; give this or iso"`
	ISO        string `json:"iso,omitempty" jsonschema:"absolute host path of an allowed ISO to install from; give this or template"`
	DiskMode   string `json:"disk_mode,omitempty" jsonschema:"only with template: differencing (default, fast, needs a read-only template file) or full (copies the template)"`
	DiskGB     int    `json:"disk_gb,omitempty" jsonschema:"only with iso: size of the empty disk, default 64"`
	Generation int    `json:"generation,omitempty" jsonschema:"1 or 2 (default); must fit the installed system of a template"`
	SecureBoot string `json:"secure_boot,omitempty" jsonschema:"windows (default), linux or off; generation 1 has only off"`
	TPM        bool   `json:"tpm,omitempty" jsonschema:"add a virtual TPM, which the setup of Windows 11 requires"`
	CPU        int    `json:"cpu,omitempty" jsonschema:"number of virtual processors, default 2"`
	MemoryMB   int    `json:"memory_mb,omitempty" jsonschema:"fixed memory, default 4096"`
	Switch     string `json:"switch,omitempty" jsonschema:"allowed virtual switch to connect to; without it the VM has no network"`
}

// createResult describes the new VM.
type createResult struct {
	ID         string `json:"id,omitempty" jsonschema:"ID of the new VM"`
	Name       string `json:"name,omitempty"`
	Template   string `json:"template,omitempty"`
	Generation int    `json:"generation,omitempty"`
	CPU        int    `json:"cpu,omitempty"`
	MemoryMB   int    `json:"memory_mb,omitempty"`
	DiskMode   string `json:"disk_mode,omitempty"`
	DiskGB     int    `json:"disk_gb,omitempty"`
	TPM        *bool  `json:"tpm,omitempty"`
	Switch     string `json:"switch,omitempty"`
}

type createOut struct {
	operationOut
	createResult
}

var errElevated = errors.New("creating and deleting VMs is disabled when elevated; join Hyper-V Administrators and run tweezers without elevation")

// complete fills in the defaults and checks what does not need the host.
func (in *createIn) complete(p policy.Policy) error {
	limits := p.Permitted()
	switch {
	case (in.Template == "") == (in.ISO == ""):
		return errors.New("give either template or iso")
	case in.Template == "" && in.DiskMode != "":
		return errors.New("disk_mode is only for template")
	case in.Template != "" && in.DiskGB != 0:
		return errors.New("disk_gb is only for iso; the disk has the size of the template")
	}
	in.Generation = cmp.Or(in.Generation, 2)
	if in.SecureBoot == "" {
		in.SecureBoot = "windows"
		if in.Generation == 1 {
			in.SecureBoot = "off"
		}
	}
	if in.Generation == 1 && (in.SecureBoot != "off" || in.TPM) {
		return errors.New("secure boot and a TPM need generation 2")
	}
	if in.Template != "" {
		in.DiskMode = cmp.Or(in.DiskMode, "differencing")
	} else {
		in.DiskGB = cmp.Or(in.DiskGB, min(policy.DefaultMaxDiskMB>>10, limits.MaxDiskGB))
	}
	in.CPU = cmp.Or(in.CPU, min(policy.DefaultCreateCPU, limits.CreateMaxCPU))
	in.MemoryMB = cmp.Or(in.MemoryMB, min(policy.DefaultCreateMemoryMB, limits.CreateMaxMemoryMB)&^1)
	switch {
	case in.DiskGB > limits.MaxDiskGB:
		return fmt.Errorf("disk_gb can be at most %d; the user can allow more with --max-disk", limits.MaxDiskGB)
	case in.CPU > limits.CreateMaxCPU:
		return fmt.Errorf("cpu can be at most %d; the user can allow more with --max-cpu", limits.CreateMaxCPU)
	case in.MemoryMB > limits.CreateMaxMemoryMB:
		return fmt.Errorf("memory_mb can be at most %d; the user can allow more with --max-memory", limits.CreateMaxMemoryMB)
	case in.MemoryMB%2 != 0:
		return errors.New("memory_mb must be even")
	}
	return nil
}

// checkVMName refuses names that hide something or that tweezers would take for an ID.
func checkVMName(name string) error {
	if n := utf8.RuneCountInString(name); n > maxName || strings.TrimSpace(name) == "" || policy.IsID(name) ||
		strings.ContainsFunc(name, func(r rune) bool { return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) }) {
		return fmt.Errorf("the name must have 1 to %d visible characters and not the form of an ID", maxName)
	}
	return nil
}

func (d Deps) create(ctx context.Context, call *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, createOut, error) {
	rec := audit.Record{Tool: "vm_create"}
	err := checkVMName(in.Name)
	if err == nil {
		rec.VM = in.Name
		err = d.Policy.Check(policy.Create)
	}
	if err == nil && d.Elevated {
		err = errElevated
	}
	var template policy.Template
	if err == nil {
		err = in.complete(d.Policy)
	}
	if err == nil && in.Template != "" {
		template, err = d.Policy.Template(in.Template)
		in.Template = template.Name
	}
	if err == nil && in.ISO != "" {
		err = d.Policy.Check(policy.ISO)
	}
	if err == nil && in.Switch != "" {
		err = d.Policy.Check(policy.Network)
	}
	var sw worker.Switch
	if err == nil && in.Switch != "" {
		var res *worker.Response
		if res, err = d.Worker.Call(ctx, worker.Request{Op: "switches"}); err == nil {
			sw, err = d.Policy.ResolveSwitch(res.Switches, in.Switch)
		}
	}
	// The files stay open until the VM is there, so that nobody replaces them meanwhile.
	var files []*os.File
	c := worker.Creation{Name: in.Name, Template: in.Template, FullCopy: in.DiskMode == "full", DiskGB: in.DiskGB, Generation: in.Generation,
		SecureBoot: in.SecureBoot, TPM: in.TPM, CPU: in.CPU, MemoryMB: in.MemoryMB, Switch: sw.ID}
	if err == nil && in.ISO != "" {
		var f *os.File
		if f, c.ISO, err = d.openISO(in.ISO); err == nil {
			files = append(files, f)
		}
	}
	if err == nil && in.Template != "" {
		var f *os.File
		if f, c.Source, err = openTemplate(template, c.FullCopy); err == nil {
			files = append(files, f)
		}
	}
	closeFiles := func() {
		for _, f := range files {
			f.Close()
		}
	}
	if err == nil {
		source := "template " + in.Template + " " + in.DiskMode
		if in.ISO != "" {
			source = fmt.Sprintf("ISO %s, disk %d GB", c.ISO, in.DiskGB)
		}
		rec.Detail = fmt.Sprintf("%s, generation %d, secure boot %s, TPM %t, %d processors, %d MB, switch %q", source, in.Generation, in.SecureBoot, in.TPM, in.CPU, in.MemoryMB, sw.Name)
		err = d.ops.room()
	}
	if err := d.record(ctx, rec, err); err != nil {
		closeFiles()
		return nil, createOut{}, err
	}
	out, err := d.run(ctx, call, worker.VM{Name: in.Name}, rec, func(ctx context.Context, watch func(int)) (operationResult, error) {
		defer closeFiles()
		id, folder, err := d.build(ctx, c, watch)
		if err != nil {
			return operationResult{}, err
		}
		done := rec
		done.VMID, done.Detail = id, "created in "+folder
		_ = d.record(ctx, done, nil) // the VM is there; an error would suggest that it is not
		return operationResult{createResult: createResult{ID: id, Name: in.Name, Template: in.Template, Generation: in.Generation, CPU: in.CPU,
			MemoryMB: in.MemoryMB, DiskMode: in.DiskMode, DiskGB: in.DiskGB, TPM: &in.TPM, Switch: sw.Name}}, nil
	})
	return nil, createOut{out.operationOut, out.createResult}, err
}

// openTemplate opens the virtual disk and returns the path behind all links. A differencing disk breaks when its parent
// changes, and Hyper-V does not reliably notice that, so the file must be protected against a change by accident.
func openTemplate(t policy.Template, fullCopy bool) (*os.File, string, error) {
	f, path, err := openLocked(t.Path)
	if err != nil || !strings.EqualFold(filepath.Ext(path), ".vhdx") {
		f.Close()
		return nil, "", errors.New("the file of this template cannot be opened; it may be missing or in use by a running VM")
	}
	if info, err := f.Stat(); !fullCopy && (err != nil || !vmfolder.ReadOnly(info)) {
		f.Close()
		return nil, "", errors.New("the file of this template is not read-only, and a change of it would break the VMs that use it. The user can set the read-only attribute of the file, or use disk_mode full")
	}
	return f, path, nil
}

// build creates the folder and the VM. It leaves nothing behind when it fails, or tells what remains.
func (d Deps) build(ctx context.Context, c worker.Creation, watch func(int)) (id, folder string, err error) {
	// One at a time, or two calls could both find room for the last VM.
	unlock, err := vmlock.Lock(ctx, "create", "host")
	if err != nil {
		return "", "", err
	}
	defer unlock()
	ctx = context.WithoutCancel(ctx) // half a VM is of no use
	res, err := d.Worker.Call(ctx, worker.Request{Op: "list"})
	if err != nil {
		return "", "", err
	}
	n, limit := 0, d.Policy.Permitted().MaxVMs
	for _, vm := range res.VMs {
		if vm.Created() || vm.Unfinished() {
			n++
		}
		if strings.EqualFold(vm.Name, c.Name) {
			return "", "", errors.New("this name cannot be used; choose another one")
		}
	}
	if n >= limit {
		return "", "", fmt.Errorf("the host has %d VMs that tweezers created, and %d are allowed; delete one with vm_delete, or the user can allow more with --max-vms", n, limit)
	}
	host, err := d.host(ctx)
	if err != nil {
		return "", "", err
	}
	if c.TPM && !host.TPM {
		return "", "", errors.New("this host is not prepared for virtual TPMs. The user can prepare it by turning on the TPM of any generation 2 VM once in Hyper-V Manager")
	}
	base, err := vmfolder.Base(d.Policy.CreateDir, host.DiskFolder)
	if err != nil {
		return "", "", err
	}
	if c.Source != "" {
		if err := d.checkTemplate(ctx, c, base); err != nil {
			return "", "", err
		}
	}
	if c.Folder, err = vmfolder.New(base, d.Policy.CreateDir == ""); err != nil {
		return "", "", err
	}
	res, err = d.Manage.Call(ctx, worker.Request{Op: "create", Create: &c, TimeoutMs: createTimeoutMs, Watch: watch})
	if err == nil && res.Created == "" {
		err = errors.New("the worker returned no ID for the new VM")
	}
	if err != nil {
		if left := d.clear(c.Folder); left != "" {
			err = fmt.Errorf("%w. Files remain in %s; the user can delete them", err, left)
		}
		return "", "", err
	}
	return res.Created, c.Folder, nil
}

func (d Deps) host(ctx context.Context) (worker.Host, error) {
	res, err := d.Worker.Call(ctx, worker.Request{Op: "host"})
	if err != nil {
		return worker.Host{}, err
	}
	if res.Host == nil || !policy.IsLocalPath(res.Host.DiskFolder) {
		return worker.Host{}, errors.New("the folder for virtual disks in the settings of Hyper-V is not on a drive; the user can choose a folder with --create-dir")
	}
	return *res.Host, nil
}

func (d Deps) checkTemplate(ctx context.Context, c worker.Creation, base string) error {
	res, err := d.Worker.Call(ctx, worker.Request{Op: "image", Path: c.Source})
	if err != nil || res.Image == nil {
		return errors.New("Hyper-V cannot read the virtual disk of this template")
	}
	if res.Image.Type == "differencing" {
		// Its own parent could change and break the new VMs, and nothing would protect that file.
		return errors.New("the virtual disk of this template is a differencing disk; the user can merge it or convert it into another file in Hyper-V Manager")
	}
	if !c.FullCopy {
		return nil
	}
	dir := base
	if _, err := os.Stat(dir); err != nil {
		dir = filepath.Dir(dir) // the default folder is created later
	}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(name, &free, nil, nil); err == nil && free < uint64(res.Image.FileBytes) {
		return errors.New("the drive for the new VM has too little free space for a full copy of the template")
	}
	return nil
}

// clear deletes the folder of a VM that is gone and returns it if something remains in it.
func (d Deps) clear(folder string) (left string) {
	if err := vmfolder.Remove(folder, d.Policy.CreateDir == ""); err != nil {
		log.Printf("delete the folder of a VM: %v", err)
		return folder
	}
	return ""
}

type deleteIn struct {
	VM string `json:"vm" jsonschema:"VM name or ID"`
}

type deleteResult struct {
	AccountRemoved *bool  `json:"account_removed,omitempty" jsonschema:"the stored account of the VM was deleted too"`
	Left           string `json:"left,omitempty" jsonschema:"folder with files that tweezers did not delete"`
}

type deleteOut struct {
	operationOut
	deleteResult
}

func (d Deps) delete(ctx context.Context, call *mcp.CallToolRequest, in deleteIn) (*mcp.CallToolResult, deleteOut, error) {
	rec := audit.Record{Tool: "vm_delete", VM: in.VM}
	invalid := d.Policy.Check(policy.Create)
	if invalid == nil && d.Elevated {
		invalid = errElevated
	}
	vm, err := d.admit(ctx, policy.Create, &rec, cmp.Or(invalid, d.ops.room()))
	if err != nil {
		return nil, deleteOut{}, err
	}
	if !vm.Created() {
		return nil, deleteOut{}, d.record(ctx, rec, errors.New("tweezers did not create this VM, so it does not delete it; the user can delete it in Hyper-V Manager"))
	}
	out, err := d.run(ctx, call, vm, rec, func(ctx context.Context, watch func(int)) (operationResult, error) {
		unlock, err := vmlock.Lock(ctx, "settings", vm.ID)
		if err != nil {
			return operationResult{}, err
		}
		defer unlock()
		ctx = context.WithoutCancel(ctx)
		if err := d.checkFolder(vm); err != nil {
			return operationResult{}, err
		}
		if _, err := d.Manage.Call(ctx, worker.Request{Op: "delete", VM: vm.ID, Path: vm.Folder, TimeoutMs: manageTimeoutMs, Watch: watch}); err != nil {
			return operationResult{}, err
		}
		r := deleteResult{Left: d.clear(vm.Folder)}
		message := "The VM was deleted."
		if r.Left != "" {
			message += " Some files in its folder were not deleted; the user can check them."
		}
		removed, err := false, error(nil)
		if d.RemoveAccount != nil {
			removed, err = d.RemoveAccount(vm.ID)
		}
		if err != nil {
			message += " Its stored account could not be deleted; the user can do that with: tweezers credential delete " + vm.ID
		}
		r.AccountRemoved = &removed
		done := rec
		done.Detail = fmt.Sprintf("deleted, account removed %t, left %q", removed, r.Left)
		_ = d.record(ctx, done, nil)
		return operationResult{operationOut: operationOut{Message: message}, deleteResult: r}, nil
	})
	return nil, deleteOut{out.operationOut, out.deleteResult}, err
}

// checkFolder makes sure, before anything is deleted, that the folder belongs to the VM and holds nothing worth keeping.
func (d Deps) checkFolder(vm worker.VM) error {
	if !policy.IsLocalPath(vm.Folder) || vm.OwnFolder() == "" || !strings.EqualFold(filepath.Base(vm.Folder), vm.OwnFolder()) {
		return errors.New("the VM is no longer in the folder that tweezers created for it, so tweezers does not delete it; the user can delete it in Hyper-V Manager")
	}
	var templates []string
	for _, t := range d.Policy.Templates {
		templates = append(templates, t.Path)
	}
	return vmfolder.Check(vm.Folder, templates)
}
