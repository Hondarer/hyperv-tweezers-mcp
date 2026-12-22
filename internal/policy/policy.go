// Package policy decides which VMs the agent may use and what it may do with them.
package policy

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

// Policy is fixed when the server starts. The zero value allows nothing.
type Policy struct {
	// AllowVMs holds VM names and IDs, compared without case.
	AllowVMs []string
	// AllowInput permits keyboard and mouse input.
	AllowInput bool
	// AllowPower permits starting and stopping VMs.
	AllowPower bool
	// AllowCheckpoint permits listing, creating, applying and deleting checkpoints.
	AllowCheckpoint bool
	// AllowExec permits running PowerShell in the guest.
	AllowExec bool
}

// Allowed reports whether vm is on the allowlist.
func (p Policy) Allowed(vm worker.VM) bool {
	for _, a := range p.AllowVMs {
		if strings.EqualFold(a, vm.ID) || strings.EqualFold(a, vm.Name) {
			return true
		}
	}
	return false
}

// Permission is something that the user permits for all allowed VMs with an option of the same name.
type Permission string

const (
	Input      Permission = "input"
	Power      Permission = "power"
	Checkpoint Permission = "checkpoint"
	Exec       Permission = "exec"
)

// Permissions lists every permission in display order.
var Permissions = []Permission{Input, Power, Checkpoint, Exec}

// Check returns an error when need is not permitted.
func (p Policy) Check(need Permission) error {
	if map[Permission]bool{Input: p.AllowInput, Power: p.AllowPower, Checkpoint: p.AllowCheckpoint, Exec: p.AllowExec}[need] {
		return nil
	}
	return fmt.Errorf("this is disabled; the user can enable it by starting tweezers with --allow-%s", need)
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
		if !p.Allowed(vm) {
			continue
		}
		if strings.EqualFold(vm.ID, nameOrID) {
			return vm, nil
		}
		if strings.EqualFold(vm.Name, nameOrID) {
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
