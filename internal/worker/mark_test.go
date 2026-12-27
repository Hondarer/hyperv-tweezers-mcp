package worker

import "testing"

func TestMarks(t *testing.T) {
	const id = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"
	for _, c := range []struct {
		name, id, mark      string
		created, unfinished bool
		template, folder    string
	}{
		{"none", id, "", false, false, "", ""},
		{"template", id, "Created by tweezers " + id + "\nFolder: f\nTemplate: win", true, false, "win", "f"},
		{"ISO, other line endings and case", "0F1E2D3C-4B5A-6978-8796-A5B4C3D2E1F0", "Created by tweezers " + id + "\r\nFolder: f\r\n", true, false, "", "f"},
		{"copy of the VM", "11111111-2222-3333-4444-555555555555", "Created by tweezers " + id + "\nFolder: f\nTemplate: win", false, false, "", ""},
		{"no ID", "", "Created by tweezers ", false, false, "", ""},
		{"unfinished", id, "Creating by tweezers f", false, true, "", ""},
		{"checkpoint", id, "Created by tweezers", false, false, "", ""},
	} {
		vm := VM{ID: c.id, Mark: c.mark}
		if vm.Created() != c.created || vm.Unfinished() != c.unfinished || vm.Template() != c.template || vm.OwnFolder() != c.folder {
			t.Errorf("%s: %t %t %q %q", c.name, vm.Created(), vm.Unfinished(), vm.Template(), vm.OwnFolder())
		}
	}
}
