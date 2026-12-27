// Package doctor checks a tweezers configuration without operating a guest.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/version"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/vmfolder"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

type Check struct {
	Item   string `json:"item"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix"`
}

type Config struct {
	Worker interface {
		Call(context.Context, worker.Request) (*worker.Response, error)
	}
	Policy   policy.Policy
	Accounts func() ([]cred.Credential, error)
	AuditLog string
}

// used holds the integration services that tweezers needs: for vm_wait, for shutdown and restart, and to tell whether the
// guest runs Windows or Linux.
var used = []string{"heartbeat", "shutdown", "key_value"}

type report []Check

func (r *report) add(item, status, detail, fix string) {
	*r = append(*r, Check{item, status, detail, fix})
}

// Run never forwards worker errors: even a failed request can name another VM.
func (c Config) Run(ctx context.Context) []Check {
	var r report
	r.add("tweezers", "ok", version.Version, "")
	if windows.GetCurrentProcessToken().IsElevated() {
		status := "warning"
		if len(c.Policy.CopyTo)+len(c.Policy.CopyFrom) > 0 {
			status = "error"
		}
		r.add("elevated", status, "yes (file transfers disabled)", "Join Hyper-V Administrators and run without elevation.")
	} else {
		r.add("elevated", "ok", "no", "")
	}

	// The client checks the protocol before sending the first request.
	var list *worker.Response
	err := worker.ErrStart
	if c.Worker != nil {
		list, err = c.Worker.Call(ctx, worker.Request{Op: "list"})
	}
	protocol := fmt.Sprintf("protocol %d", worker.ProtocolVersion)
	started := !errors.Is(err, worker.ErrStart)
	if !started {
		if errors.Is(err, worker.ErrProtocol) {
			r.add("worker", "error", "protocol mismatch, expected "+protocol, "Use both executables from the same release.")
		} else {
			r.add("worker", "error", "could not start or verify "+protocol, "Check --worker and use both executables from the same release.")
		}
		r.add("Hyper-V", "warning", "skipped because the worker is unavailable", "Fix the worker first.")
	} else {
		c.version(ctx, &r, protocol)
		if err != nil {
			r.add("Hyper-V", "error", "cannot list VMs", "Check the Hyper-V service and membership in Hyper-V Administrators.")
		} else {
			r.add("Hyper-V", "ok", "connected", "")
		}
	}
	if len(c.Policy.AllowVMs) == 0 && !c.Policy.AllowCreate {
		r.add("--allow-vm", "warning", "no VM allowed", "Use --allow-vm to select a VM.")
	} else if err != nil {
		r.add("--allow-vm", "warning", "VM checks skipped because the VM list is unavailable", "Restore access to Hyper-V.")
	} else {
		if len(c.Policy.AllowVMs) == 0 {
			r.add("--allow-vm", "ok", "only VMs that tweezers created are allowed", "")
		}
		c.vms(ctx, &r, list.VMs)
	}
	if c.Policy.AllowCreate {
		var vms []worker.VM
		if err == nil {
			vms = list.VMs
		}
		c.create(ctx, &r, vms, err == nil)
	}
	if len(c.Policy.Switches) > 0 {
		if started {
			c.switches(ctx, &r)
		} else {
			r.add("--allow-switch", "warning", "skipped because the worker is unavailable", "Fix the worker first.")
		}
	}
	r.folders("--allow-copy-to", c.Policy.CopyTo)
	r.folders("--allow-copy-from", c.Policy.CopyFrom)
	r.folders("--allow-iso", c.Policy.ISO)
	r.audit(c.AuditLog)
	return r
}

// version tells whether both executables come from the same build. The protocol can be the same in different releases.
func (c Config) version(ctx context.Context, r *report, protocol string) {
	const fix = "Use both executables from the same release."
	res, err := c.Worker.Call(ctx, worker.Request{Op: "hello"})
	switch {
	case err != nil || res.Hello == nil || res.Hello.Version == "":
		r.add("worker", "warning", protocol+", version unknown", fix)
	case res.Hello.Version != version.Version:
		r.add("worker", "warning", fmt.Sprintf("%s, version %q differs from tweezers %q", protocol, res.Hello.Version, version.Version), fix)
	default:
		r.add("worker", "ok", protocol+", version "+res.Hello.Version, "")
	}
}

func (r *report) folders(option string, paths []string) {
	for _, path := range paths {
		if f, err := os.Stat(path); err != nil || !f.IsDir() {
			r.add(option, "error", fmt.Sprintf("folder unavailable: %q", path), "Choose an existing folder you can access.")
		} else {
			r.add(option, "ok", fmt.Sprintf("folder found: %q", path), "")
		}
	}
}

func (c Config) vms(ctx context.Context, r *report, vms []worker.VM) {
	for _, value := range c.Policy.AllowVMs {
		n := 0
		for _, vm := range vms {
			if policy.Means(value, vm) {
				n++
			}
		}
		item := fmt.Sprintf("--allow-vm %q", value)
		switch n {
		case 0:
			r.add(item, "error", "VM not found", "Check the VM name or ID.")
		case 1:
			r.add(item, "ok", "found", "")
		default:
			r.add(item, "error", "multiple VMs have this name", "Allow only the intended IDs.")
		}
	}
	var allowed []worker.VM
	for _, vm := range vms {
		if c.Policy.Allowed(vm) {
			allowed = append(allowed, vm)
		}
	}
	if len(allowed) == 0 {
		return
	}
	var accounts []cred.Credential
	var err error
	if c.Accounts != nil {
		accounts, err = c.Accounts()
	}
	for _, vm := range allowed {
		name := fmt.Sprintf("VM %q (%s) ", vm.Name, vm.ID)
		kernel := c.status(ctx, r, name, vm.ID)
		item := name + "account stored"
		switch {
		case c.Accounts == nil || err != nil:
			r.add(item, "error", "unknown", "Check access to Windows Credential Manager.")
		case slices.ContainsFunc(accounts, func(a cred.Credential) bool { return strings.EqualFold(vm.ID, a.VMID) }):
			r.add(item, "ok", "yes", "")
		case vm.Template() != "" && slices.ContainsFunc(accounts, func(a cred.Credential) bool { return a.VMID == cred.TemplateID(vm.Template()) }):
			r.add(item, "ok", "yes, that of its template", "")
		case c.Policy.AllowExec || len(c.Policy.CopyTo)+len(c.Policy.CopyFrom) > 0:
			r.add(item, "error", "no", "Use tweezers credential set VM for guest operations.")
		default:
			r.add(item, "ok", "no", "")
		}
		if i := slices.IndexFunc(accounts, func(a cred.Credential) bool { return strings.EqualFold(vm.ID, a.VMID) }); i >= 0 && kernel == "linux" {
			if accounts[i].HostKey == "" {
				r.add(name+"SSH server key stored", "warning", "no", "Repeat tweezers credential set VM while the VM runs. Without the key, only a Hyper-V socket is used.")
			} else {
				r.add(name+"SSH server key stored", "ok", "yes", "")
			}
		}
	}
}

// create checks what vm_create needs and looks for what it left behind. known tells that vms is the list of the host.
func (c Config) create(ctx context.Context, r *report, vms []worker.VM, known bool) {
	const item = "--allow-create"
	if windows.GetCurrentProcessToken().IsElevated() {
		r.add(item, "error", "creating and deleting VMs is disabled when elevated", "Join Hyper-V Administrators and run without elevation.")
	} else {
		r.add(item, "ok", "allowed", "")
	}
	for _, t := range c.Policy.Templates {
		item := fmt.Sprintf("--allow-template %q", t.Name)
		switch info, err := os.Stat(t.Path); {
		case err != nil || !info.Mode().IsRegular():
			r.add(item, "error", fmt.Sprintf("file unavailable: %q", t.Path), "Choose an existing .vhdx file you can access.")
		case !vmfolder.ReadOnly(info):
			r.add(item, "warning", "not read-only, so that only disk_mode full works", "Set the read-only attribute of the file. A change of it breaks the VMs that use it.")
		default:
			r.add(item, "ok", "found, read-only", "")
		}
	}
	if !known {
		r.add(item+" VMs", "warning", "skipped because the VM list is unavailable", "Restore access to Hyper-V.")
		return
	}
	n, limit := 0, c.Policy.Permitted().MaxVMs
	var used []string
	for _, vm := range vms {
		if !vm.Created() && !vm.Unfinished() {
			continue
		}
		n++
		used = append(used, filepath.Base(vm.Folder))
		if vm.Unfinished() {
			r.add(fmt.Sprintf("unfinished VM %q", vm.Name), "warning", fmt.Sprintf("in %q", vm.Folder), "If no VM is being created now, delete it in Hyper-V Manager, and then its folder.")
		}
	}
	if n >= limit {
		r.add("--max-vms", "warning", fmt.Sprintf("%d of %d VMs exist", n, limit), "Delete a VM with vm_delete or raise --max-vms.")
	} else {
		r.add("--max-vms", "ok", fmt.Sprintf("%d of %d VMs exist", n, limit), "")
	}
	res, err := c.Worker.Call(ctx, worker.Request{Op: "host"})
	if err != nil || res.Host == nil {
		r.add("host settings", "error", "cannot read the settings of Hyper-V", "Check the Hyper-V service.")
		return
	}
	if res.Host.TPM {
		r.add("virtual TPM", "ok", "prepared", "")
	} else {
		r.add("virtual TPM", "ok", "not prepared; for tpm in vm_create, turn on the TPM of any generation 2 VM once in Hyper-V Manager", "")
	}
	base, err := vmfolder.Base(c.Policy.CreateDir, res.Host.DiskFolder)
	if err != nil {
		r.add("--create-dir", "error", "Hyper-V has no folder for virtual disks", "Choose a folder with --create-dir.")
		return
	}
	if c.Policy.CreateDir != "" {
		r.folders("--create-dir", []string{base})
	}
	for _, folder := range vmfolder.Folders(base) {
		if !slices.ContainsFunc(used, func(u string) bool { return strings.EqualFold(u, filepath.Base(folder)) }) {
			// A user can remove the mark from the notes of a VM, and its files are still in use then.
			r.add("folder without a VM", "warning", fmt.Sprintf("%q", folder), "If no VM is being created now and no VM in Hyper-V Manager has its files there, delete the folder.")
		}
	}
}

// status returns the kernel of the guest if it is known.
func (c Config) status(ctx context.Context, r *report, name, id string) (kernel string) {
	res, err := c.Worker.Call(ctx, worker.Request{Op: "status", VM: id})
	if err != nil || res.Status == nil {
		r.add(name+"status", "error", "state and heartbeat unavailable", "Check the VM in Hyper-V Manager.")
	} else {
		s := res.Status
		kernel = s.Kernel
		if s.State == "running" {
			r.add(name+"state", "ok", s.State, "")
		} else {
			r.add(name+"state", "warning", s.State, "Run the VM for guest operations.")
		}
		if s.Heartbeat == "ok" || (s.Heartbeat == "off" && s.State != "running") {
			r.add(name+"heartbeat", "ok", s.Heartbeat, "")
		} else {
			r.add(name+"heartbeat", "warning", s.Heartbeat, "Check the heartbeat service and guest startup.")
		}
	}
	res, err = c.Worker.Call(ctx, worker.Request{Op: "info", VM: id})
	if err != nil || res.Info == nil || len(res.Info.Services) == 0 || slices.Contains(res.Info.Unavailable, "services") {
		r.add(name+"services", "error", "integration services unavailable", "Check integration services in Hyper-V Manager.")
		return kernel
	}
	for _, s := range res.Info.Services {
		item := name + "service " + s.Name
		switch {
		case s.Enabled:
			r.add(item, "ok", "enabled", "")
		case s.Name == "key_value":
			r.add(item, "warning", "disabled; vm_exec and file copies cannot tell Windows from Linux", "Enable this integration service in the settings of the VM.")
		case slices.Contains(used, s.Name):
			r.add(item, "warning", "disabled", "Enable this integration service in the settings of the VM.")
		default:
			r.add(item, "ok", "disabled; tweezers does not need it", "")
		}
	}
	return kernel
}

func (c Config) switches(ctx context.Context, r *report) {
	res, err := c.Worker.Call(ctx, worker.Request{Op: "switches"})
	if err != nil {
		r.add("--allow-switch", "error", "cannot list switches", "Check access to Virtual Switch Manager.")
		return
	}
	for _, value := range c.Policy.Switches {
		item := fmt.Sprintf("--allow-switch %q", value)
		if _, err := c.Policy.ResolveSwitch(res.Switches, value); err != nil {
			r.add(item, "error", err.Error(), "Check the switch ID in Virtual Switch Manager.")
		} else {
			r.add(item, "ok", "found", "")
		}
	}
}

func (r *report) audit(path string) {
	const item = "audit log"
	if path == "" {
		r.add(item, "ok", "not configured", "")
		return
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		if dir, err := os.Stat(filepath.Dir(path)); err == nil && dir.IsDir() {
			r.add(item, "warning", "file missing, folder exists, write access untested", "Check folder permissions before starting the server.")
		} else {
			r.add(item, "error", "folder unavailable", "Choose an existing folder for --audit-log.")
		}
		return
	}
	if err == nil && info.Mode().IsRegular() {
		if f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0); err == nil {
			f.Close()
			r.add(item, "ok", "writable", "")
			return
		}
	}
	r.add(item, "error", "cannot open for appending", "Check the --audit-log path and file permissions.")
}
