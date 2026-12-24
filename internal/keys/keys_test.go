package keys

import (
	"slices"
	"strings"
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
		for _, layout := range []string{"", "us", "jp"} {
			got, err := Parse(c.in, layout)
			if err != nil || !slices.Equal(got.Modifiers, c.mods) || got.Key != c.key || got.Scancode != 0 || got.CtrlAltDel != c.cad {
				t.Errorf("Parse(%q, %q) = %+v, %v", c.in, layout, got, err)
			}
		}
	}
	for _, in := range []string{"", "ctrl+", "foo", "foo+a", "ctrl+ctrl+a", "f0", "f13", "a+b", "/+a", "¥", "あ", "\x7f"} {
		if got, err := Parse(in, ""); err == nil {
			t.Errorf("Parse(%q) = %+v, want an error", in, got)
		}
	}
}

func TestParseSymbols(t *testing.T) {
	const (
		place = "place of this symbol depends"
		shift = "needs shift"
		onlyJ = "only in the jp layout"
	)
	// Every symbol of ASCII, and yen: the scan code by layout, or the error.
	type result struct {
		code uint32
		err  string
	}
	ok := func(code uint32) result { return result{code: code} }
	fail := func(err string) result { return result{err: err} }
	want := map[string][3]result{ // no layout, us, jp
		"-":  {ok(0x0C), ok(0x0C), ok(0x0C)},
		";":  {ok(0x27), ok(0x27), ok(0x27)},
		",":  {ok(0x33), ok(0x33), ok(0x33)},
		".":  {ok(0x34), ok(0x34), ok(0x34)},
		"/":  {ok(0x35), ok(0x35), ok(0x35)},
		"[":  {fail(place), ok(0x1A), ok(0x1B)},
		"]":  {fail(place), ok(0x1B), ok(0x2B)},
		"\\": {fail(place), ok(0x2B), ok(0x73)},
		"=":  {fail(place), ok(0x0D), fail(shift)},
		"'":  {fail(place), ok(0x28), fail(shift)},
		"`":  {fail(place), ok(0x29), fail(shift)},
		"^":  {fail(place), fail(shift), ok(0x0D)},
		"@":  {fail(place), fail(shift), ok(0x1A)},
		":":  {fail(place), fail(shift), ok(0x28)},
		yen:  {fail(onlyJ), fail(onlyJ), ok(0x7D)},
	}
	for _, r := range "!\"#$%&()*+<>?_{|}~" {
		want[string(r)] = [3]result{fail(shift), fail(shift), fail(shift)}
	}
	if len(want) != 33 {
		t.Fatalf("%d symbols, want the 32 of ASCII and yen", len(want))
	}
	for name, results := range want {
		for i, layout := range []string{"", "us", "jp"} {
			got, err := Parse("ctrl+shift+"+name, layout)
			if w := results[i]; w.err != "" {
				if err == nil || !strings.Contains(err.Error(), w.err) {
					t.Errorf("%s in %q: %+v, %v, want an error with %q", name, layout, got, err, w.err)
				}
			} else if err != nil || got.Scancode != w.code || got.Key != 0 || !slices.Equal(got.Modifiers, []uint32{0x11, 0x10}) {
				t.Errorf("%s in %q: %+v, %v, want %#x", name, layout, got, err, w.code)
			}
			if _, alone := Parse(name, layout); (alone == nil) != (err == nil) {
				t.Errorf("%s in %q without modifiers: %v", name, layout, alone)
			}
		}
	}
	for _, in := range []string{"/", "a"} {
		if _, err := Parse(in, "de"); err == nil || !strings.Contains(err.Error(), "unknown layout") {
			t.Errorf("Parse(%q) with an unknown layout: %v", in, err)
		}
	}
}
