package keys

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	for _, c := range []struct {
		in   string
		mods []uint32
		key  uint32
		cad  bool
	}{
		{"enter", nil, 0x0D, false},
		{"A", nil, 0x41, false},
		{"7", nil, 0x37, false},
		{"f1", nil, 0x70, false},
		{"f12", nil, 0x7B, false},
		{"win", nil, 0x5B, false},
		{"Win + R", []uint32{0x5B}, 0x52, false},
		{"ctrl+shift+escape", []uint32{0x11, 0x10}, 0x1B, false},
		{"ctrl+alt+delete", []uint32{0x11, 0x12}, 0x2E, true},
		{"alt+ctrl+del", []uint32{0x12, 0x11}, 0x2E, true},
		{"ctrl+delete", []uint32{0x11}, 0x2E, false},
		{"ctrl+alt+shift+delete", []uint32{0x11, 0x12, 0x10}, 0x2E, false},
	} {
		got, err := Parse(c.in)
		if err != nil || !slices.Equal(got.Modifiers, c.mods) || got.Key != c.key || got.CtrlAltDel != c.cad {
			t.Errorf("Parse(%q) = %+v, %v", c.in, got, err)
		}
	}
	for _, in := range []string{"", "+", "ctrl+", "foo", "foo+a", "ctrl+ctrl+a", "f0", "f13", "@", "a+b"} {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %+v, want an error", in, got)
		}
	}
}
