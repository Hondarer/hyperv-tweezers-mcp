package policy

import (
	"slices"
	"strings"
	"testing"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

func TestResolve(t *testing.T) {
	id := func(n string) string { return strings.Repeat("0", 7) + n + "-aaaa-bbbb-cccc-0123456789ab" }
	vms := []worker.VM{{ID: id("1"), Name: "lab"}, {ID: id("2"), Name: "prod"}, {ID: id("3"), Name: "twin"}, {ID: id("4"), Name: "twin"}}
	p := Policy{AllowVMs: []string{"LAB", "twin"}}
	for name, want := range map[string]string{
		"lab": id("1"), strings.ToUpper(id("1")): id("1"), id("3"): id("3"), "prod": "", id("2"): "", "twin": "", "": "", "none": "",
	} {
		vm, err := p.Resolve(vms, name)
		if vm.ID != want || (err == nil) != (want != "") {
			t.Errorf("Resolve(%q) = %+v, %v; want %q", name, vm, err, want)
		}
	}
	// Allowing one of the VMs that share a name by ID makes the name unique.
	if vm, err := (Policy{AllowVMs: []string{id("4")}}).Resolve(vms, "twin"); err != nil || vm.ID != id("4") {
		t.Errorf("Resolve(twin) = %+v, %v", vm, err)
	}
	if _, err := (Policy{}).Resolve(vms, "lab"); err == nil {
		t.Error("the zero policy allowed a VM")
	}
}

// A VM that has the ID of another VM as its name is not that VM.
func TestNameThatIsAnID(t *testing.T) {
	const a, b = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0", "11111111-2222-3333-4444-555555555555"
	vms := []worker.VM{{ID: b, Name: strings.ToUpper(a)}, {ID: a, Name: "lab"}}
	for _, order := range []string{"b first", "a first"} {
		p := Policy{AllowVMs: []string{a}}
		if p.Allowed(worker.VM{ID: b, Name: a}) {
			t.Errorf("%s: the VM with the name is allowed", order)
		}
		for name, want := range map[string]string{a: a, "lab": a, b: ""} {
			if vm, err := p.Resolve(vms, name); vm.ID != want || (err == nil) != (want != "") {
				t.Errorf("%s: Resolve(%q) = %+v, %v; want %q", order, name, vm, err, want)
			}
		}
		// Its own ID is the way to use it.
		if vm, err := (Policy{AllowVMs: []string{b}}).Resolve(vms, b); err != nil || vm.ID != b {
			t.Errorf("%s: Resolve(%q) = %+v, %v", order, b, vm, err)
		}
		slices.Reverse(vms)
	}
	// What only resembles an ID is a name.
	for _, name := range []string{"{" + a + "}", a + "0", strings.ReplaceAll(a, "-", "")} {
		if vm, err := (Policy{AllowVMs: []string{name}}).Resolve([]worker.VM{{ID: a, Name: name}}, name); err != nil || vm.ID != a {
			t.Errorf("Resolve(%q) = %+v, %v", name, vm, err)
		}
	}
}

func TestActions(t *testing.T) {
	var power Actions
	for _, value := range []string{"turn_off", "start,turn_off"} {
		if err := power.Add(value, PowerActions); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []string{"", "start,", "start, shutdown", "list", "START", "false"} {
		if err := power.Add(value, PowerActions); err == nil {
			t.Errorf("%q was accepted", value)
		}
	}
	if got := power.Of(PowerActions); !slices.Equal(got, []string{"start", "turn_off"}) {
		t.Errorf("permitted: %q", got)
	}
	p := Policy{AllowPower: power, AllowCheckpoint: Actions{All: true}, AllowInput: true}
	for need, want := range map[Permission]string{
		Power("start"): "", Power("turn_off"): "", Power("shutdown"): "--allow-power=shutdown", Power("bogus"): "--allow-power=bogus",
		Checkpoint("list"): "", Checkpoint("delete"): "", Checkpoint("start"): "--allow-checkpoint=start",
		Input: "", Exec: "by adding --allow-exec to", {}: "is not permitted",
	} {
		if err := p.Check(need); (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("Check(%+v) = %v, want %q", need, err, want)
		}
	}
	for _, need := range []Permission{Input, Exec, Power("start"), Checkpoint("list")} {
		if (Policy{}).Check(need) == nil {
			t.Errorf("the zero policy permits %+v", need)
		}
	}
}
