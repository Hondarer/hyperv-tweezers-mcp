package tools

import (
	"context"
	"errors"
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

// manager stands in for the worker that runs power and checkpoint operations.
type manager struct{ calls []worker.Request }

func (m *manager) Call(_ context.Context, req worker.Request) (*worker.Response, error) {
	m.calls = append(m.calls, req)
	switch req.Op {
	case "checkpoint_create":
		return &worker.Response{Checkpoints: []worker.Checkpoint{{ID: "c-5", Name: req.Text, Own: true}}}, nil
	}
	return &worker.Response{}, nil
}

func manageDeps(m *manager, p policy.Policy) Deps {
	p.AllowVMs = []string{"lab"}
	return Deps{Worker: &fake{}, Manage: m, Policy: p, Exec: func(context.Context, worker.VM, guest.Script, func()) (*guest.Result, error) {
		return nil, errors.New("exec was called")
	}}
}

func TestManage(t *testing.T) {
	all := policy.Policy{AllowPower: policy.Actions{All: true}, AllowCheckpoint: policy.Actions{All: true}}
	for name, c := range map[string]struct {
		p    policy.Policy
		tool string
		args map[string]any
		want string // operation and checkpoint sent, or "" when the call must be refused
	}{
		"start":                     {all, "vm_power", map[string]any{"vm": "lab", "action": "start"}, "power "},
		"unknown power action":      {all, "vm_power", map[string]any{"vm": "lab", "action": "explode"}, ""},
		"power not permitted":       {policy.Policy{AllowCheckpoint: policy.Actions{All: true}, AllowInput: true, AllowExec: true}, "vm_power", map[string]any{"vm": "lab", "action": "start"}, ""},
		"power of another VM":       {all, "vm_power", map[string]any{"vm": "prod", "action": "start"}, ""},
		"create":                    {all, "vm_checkpoint_create", map[string]any{"vm": "lab", "name": "x"}, "checkpoint_create "},
		"create without a name":     {all, "vm_checkpoint_create", map[string]any{"vm": "lab", "name": ""}, ""},
		"create with a long name":   {all, "vm_checkpoint_create", map[string]any{"vm": "lab", "name": strings.Repeat("x", 101)}, ""},
		"checkpoints not permitted": {policy.Policy{AllowPower: policy.Actions{All: true}, AllowInput: true, AllowExec: true}, "vm_checkpoint_create", map[string]any{"vm": "lab", "name": "x"}, ""},
		"apply by name":             {all, "vm_checkpoint_apply", map[string]any{"vm": "lab", "checkpoint": "user's"}, "checkpoint_apply c-1"},
		"apply by ID":               {all, "vm_checkpoint_apply", map[string]any{"vm": "lab", "checkpoint": "C-3"}, "checkpoint_apply c-3"},
		"apply a shared name":       {all, "vm_checkpoint_apply", map[string]any{"vm": "lab", "checkpoint": "twin"}, ""},
		"apply on another VM":       {all, "vm_checkpoint_apply", map[string]any{"vm": "prod", "checkpoint": "c-1"}, ""},
		"delete own":                {all, "vm_checkpoint_delete", map[string]any{"vm": "lab", "checkpoint": "mine"}, "checkpoint_delete c-2"},
		"delete the user's":         {all, "vm_checkpoint_delete", map[string]any{"vm": "lab", "checkpoint": "user's"}, ""},
		"delete the user's by ID":   {all, "vm_checkpoint_delete", map[string]any{"vm": "lab", "checkpoint": "c-1"}, ""},
		"delete a missing one":      {all, "vm_checkpoint_delete", map[string]any{"vm": "lab", "checkpoint": "none"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			m := &manager{}
			res, text := call(t, connect(t, manageDeps(m, c.p)), c.tool, c.args)
			got := m.calls
			if c.want == "" {
				if !res.IsError || len(got) != 0 {
					t.Errorf("not refused: %s; sent %+v", text, got)
				}
				return
			}
			if res.IsError || len(got) != 1 || got[0].Op+" "+got[0].Checkpoint != c.want || got[0].VM != labID || got[0].TimeoutMs == 0 {
				t.Errorf("%s; sent %+v, want %s", text, got, c.want)
			}
		})
	}
}

func TestExec(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	l, err := audit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	d := manageDeps(&manager{}, policy.Policy{AllowExec: true})
	d.Audit = l
	d.Exec = func(ctx context.Context, vm worker.VM, s guest.Script, _ func()) (*guest.Result, error) {
		if vm.ID != labID {
			t.Errorf("VM = %+v", vm)
		}
		if strings.HasPrefix(s.Text, "slow") {
			ctx, cancel := context.WithTimeout(ctx, s.Timeout)
			defer cancel()
			<-ctx.Done()
			if s.Text == "slow and stuck" {
				return nil, errors.Join(ctx.Err(), guest.ErrStillRunning)
			}
			return nil, ctx.Err()
		}
		return &guest.Result{Stdout: "got " + s.Text, Shell: map[bool]string{true: "bash", false: "powershell"}[s.Sudo]}, nil
	}
	cs := connect(t, d)
	if res, text := call(t, cs, "vm_exec", map[string]any{"vm": "lab", "script": "s3cret"}); res.IsError || !strings.Contains(text, "got s3cret") {
		t.Errorf("exec: %s", text)
	}
	if res, text := call(t, cs, "vm_exec", map[string]any{"vm": "lab", "script": "12", "sudo": true}); res.IsError || !strings.Contains(text, `"shell":"bash"`) {
		t.Errorf("sudo: %s", text)
	}
	if res, text := call(t, cs, "vm_exec", map[string]any{"vm": "lab", "script": "slow and stuck", "timeout_seconds": 1}); !res.IsError || !strings.Contains(text, "1 seconds; the script could not be stopped") {
		t.Errorf("stuck: %s", text)
	}
	start := time.Now()
	if res, text := call(t, cs, "vm_exec", map[string]any{"vm": "lab", "script": "slow", "timeout_seconds": 1}); !res.IsError || !strings.Contains(text, "1 seconds") || time.Since(start) > 10*time.Second {
		t.Errorf("slow: %s", text)
	}
	for _, args := range []map[string]any{
		{"vm": "lab", "script": ""}, {"vm": "prod", "script": "x"},
		{"vm": "lab", "script": "x", "timeout_seconds": -1}, {"vm": "lab", "script": "x", "timeout_seconds": 601},
	} {
		if res, text := call(t, cs, "vm_exec", args); !res.IsError {
			t.Errorf("%v was accepted: %s", args, text)
		}
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "s3cret") || !strings.Contains(string(data), "6 bytes") || !strings.Contains(string(data), "2 bytes, sudo") {
		t.Errorf("audit log: %s", data)
	}

	d.Policy.AllowExec = false
	if res, text := call(t, connect(t, d), "vm_exec", map[string]any{"vm": "lab", "script": "x"}); !res.IsError || !strings.Contains(text, "--allow-exec") {
		t.Errorf("not permitted: %s", text)
	}
}
