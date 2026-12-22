package policy

import (
	"testing"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

func TestResolve(t *testing.T) {
	vms := []worker.VM{{ID: "id-1", Name: "lab"}, {ID: "id-2", Name: "prod"}, {ID: "id-3", Name: "twin"}, {ID: "id-4", Name: "twin"}}
	p := Policy{AllowVMs: []string{"LAB", "twin"}}
	for name, want := range map[string]string{"lab": "id-1", "ID-1": "id-1", "id-3": "id-3", "prod": "", "id-2": "", "twin": "", "": "", "none": ""} {
		vm, err := p.Resolve(vms, name)
		if vm.ID != want || (err == nil) != (want != "") {
			t.Errorf("Resolve(%q) = %+v, %v; want %q", name, vm, err, want)
		}
	}
	// Allowing one of the VMs that share a name by ID makes the name unique.
	if vm, err := (Policy{AllowVMs: []string{"id-4"}}).Resolve(vms, "twin"); err != nil || vm.ID != "id-4" {
		t.Errorf("Resolve(twin) = %+v, %v", vm, err)
	}
	if _, err := (Policy{}).Resolve(vms, "lab"); err == nil {
		t.Error("the zero policy allowed a VM")
	}
}
