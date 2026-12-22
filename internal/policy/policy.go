// Package policy decides which VMs the agent may use and whether it may send input.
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

// CheckInput returns an error when input is not permitted.
func (p Policy) CheckInput() error {
	if !p.AllowInput {
		return errors.New("input is disabled; the user can enable it by starting tweezers with --allow-input")
	}
	return nil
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
