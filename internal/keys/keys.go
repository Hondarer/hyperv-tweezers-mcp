// Package keys turns key names into Windows virtual-key codes, and symbols into scan codes.
package keys

import (
	"errors"
	"fmt"
	"strings"
)

// Combo is a key with the modifiers held while it is pressed. Either Key or Scancode is set.
type Combo struct {
	Modifiers []uint32
	Key       uint32
	// Scancode is set for symbols. Hyper-V maps virtual-key codes to the places of the US layout and refuses
	// the codes of the keys that only the Japanese layout has.
	Scancode uint32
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

// symbols holds the scan codes (set 1) of the keys that give a symbol without shift, by layout.
// worker/Typing.cs has the same places in its tables for typing text.
var symbols = map[string]map[string]uint32{
	"us": {
		"-": 0x0C, "=": 0x0D, "[": 0x1A, "]": 0x1B, ";": 0x27, "'": 0x28, "`": 0x29, "\\": 0x2B,
		",": 0x33, ".": 0x34, "/": 0x35,
	},
	"jp": {
		"-": 0x0C, "^": 0x0D, "@": 0x1A, "[": 0x1B, ";": 0x27, ":": 0x28, "]": 0x2B,
		",": 0x33, ".": 0x34, "/": 0x35, "\\": 0x73, yen: 0x7D,
	},
}

// yen names the key next to backspace, which only the Japanese layout has.
const yen = "yen"

var errShift = errors.New("this symbol needs shift; write shift and the symbol that the key gives without it, such as ctrl+shift+/")

// Parse reads a combination such as "enter", "win+r" or "ctrl+alt+delete". layout is "us", "jp" or empty, and
// matters for symbols only. The errors do not quote s, which may be text sent to the wrong tool and would end
// up in the audit log.
func Parse(s, layout string) (Combo, error) {
	if layout != "" && symbols[layout] == nil {
		return Combo{}, errors.New("unknown layout; use us or jp, or leave it out")
	}
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "+" || strings.HasSuffix(s, "++") {
		return Combo{}, errShift // + as the key, not as the separator
	}
	parts := strings.Split(s, "+")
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
	if name == yen || len(name) == 1 && name[0] > ' ' && name[0] <= '~' && !isAlphanumeric(name[0]) {
		code, err := symbol(name, layout)
		if err != nil {
			return Combo{}, err
		}
		c.Scancode = code
		return c, nil
	}
	code, ok := lookup(name)
	if !ok {
		return Combo{}, errors.New("unknown key; use a letter, a digit, a symbol, f1-f12, or a name such as enter, tab, escape or left")
	}
	c.Key = code
	c.CtrlAltDel = code == named["delete"] && len(held) == 2 && held[modifiers["ctrl"]] && held[modifiers["alt"]]
	return c, nil
}

// symbol returns the scan code of a symbol. The layout of a guest cannot be detected, and a wrong one presses
// another key without an error. So without a layout only the symbols are accepted that have the same place in both.
func symbol(name, layout string) (uint32, error) {
	us, inUS := symbols["us"][name]
	jp, inJP := symbols["jp"][name]
	switch {
	case layout == "us" && inUS, layout == "" && inUS && us == jp:
		return us, nil
	case layout == "jp" && inJP:
		return jp, nil
	case name == yen:
		return 0, errors.New("this key exists only in the jp layout; set layout to jp")
	case layout == "" && (inUS || inJP):
		return 0, errors.New("the place of this symbol depends on the keyboard layout; set layout to us or jp, whichever the guest uses")
	}
	return 0, errShift
}

func isAlphanumeric(ch byte) bool {
	return ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9'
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
