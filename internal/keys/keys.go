// Package keys turns key names into Windows virtual-key codes.
package keys

import (
	"errors"
	"fmt"
	"strings"
)

// Combo is a key with the modifiers held while it is pressed.
type Combo struct {
	Modifiers []uint32
	Key       uint32
	// CtrlAltDel is set for ctrl+alt+delete, which Hyper-V sends with its own method.
	CtrlAltDel bool
}

var modifiers = map[string]uint32{
	"shift": 0x10, "ctrl": 0x11, "alt": 0x12, "win": 0x5B,
}

var named = map[string]uint32{
	"backspace": 0x08, "tab": 0x09, "enter": 0x0D, "escape": 0x1B, "esc": 0x1B, "space": 0x20,
	"pageup": 0x21, "pagedown": 0x22, "end": 0x23, "home": 0x24,
	"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28,
	"insert": 0x2D, "delete": 0x2E, "del": 0x2E, "win": 0x5B, "menu": 0x5D,
}

// Parse reads a combination such as "enter", "win+r" or "ctrl+alt+delete". Its errors do not quote s, which
// may be text sent to the wrong tool and would end up in the audit log.
func Parse(s string) (Combo, error) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "+")
	var c Combo
	held := map[uint32]bool{}
	for _, name := range parts[:len(parts)-1] {
		code, ok := modifiers[strings.TrimSpace(name)]
		if !ok {
			return Combo{}, errors.New("unknown modifier; use ctrl, alt, shift or win")
		}
		if held[code] {
			return Combo{}, errors.New("a modifier is repeated")
		}
		held[code] = true
		c.Modifiers = append(c.Modifiers, code)
	}
	name := strings.TrimSpace(parts[len(parts)-1])
	code, ok := lookup(name)
	if !ok {
		return Combo{}, errors.New("unknown key; use a letter, a digit, f1-f12, or a name such as enter, tab, escape or left; send symbols with vm_type")
	}
	c.Key = code
	c.CtrlAltDel = code == named["delete"] && len(held) == 2 && held[modifiers["ctrl"]] && held[modifiers["alt"]]
	return c, nil
}

func lookup(name string) (uint32, bool) {
	if len(name) == 1 {
		switch ch := name[0]; {
		case ch >= 'a' && ch <= 'z':
			return uint32(ch - 'a' + 'A'), true
		case ch >= '0' && ch <= '9':
			return uint32(ch), true
		}
		return 0, false
	}
	for i := uint32(1); i <= 12; i++ {
		if name == fmt.Sprintf("f%d", i) {
			return 0x70 + i - 1, true
		}
	}
	code, ok := named[name]
	return code, ok
}
