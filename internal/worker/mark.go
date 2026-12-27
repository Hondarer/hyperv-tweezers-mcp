package worker

import "strings"

// These start the lines that the worker writes into the notes of a VM (see worker/Create.cs).
const (
	markCreated    = "Created by tweezers "
	markUnfinished = "Creating by tweezers "
	markFolder     = "Folder: "
	markTemplate   = "Template: "
)

// Created reports whether tweezers created the VM. The mark holds the ID of the VM, because a copy of a VM keeps the
// notes but gets another ID, and tweezers must not delete that one.
func (vm VM) Created() bool {
	id, ok := vm.marked(markCreated)
	return ok && vm.ID != "" && strings.EqualFold(id, vm.ID)
}

// Unfinished reports whether the VM is being created, or was left behind when tweezers ended meanwhile.
func (vm VM) Unfinished() bool {
	_, ok := vm.marked(markUnfinished)
	return ok
}

// Template returns the name of the template that a created VM comes from, or "".
func (vm VM) Template() string {
	if !vm.Created() {
		return ""
	}
	name, _ := vm.marked(markTemplate)
	return name
}

// OwnFolder returns the name that the folder of a created VM must have, or "".
func (vm VM) OwnFolder() string {
	if !vm.Created() {
		return ""
	}
	name, _ := vm.marked(markFolder)
	return name
}

func (vm VM) marked(start string) (string, bool) {
	for line := range strings.Lines(vm.Mark) {
		if rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), start); ok {
			return rest, true
		}
	}
	return "", false
}
