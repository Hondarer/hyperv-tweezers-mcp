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

func TestWithin(t *testing.T) {
	folders := []string{`C:\work\build`, `D:\`}
	for path, want := range map[string]string{
		`C:\work\build\a.txt`: `C:\work\build|a.txt`, `c:/WORK/build/sub/a.txt`: `C:\work\build|sub\a.txt`, `D:\a.txt`: `D:\|a.txt`,
		`C:\work\build\sub\..\a.txt`: `C:\work\build|a.txt`,
		`C:\work\build`:              "", `C:\work\build2\a.txt`: "", `C:\work\build\..\a.txt`: "", `a.txt`: "", `C:a.txt`: "", `\work\build\a.txt`: "",
		`\\server\share\a.txt`: "", `\\?\C:\work\build\a.txt`: "", `C:\work\build\a.txt:stream`: "", `C:\work\build\NUL`: "", "": "",
	} {
		folder, rel, err := Within(folders, path)
		if got := folder + "|" + rel; (err == nil) != (want != "") || err == nil && got != want {
			t.Errorf("Within(%q) = %s, %v; want %s", path, got, err, want)
		}
	}
	if _, _, err := Within(nil, `C:\a.txt`); err == nil {
		t.Error("a path was allowed without folders")
	}
}

func TestSwitches(t *testing.T) {
	const a, b, c = "11111111-0000-0000-0000-000000000000", "22222222-0000-0000-0000-000000000000", "33333333-0000-0000-0000-000000000000"
	switches := []worker.Switch{{ID: a, Name: "lan"}, {ID: b, Name: "lab"}, {ID: c, Name: "lab"}}
	for _, x := range []struct {
		allowed []string
		name    string
		want    string // ID, or part of the error
	}{
		{[]string{"LAN"}, "lan", a}, {[]string{a}, "lan", a}, {[]string{"lan"}, a, a}, {[]string{"lan"}, "lab", "not allowed"},
		{[]string{"lan"}, "none", "not allowed"}, {[]string{"lab"}, "lab", "2 allowed switches"}, {[]string{b}, "lab", b}, {[]string{"lab"}, c, c},
		{nil, "lan", "not allowed"},
	} {
		s, err := Policy{Switches: x.allowed}.ResolveSwitch(switches, x.name)
		if err == nil && s.ID != x.want || err != nil && !strings.Contains(err.Error(), x.want) {
			t.Errorf("%q, %q: %+v, %v", x.allowed, x.name, s, err)
		}
	}
}

func TestResourcePermissions(t *testing.T) {
	all := Policy{CopyTo: []string{`C:\`}, CopyFrom: []string{`C:\`}, ISO: []string{`C:\`}, MaxCPU: 1, MaxMemoryMB: 1, Switches: []string{"lan"}}
	for need, option := range map[Permission]string{CopyTo: "--allow-copy-to", CopyFrom: "--allow-copy-from", ISO: "--allow-iso", CPU: "--max-cpu", Memory: "--max-memory", Network: "--allow-switch"} {
		if err := all.Check(need); err != nil {
			t.Error(err)
		}
		if err := (Policy{AllowInput: true, AllowExec: true}).Check(need); err == nil || !strings.Contains(err.Error(), option) {
			t.Errorf("%+v: %v, want %s", need, err, option)
		}
	}
	if p := (Policy{}).Permitted(); p.CopyLimitMB != 1024 || p.CopyTo == nil || p.CopyFrom == nil || p.ISO == nil || p.Switches == nil {
		t.Errorf("zero policy: %+v", p)
	}
}

func TestCreatedVMs(t *testing.T) {
	const id, other = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0", "11111111-2222-3333-4444-555555555555"
	mark := "Created by tweezers " + id + "\nFolder: f"
	created, copied, half := worker.VM{ID: id, Name: "new", Mark: mark}, worker.VM{ID: other, Name: "copy", Mark: mark}, worker.VM{ID: other, Name: "half", Mark: "Creating by tweezers f"}
	on, off := Policy{AllowCreate: true, AllowVMs: []string{"half"}}, Policy{}
	if !on.Allowed(created) || on.Allowed(copied) || on.Allowed(half) || off.Allowed(created) {
		t.Error("the mark decides wrongly")
	}
	if off.Check(Create) == nil || on.Check(Create) != nil {
		t.Error("the permission to create")
	}
}

func TestCreateLimits(t *testing.T) {
	p := Policy{AllowCreate: true, Templates: []Template{{"Win", `C:\secret\win.vhdx`}}}
	out := p.Permitted()
	if !out.Create || !slices.Equal(out.Templates, []string{"Win"}) || out.MaxVMs != 4 || out.MaxDiskGB != 64 || out.CreateMaxCPU != 2 || out.CreateMaxMemoryMB != 4096 || out.MaxCPU != 0 || out.MaxMemoryMB != 0 {
		t.Errorf("defaults: %+v", out)
	}
	p.MaxVMs, p.MaxDiskMB, p.MaxCPU, p.MaxMemoryMB = 1, 10<<10, 1, 2048
	if out = p.Permitted(); out.MaxVMs != 1 || out.MaxDiskGB != 10 || out.CreateMaxCPU != 1 || out.CreateMaxMemoryMB != 2048 {
		t.Errorf("limits: %+v", out)
	}
	if out = (Policy{}).Permitted(); out.Create || out.Templates == nil || out.MaxVMs != 0 || out.CreateMaxCPU != 0 {
		t.Errorf("zero policy: %+v", out)
	}
	if v, err := p.Template("WIN"); err != nil || v.Name != "Win" {
		t.Errorf("template: %+v, %v", v, err)
	}
	if _, err := p.Template("none"); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("unknown template: %v", err)
	}
}
