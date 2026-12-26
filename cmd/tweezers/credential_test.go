package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

func TestServerKey(t *testing.T) {
	const print, other = "SHA256:right", "SHA256:other"
	down := errors.New("no answer")
	for _, tt := range []struct {
		name           string
		kernel         string
		o              setOptions
		certain, yes   bool
		down           error
		key, note, err string
		asked          bool // the user
	}{
		{name: "Windows", kernel: "windows"},
		{name: "Windows with a key", kernel: "windows", o: setOptions{key: "f"}, err: "only for Linux"},
		{name: "Windows with an address", kernel: "windows", o: setOptions{address: "a"}, err: "only for Linux"},
		{name: "another kernel", kernel: "other", err: "neither"},
		{name: "off", note: "repeat"},
		{name: "off with a key", o: setOptions{key: "f"}, err: "need a VM that runs"},
		{name: "off with a server key", o: setOptions{hostKey: print}, err: "need a VM that runs"},
		{name: "Hyper-V socket", kernel: "linux", certain: true, key: "key"},
		{name: "Hyper-V socket, given key", kernel: "linux", certain: true, o: setOptions{hostKey: other}, err: "another key"},
		{name: "network, yes", kernel: "linux", yes: true, key: "key", asked: true},
		{name: "network, no", kernel: "linux", err: print, asked: true},
		{name: "network, given key", kernel: "linux", o: setOptions{hostKey: print}, key: "key"},
		{name: "network, another key", kernel: "linux", o: setOptions{hostKey: other}, yes: true, err: "another key"},
		{name: "no answer", kernel: "linux", down: down, note: "without the key"},
		{name: "no answer, given key", kernel: "linux", o: setOptions{hostKey: print}, down: down, err: "no answer"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			asked := false
			key, note, err := serverKey(worker.Status{Kernel: tt.kernel}, &tt.o,
				func() (guest.HostKey, error) {
					return guest.HostKey{Key: "key", Fingerprint: print, Certain: tt.certain}, tt.down
				},
				func(fingerprint string) bool { asked = true; return tt.yes && fingerprint == print })
			if key != tt.key || (note != "") != (tt.note != "") || !strings.Contains(note, tt.note) || asked != tt.asked {
				t.Errorf("key %q, note %q, asked %t", key, note, asked)
			}
			if (err != nil) != (tt.err != "") || err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("err = %v", err)
			}
		})
	}
}
