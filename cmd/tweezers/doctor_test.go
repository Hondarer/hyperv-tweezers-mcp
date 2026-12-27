package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/version"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const doctorWorker = "TWEEZERS_TEST_DOCTOR_WORKER"

func runDoctorWorker(mode string) {
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var req worker.Request
		if in.Decode(&req) != nil {
			return
		}
		res := worker.Response{ID: req.ID}
		switch req.Op {
		case "hello":
			res.Hello = &worker.Hello{Protocol: worker.ProtocolVersion, Version: version.Version}
			if mode == "mixed" {
				res.Hello.Version = "v2"
			}
			if mode == "old" {
				res.Hello.Protocol--
			}
		case "list":
			res.VMs = []worker.VM{{ID: "one", Name: "private VM"}}
		default:
			res.Error = "unexpected request"
		}
		if out.Encode(res) != nil {
			return
		}
	}
}

func TestDoctorCommand(t *testing.T) {
	for _, tt := range []struct {
		args string
		code int
		want string
	}{
		{"help doctor", 0, "usage: tweezers doctor"},
		{"doctor help", 0, "usage: tweezers doctor"},
		{"doctor --help", 0, "-allow-copy-from"},
		{"doctor --allow-vm lab --help", 0, "-allow-switch"},
		{"doctor --max-cpu 0", 2, "invalid value"},
		{"doctor --allow-iso relative", 2, "invalid value"},
		{"doctor lab", 2, "unexpected argument"},
		{"doctor --mcp", 2, "flag provided but not defined"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(strings.Fields(tt.args), &stdout, &stderr)
		used, unused := &stdout, &stderr
		if tt.code != 0 {
			used, unused = unused, used
		}
		if code != tt.code || !strings.Contains(used.String(), tt.want) || unused.Len() != 0 {
			t.Errorf("%s: code %d, output %q, other %q", tt.args, code, used, unused)
		}
	}
}

func TestDoctorReport(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	log := filepath.Join(dir, "log")
	for _, tt := range []struct {
		mode, path string
		args       []string
		code       int
		want       []string
	}{
		{"current", os.Args[0], nil, 0, []string{"ok", "protocol 8", "warning", "folder exists"}},
		{"mixed", os.Args[0], nil, 0, []string{"warning worker: protocol 8", `version "v2" differs`, "same release", "connected"}},
		{"old", os.Args[0], []string{"--allow-switch", "lan"}, 1, []string{"error", "protocol mismatch", "same release", "skipped", "--allow-switch"}},
		{"current", os.Args[0], []string{"--allow-vm", "unknown"}, 1, []string{"error", "unknown", "not found"}},
		{"current", os.Args[0], []string{"--allow-iso", missing}, 1, []string{"error", "--allow-iso", "folder unavailable", "connected"}},
		{"current", missing, []string{"--allow-copy-to", dir, "--allow-copy-from", missing, "--allow-iso", log,
			"--copy-limit", "4GB", "--max-memory", "8GB", "--max-cpu", "2", "--hide-disabled-tools", "--allow-power", "--allow-exec"},
			1, []string{"error", "--allow-copy-to", "--allow-copy-from", "--allow-iso", "folder unavailable", "folder exists"}},
	} {
		t.Setenv(doctorWorker, tt.mode)
		var stdout, stderr bytes.Buffer
		code := run(append([]string{"doctor", "--worker", tt.path, "--audit-log", log}, tt.args...), &stdout, &stderr)
		if code != tt.code || stderr.Len() != 0 || strings.Contains(stdout.String(), "private VM") {
			t.Errorf("%s: code %d, output %q, stderr %q", tt.mode, code, &stdout, &stderr)
		}
		for _, want := range tt.want {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("missing %q in %s", want, &stdout)
			}
		}
		if _, err := os.Stat(log); !os.IsNotExist(err) {
			t.Fatalf("audit log: %v", err)
		}
	}
}
