// Package policy decides which VMs the agent may use and what it may do with them.
package policy

import (
	"errors"
	"fmt"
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
	// AllowExec permits running PowerShell in the guest.
	AllowExec bool
}

// Allowed reports whether vm is on the allowlist.
func (p Policy) Allowed(vm worker.VM) bool {
	for _, a := range p.AllowVMs {
		if Means(a, vm) {
			return true
		}
	}
	return false
}

var idForm = regexp.MustCompile(`^[0-9A-Fa-f]{8}(-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}$`)

// Means reports whether nameOrID means vm. A value that has the form of an ID is compared only with IDs: a VM can
// have the ID of another one as its name, and allowing that ID must not allow both.
func Means(nameOrID string, vm worker.VM) bool {
	if idForm.MatchString(nameOrID) {
		return strings.EqualFold(nameOrID, vm.ID)
	}
	return strings.EqualFold(nameOrID, vm.Name)
}

// The actions that the options --allow-power and --allow-checkpoint take, in display order.
var (
	PowerActions      = []string{"start", "shutdown", "restart", "turn_off"}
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
}

// Permitted returns what p permits.
func (p Policy) Permitted() Permitted {
	return Permitted{p.AllowInput, p.AllowExec, p.AllowPower.Of(PowerActions), p.AllowCheckpoint.Of(CheckpointActions)}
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
