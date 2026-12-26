package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

func TestCopyRefused(t *testing.T) {
	for _, tool := range []string{"vm_copy_to", "vm_copy_from"} {
		d := Deps{Policy: policy.Policy{AllowExec: true}}
		res, msg := call(t, connect(t, d), tool, copyIn{VM: "lab", HostPath: "C:/allowed/x", GuestPath: "D:/x"})
		if !res.IsError || !strings.Contains(msg, "--allow-copy-") {
			t.Errorf("%s without permission: %s", tool, msg)
		}
		for _, tt := range []struct {
			host, path string
			elevated   bool
			want       string
		}{
			{"bad", "bad", true, "Hyper-V Administrators"},
			{"C:/outside/x", "D:/x", false, "folder"},
			{"C:/allowed/x", "x", false, "guest_path"},
			{"C:/allowed/x", "D:/x:stream", false, "guest_path"},
			{"C:/allowed/x", "//server/share/x", false, "guest_path"},
			{"C:/allowed/x", "D:/a*", false, "guest_path"},
			{"C:/allowed/x", "D:/", false, "guest_path"},
			{"C:/allowed/x", "/srv/", false, "guest_path"},
			{"C:/allowed/x", "/srv/..", false, "guest_path"},
			{"C:/allowed/x", "/srv/a\nb", false, "guest_path"},
			{"C:/allowed/x", "~/x", false, "guest_path"},
		} {
			folders := []string{"C:/allowed"}
			d := Deps{Policy: policy.Policy{CopyTo: folders, CopyFrom: folders}, Elevated: tt.elevated}
			res, msg := call(t, connect(t, d), tool, copyIn{VM: "lab", HostPath: tt.host, GuestPath: tt.path})
			if !res.IsError || !strings.Contains(msg, tt.want) {
				t.Errorf("%s %+v: %s", tool, tt, msg)
			}
		}
	}
}

func TestCopyEmptyResult(t *testing.T) {
	d := manageDeps(nil, policy.Policy{CopyFrom: []string{"C:/allowed"}})
	d.Copy = func(_ context.Context, _ worker.VM, tr guest.Transfer, _ func(int)) (guest.Copied, error) {
		if tr.Overwrite || tr.Limit != 1<<30 {
			t.Errorf("defaults: %+v", tr)
		}
		return guest.Copied{SHA256: "digest"}, nil
	}
	args := map[string]any{"vm": "lab", "host_path": "C:/allowed/file", "guest_path": "/srv/a: b*?"}
	out, res, msg := callJSON(t, connect(t, d), "vm_copy_from", args)
	if res.IsError || out.State != "done" || out.Bytes == nil || *out.Bytes != 0 || out.SHA256 != "digest" {
		t.Errorf("result: %s", msg)
	}
}

func TestCopyTools(t *testing.T) {
	for _, tool := range []string{"vm_copy_to", "vm_copy_from"} {
		t.Run(tool, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "audit.jsonl")
			log, err := audit.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			p := policy.Policy{CopyLimitMB: 3}
			if tool == "vm_copy_to" {
				p.CopyTo = []string{dir}
			} else {
				p.CopyFrom = []string{dir}
			}
			d := manageDeps(nil, p)
			d.HideDisabled, d.Audit, d.AnswerWithin = true, log, 50*time.Millisecond
			args := map[string]any{"vm": "lab", "host_path": filepath.Join(dir, "file"), "guest_path": "D:/[file]", "overwrite": true}
			end := make(chan struct{})
			started := make(chan struct{}, 1)
			d.Copy = func(ctx context.Context, vm worker.VM, tr guest.Transfer, watch func(int)) (guest.Copied, error) {
				if vm.ID != labID || tr.Folder != dir || tr.Relative != "file" || tr.GuestPath != args["guest_path"] || !tr.Overwrite || tr.To != (tool == "vm_copy_to") || tr.Limit != 3<<20 {
					t.Errorf("unexpected transfer %+v, VM %v", tr, vm)
				}
				watch(63)
				started <- struct{}{}
				select {
				case <-end:
					return guest.Copied{Bytes: 123, SHA256: "digest"}, nil
				case <-ctx.Done():
					return guest.Copied{}, ctx.Err()
				}
			}
			cs := connect(t, d)
			for _, stop := range []bool{true, false} {
				out, res, msg := callJSON(t, cs, tool, args)
				if res.IsError || out.Operation == "" {
					t.Fatalf("start: %s", msg)
				}
				<-started
				out, res, msg = status(t, cs, out.Operation, false)
				if res.IsError || out.Percent == nil || *out.Percent != 63 {
					t.Fatalf("progress: %s", msg)
				}
				if stop {
					res, msg := call(t, cs, "vm_operation_cancel", cancelIn{out.Operation})
					if res.IsError || !strings.Contains(msg, "copy") {
						t.Errorf("cancel: %s", msg)
					}
					_, res, msg = status(t, cs, out.Operation, true)
					if !res.IsError || !strings.Contains(msg, "copy was stopped") {
						t.Errorf("status: %s", msg)
					}
				} else {
					close(end)
					for range 10 {
						out, res, msg = status(t, cs, out.Operation, true)
						if res.IsError || out.State == "done" {
							break
						}
					}
					if res.IsError || out.State != "done" || out.Bytes == nil || *out.Bytes != 123 || out.SHA256 != "digest" {
						t.Errorf("result: %s", msg)
					}
				}
			}
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
				var r audit.Record
				if err := json.Unmarshal([]byte(line), &r); err != nil {
					t.Fatal(err)
				}
				if r.Tool == tool && strings.Contains(r.Detail, "123 bytes") && strings.Contains(r.Detail, args["host_path"].(string)) && strings.Contains(r.Detail, "D:/[file]") {
					found = true
				}
			}
			if !found || strings.Contains(string(b), "digest") {
				t.Errorf("audit: %s", b)
			}
		})
	}
}
