package tools

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

type waitIn struct {
	VM      string `json:"vm" jsonschema:"VM name or ID"`
	Until   string `json:"until" jsonschema:"running, off, heartbeat, restarted, screen (still for 0.6 seconds) or powershell"`
	Since   string `json:"since,omitempty" jsonschema:"started before the restart, only for restarted"`
	Timeout int    `json:"timeout_seconds,omitempty" jsonschema:"1 to 50, default 50"`
}

type waitOut struct {
	Reached   bool   `json:"reached"`
	State     string `json:"state"`
	Heartbeat string `json:"heartbeat,omitempty"`
	Started   string `json:"started,omitempty"`
}

func (d Deps) status(ctx context.Context, id string) (*worker.Status, error) {
	res, err := d.Worker.Call(ctx, worker.Request{Op: "status", VM: id})
	if err != nil {
		return nil, err
	}
	if res.Status == nil {
		return nil, errors.New("the worker returned no VM state")
	}
	return res.Status, nil
}

func (d Deps) waitVM(ctx context.Context, _ *mcp.CallToolRequest, in waitIn) (*mcp.CallToolResult, waitOut, error) {
	rec := audit.Record{Tool: "vm_wait", VM: in.VM, Detail: in.Until}
	var since time.Time
	var err error
	switch {
	case in.Until == "restarted":
		since, err = time.Parse(time.RFC3339, in.Since)
		if err != nil {
			err = errors.New("for restarted, give since as the started time before the restart")
		}
	case in.Since != "":
		err = errors.New("give since only for restarted")
	case in.Until == "powershell":
		if d.Policy.Check(policy.Exec) != nil && d.Policy.Check(policy.CopyTo) != nil && d.Policy.Check(policy.CopyFrom) != nil {
			err = errors.New("waiting for PowerShell requires --allow-exec, --allow-copy-to or --allow-copy-from")
		} else if d.Ready == nil {
			err = errors.New("the PowerShell sign-in check is unavailable")
		}
	}
	var vm worker.VM
	if err == nil {
		vm, err = d.resolve(ctx, in.VM)
	}
	rec.VMID = vm.ID
	if err := d.record(ctx, rec, err); err != nil {
		return nil, waitOut{}, err
	}
	out := waitOut{State: vm.State}
	out.Reached, err = poll(ctx, cmp.Or(in.Timeout, 50), cmp.Or(d.PollInterval, time.Second), func(ctx context.Context) (bool, error) {
		s, err := d.status(ctx, vm.ID)
		if err != nil {
			return false, err
		}
		out.State, out.Heartbeat, out.Started = s.State, s.Heartbeat, s.Started
		vm.State = s.State
		if in.Until == "off" || in.Until == "running" {
			return s.State == in.Until, nil
		}
		if s.State != "running" {
			return false, nil
		}
		switch in.Until {
		case "heartbeat":
			return s.Heartbeat == "ok", nil
		case "restarted":
			// Start times are estimated from uptime and can drift by a few seconds.
			started, err := time.Parse(time.RFC3339, s.Started)
			return err == nil && started.After(since.Add(3*time.Second)) && s.Heartbeat == "ok", nil
		case "screen":
			res, err := d.Worker.Call(ctx, worker.Request{Op: "screen", VM: vm.ID, SettleMs: settleMs, TimeoutMs: 1000})
			return err == nil && res.Screen != nil && res.Screen.Settled, nil
		case "powershell":
			retry, err := d.Ready(ctx, vm)
			// Repeating a refused sign-in could lock the account.
			if err != nil && retry {
				return false, nil
			}
			return err == nil, err
		}
		return false, errors.New("unknown wait condition")
	})
	if err != nil {
		return nil, waitOut{}, d.record(ctx, rec, err)
	}
	return nil, out, nil
}

// poll leaves the worker free between checks. Only our own timeout is a normal result.
func poll(parent context.Context, seconds int, interval time.Duration, check func(context.Context) (bool, error)) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	tick := time.NewTicker(interval)
	defer tick.Stop()
	deadline, _ := ctx.Deadline()
	for ctx.Err() == nil && time.Now().Before(deadline) {
		ok, err := check(ctx)
		if ctx.Err() != nil {
			break
		}
		if err != nil || ok {
			return ok, err
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	return false, parent.Err()
}
