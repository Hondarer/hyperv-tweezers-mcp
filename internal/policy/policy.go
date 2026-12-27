// Package policy decides which VMs the agent may use and what it may do with them.
package policy

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

// Policy is fixed when the server starts. The zero value allows nothing.
type Policy struct {
	// AllowVMs holds VM names and IDs, compared without case. A value that has the form of an ID is never a name.
	AllowVMs []string
	// AllowInput permits keyboard and mouse input.
	AllowInput bool
	// AllowPower permits starting and stopping VMs, with the PowerActions that it holds.
	AllowPower Actions
	// AllowCheckpoint permits the CheckpointActions that it holds.
	AllowCheckpoint Actions
	// AllowExec permits running scripts in the guest.
	AllowExec bool
	// CopyTo and CopyFrom hold the folders of the host whose files may be sent to VMs, and that may receive files of
	// VMs. They are absolute paths, as are those in ISO.
	CopyTo, CopyFrom []string
	// CopyLimitMB is the largest file that may be copied. 0 means DefaultCopyLimitMB.
	CopyLimitMB int
	// ISO holds the folders whose ISO files may be inserted and ejected.
	ISO []string
	// MaxCPU and MaxMemoryMB permit changing the processors and the memory of VMs up to these values. 0 permits nothing.
	MaxCPU, MaxMemoryMB int
	// Switches holds the names and IDs of the virtual switches that VMs may be connected to and disconnected from.
	Switches []string

	// AllowCreate permits creating VMs, and using and deleting the VMs that tweezers created.
	AllowCreate bool
	// Templates are the virtual disks that new VMs may start from.
	Templates []Template
	// MaxVMs is how many created VMs the host may have, and MaxDiskMB the largest empty disk. 0 means the default.
	MaxVMs, MaxDiskMB int
	// CreateDir is the folder for created VMs. Empty means a folder below the one of Hyper-V for virtual disks.
	CreateDir string
}

// Template is a virtual disk with an installed system.
type Template struct{ Name, Path string }

// Limits of vm_create without --max-vms, --max-disk, --max-cpu and --max-memory.
const (
	DefaultMaxVMs         = 4
	DefaultMaxDiskMB      = 64 << 10
	DefaultCreateCPU      = 2
	DefaultCreateMemoryMB = 4096
)

var templateName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// IsTemplateName reports whether name can name a template.
func IsTemplateName(name string) bool { return templateName.MatchString(name) }

// Template returns the allowed template with this name.
func (p Policy) Template(name string) (Template, error) {
	for _, t := range p.Templates {
		if strings.EqualFold(t.Name, name) {
			return t, nil
		}
	}
	return Template{}, errors.New("this template is not allowed; vm_list returns the allowed ones, and the user can allow one with --allow-template")
}

// DefaultCopyLimitMB is the largest file that may be copied without --copy-limit.
const DefaultCopyLimitMB = 1024

// Allowed reports whether vm is on the allowlist, or was created by tweezers while AllowCreate is set. The ID of a new
// VM is not known when the server starts.
func (p Policy) Allowed(vm worker.VM) bool {
	if p.AllowCreate {
		if vm.Created() {
			return true
		}
		if vm.Unfinished() {
			return false // another call is still building it, or it is what a failure left behind
		}
	}
	for _, a := range p.AllowVMs {
		if Means(a, vm) {
			return true
		}
	}
	return false
}

var idForm = regexp.MustCompile(`^[0-9A-Fa-f]{8}(-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}$`)

// IsID reports whether s has the form of the ID of a VM or a switch.
func IsID(s string) bool { return idForm.MatchString(s) }

// Means reports whether nameOrID means vm. A value that has the form of an ID is compared only with IDs: a VM can
// have the ID of another one as its name, and allowing that ID must not allow both.
func Means(nameOrID string, vm worker.VM) bool {
	return means(nameOrID, vm.ID, vm.Name)
}

func means(nameOrID, id, name string) bool {
	if idForm.MatchString(nameOrID) {
		return strings.EqualFold(nameOrID, id)
	}
	return strings.EqualFold(nameOrID, name)
}

// AllowedSwitch reports whether the virtual switch is one of Switches. Names and IDs are told apart as for VMs.
func (p Policy) AllowedSwitch(s worker.Switch) bool {
	return slices.ContainsFunc(p.Switches, func(a string) bool { return means(a, s.ID, s.Name) })
}

// ResolveSwitch returns the allowed switch that nameOrID names. Names of switches are not unique.
func (p Policy) ResolveSwitch(switches []worker.Switch, nameOrID string) (worker.Switch, error) {
	var found []worker.Switch
	for _, s := range switches {
		if p.AllowedSwitch(s) && means(nameOrID, s.ID, s.Name) {
			found = append(found, s)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return worker.Switch{}, errors.New("this switch does not exist or is not allowed; the user can allow it with --allow-switch")
	}
	return worker.Switch{}, fmt.Errorf("%d allowed switches have this name; the user can allow one of them by its ID with --allow-switch", len(found))
}

// Within returns the folder that holds path and the path relative to it. It compares only the text: a link in the
// folder can still lead out of it, so open the result with os.Root.
func Within(folders []string, path string) (folder, rel string, err error) {
	if !IsLocalPath(path) {
		return "", "", errors.New("the path on the host must be absolute and start with a drive, such as C:\\work\\a.txt")
	}
	for _, folder := range folders {
		// IsLocal refuses what leaves the folder and names of devices, and the colon stands for a stream of a file.
		if rel, err := filepath.Rel(folder, path); err == nil && rel != "." && filepath.IsLocal(rel) && !strings.Contains(rel, ":") {
			return folder, rel, nil
		}
	}
	return "", "", errors.New("the path on the host is not in a folder that the user allowed; vm_list returns the allowed folders")
}

var localPath = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// IsLocalPath reports whether path is absolute and starts with a drive.
func IsLocalPath(path string) bool { return localPath.MatchString(path) }

// The actions that the options --allow-power and --allow-checkpoint take, in display order.
var (
	PowerActions      = []string{"start", "shutdown", "restart", "turn_off", "save", "pause", "resume"}
	CheckpointActions = []string{"list", "create", "apply", "delete"}
)

// Actions are the permitted actions of one option. The zero value permits none.
type Actions struct {
	// All permits every action, also those that a later version adds.
	All bool
	// Names holds the actions that the user chose.
	Names []string
}

// Add adds the comma-separated names in value. Each must be one of known.
func (a *Actions) Add(value string, known []string) error {
	names := strings.Split(value, ",")
	for _, name := range names {
		if !slices.Contains(known, name) {
			return fmt.Errorf("unknown action; use one or more of %s, separated by commas, or leave the value out for all", strings.Join(known, ","))
		}
	}
	a.Names = append(a.Names, names...)
	return nil
}

// Of returns the permitted ones of known.
func (a Actions) Of(known []string) []string {
	permitted := []string{}
	for _, name := range known {
		if a.All || slices.Contains(a.Names, name) {
			permitted = append(permitted, name)
		}
	}
	return permitted
}

// Permission is something that the user permits for all allowed VMs with an option, and with an action of it if the
// option has any.
type Permission struct{ option, action string }

var (
	Input = Permission{option: "input"}
	Exec  = Permission{option: "exec"}

	CopyTo   = Permission{option: "copy-to"}
	CopyFrom = Permission{option: "copy-from"}
	ISO      = Permission{option: "iso"}
	CPU      = Permission{option: "cpu"}
	Memory   = Permission{option: "memory"}
	Network  = Permission{option: "switch"}
	Create   = Permission{option: "create"}
)

// Power returns the permission for one of PowerActions.
func Power(action string) Permission { return Permission{"power", action} }

// Checkpoint returns the permission for one of CheckpointActions.
func Checkpoint(action string) Permission { return Permission{"checkpoint", action} }

// Check returns an error when need is not permitted.
func (p Policy) Check(need Permission) error {
	ok, what, option := false, need.action, "--allow-"+need.option+"="+need.action
	switch need.option {
	case "power":
		ok = slices.Contains(p.AllowPower.Of(PowerActions), need.action)
	case "checkpoint":
		ok = slices.Contains(p.AllowCheckpoint.Of(CheckpointActions), need.action)
	case "input":
		ok, what, option = p.AllowInput, "input", "--allow-input"
	case "exec":
		ok, what, option = p.AllowExec, "running scripts", "--allow-exec"
	case "copy-to":
		ok, what, option = len(p.CopyTo) != 0, "sending files to VMs", "--allow-copy-to with a folder"
	case "copy-from":
		ok, what, option = len(p.CopyFrom) != 0, "receiving files from VMs", "--allow-copy-from with a folder"
	case "iso":
		ok, what, option = len(p.ISO) != 0, "changing the ISO of a VM", "--allow-iso with a folder"
	case "cpu":
		ok, what, option = p.MaxCPU != 0, "changing the processors of a VM", "--max-cpu with a number"
	case "memory":
		ok, what, option = p.MaxMemoryMB != 0, "changing the memory of a VM", "--max-memory with a size"
	case "switch":
		ok, what, option = len(p.Switches) != 0, "changing the network of a VM", "--allow-switch with the name of a switch"
	case "create":
		ok, what, option = p.AllowCreate, "creating and deleting VMs", "--allow-create"
	}
	if ok {
		return nil
	}
	return fmt.Errorf("%s is not permitted; the user can permit it by adding %s to the options of tweezers", what, option)
}

// Permitted tells what a policy permits besides viewing. vm_list and "tweezers session status" return it.
type Permitted struct {
	Input      bool     `json:"input"`
	Exec       bool     `json:"exec"`
	Power      []string `json:"power" jsonschema:"the actions of vm_power"`
	Checkpoint []string `json:"checkpoint" jsonschema:"list, create, apply and delete stand for the tools vm_checkpoint_*"`

	CopyTo      []string `json:"copy_to" jsonschema:"folders of the host whose files vm_copy_to may send"`
	CopyFrom    []string `json:"copy_from" jsonschema:"folders of the host that vm_copy_from may write to"`
	CopyLimitMB int      `json:"copy_limit_mb" jsonschema:"largest file that can be copied"`
	ISO         []string `json:"iso" jsonschema:"folders of the host whose ISO files vm_dvd may use"`
	MaxCPU      int      `json:"max_cpu" jsonschema:"most processors that vm_configure may set; 0: no change is permitted"`
	MaxMemoryMB int      `json:"max_memory_mb" jsonschema:"most memory that vm_configure may set; 0: no change is permitted"`
	Switches    []string `json:"switches" jsonschema:"virtual switches that vm_network may use"`

	Create            bool     `json:"create" jsonschema:"vm_create, and vm_delete for created VMs"`
	Templates         []string `json:"templates" jsonschema:"names of the templates for vm_create"`
	MaxVMs            int      `json:"max_vms" jsonschema:"how many created VMs the host may have"`
	MaxDiskGB         int      `json:"max_disk_gb" jsonschema:"largest empty disk of vm_create"`
	CreateMaxCPU      int      `json:"create_max_cpu" jsonschema:"most processors of vm_create"`
	CreateMaxMemoryMB int      `json:"create_max_memory_mb" jsonschema:"most memory of vm_create"`
}

// Permitted returns what p permits.
func (p Policy) Permitted() Permitted {
	list := func(s []string) []string { return append([]string{}, s...) } // JSON writes null for a nil slice
	out := Permitted{
		Input: p.AllowInput, Exec: p.AllowExec, Power: p.AllowPower.Of(PowerActions), Checkpoint: p.AllowCheckpoint.Of(CheckpointActions),
		CopyTo: list(p.CopyTo), CopyFrom: list(p.CopyFrom), CopyLimitMB: cmp.Or(p.CopyLimitMB, DefaultCopyLimitMB),
		ISO: list(p.ISO), MaxCPU: p.MaxCPU, MaxMemoryMB: p.MaxMemoryMB, Switches: list(p.Switches),
		Create: p.AllowCreate, Templates: []string{},
	}
	if p.AllowCreate {
		for _, t := range p.Templates {
			out.Templates = append(out.Templates, t.Name) // not the path, which an agent cannot use
		}
		out.MaxVMs, out.MaxDiskGB = cmp.Or(p.MaxVMs, DefaultMaxVMs), cmp.Or(p.MaxDiskMB, DefaultMaxDiskMB)>>10
		out.CreateMaxCPU, out.CreateMaxMemoryMB = cmp.Or(p.MaxCPU, DefaultCreateCPU), cmp.Or(p.MaxMemoryMB, DefaultCreateMemoryMB)
	}
	return out
}

// ResolveCheckpoint returns the checkpoint that nameOrID names. Names are not unique.
func ResolveCheckpoint(list []worker.Checkpoint, nameOrID string) (worker.Checkpoint, error) {
	var found []worker.Checkpoint
	for _, c := range list {
		if strings.EqualFold(c.ID, nameOrID) {
			return c, nil
		}
		if c.Name == nameOrID {
			found = append(found, c)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return worker.Checkpoint{}, errors.New("the checkpoint was not found")
	}
	return worker.Checkpoint{}, fmt.Errorf("%d checkpoints have this name; use the ID from vm_checkpoint_list", len(found))
}

// Resolve returns the allowed VM that nameOrID names. VM names are not unique in Hyper-V, so a name
// that several allowed VMs share is an error.
func (p Policy) Resolve(vms []worker.VM, nameOrID string) (worker.VM, error) {
	var found []worker.VM
	for _, vm := range vms {
		if p.Allowed(vm) && Means(nameOrID, vm) {
			found = append(found, vm)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		// Does not tell a VM that is not allowed from one that does not exist.
		return worker.VM{}, fmt.Errorf("VM %q does not exist or is not allowed; the user can allow it with --allow-vm", nameOrID)
	}
	return worker.VM{}, fmt.Errorf("%d VMs are named %q; use the ID from vm_list", len(found), nameOrID)
}
