package tools

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const (
	manageTimeoutMs    = 300000 // for power and checkpoint operations
	defaultExecSeconds = 60
	maxExecSeconds     = 600
	maxScript          = 100000 // bytes
	maxName            = 100    // characters of a checkpoint name
)

var powerActions = []string{"start", "shutdown", "restart", "turn_off"}

// ExecFunc runs a script in the guest with the stored credential of the VM.
type ExecFunc func(ctx context.Context, vm worker.VM, script string, timeout time.Duration) (*guest.Result, error)

func (d Deps) addManage(s *server) {
	destructive := &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)}
	addTool(s, &mcp.Tool{
		Name: "vm_power",
		Description: "Start or stop a VM and wait for it. shutdown and restart ask the guest, which may refuse; " +
			"turn_off cuts the power and loses unsaved data. After start, use vm_screenshot to see when the guest is ready.",
		Annotations: destructive,
	}, d.power, oneOf("action", powerActions))
	addTool(s, &mcp.Tool{
		Name:        "vm_checkpoint_list",
		Description: "List the checkpoints of a VM, oldest first.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)},
	}, d.checkpointList)
	addTool(s, &mcp.Tool{
		Name:        "vm_checkpoint_create",
		Description: "Create a checkpoint of a VM, to return to later.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)},
	}, d.checkpointCreate, length("name", 1, maxName))
	addTool(s, &mcp.Tool{
		Name: "vm_checkpoint_apply",
		Description: "Return a VM to a checkpoint. Everything since then is lost unless another checkpoint holds it. " +
			"The VM must be off or saved, and is so afterwards, so start it with vm_power.",
		Annotations: destructive,
	}, d.checkpointApply)
	addTool(s, &mcp.Tool{
		Name:        "vm_checkpoint_delete",
		Description: "Delete a checkpoint that tweezers created. The current state of the VM is kept.",
		Annotations: destructive,
	}, d.checkpointDelete)
	addTool(s, &mcp.Tool{
		Name: "vm_exec",
		Description: "Run a PowerShell script in a running Windows VM and return its output. It needs no network and shows nothing on the screen. " +
			"It runs with the account that the user stored, elevated if that is an administrator, in a new session per call.",
		Annotations: destructive,
	}, d.exec, between("timeout_seconds", 1, maxExecSeconds))
}

type powerIn struct {
	VM     string `json:"vm" jsonschema:"VM name or ID"`
	Action string `json:"action" jsonschema:"start, shutdown, restart or turn_off"`
}

func (d Deps) power(ctx context.Context, _ *mcp.CallToolRequest, in powerIn) (*mcp.CallToolResult, any, error) {
	done, ok := map[string]string{
		"start": "The VM is running; the guest may still be starting.", "shutdown": "The VM is off.",
		"restart": "The guest accepted the restart.", "turn_off": "The VM is off.",
	}[in.Action]
	var invalid error
	if !ok {
		in.Action = "invalid action"
		invalid = errors.New("unknown action; use start, shutdown, restart or turn_off")
	}
	rec := audit.Record{Tool: "vm_power", VM: in.VM, Detail: in.Action}
	if _, err := d.manage(ctx, policy.Power, &rec, invalid, worker.Request{Op: "power", Action: in.Action}); err != nil {
		return nil, nil, err
	}
	return text(done), nil, nil
}

type checkpointsOut struct {
	Checkpoints []worker.Checkpoint `json:"checkpoints"`
}

type checkpointListIn struct {
	VM string `json:"vm" jsonschema:"VM name or ID"`
}

func (d Deps) checkpointList(ctx context.Context, _ *mcp.CallToolRequest, in checkpointListIn) (*mcp.CallToolResult, checkpointsOut, error) {
	rec := audit.Record{Tool: "vm_checkpoint_list", VM: in.VM}
	res, err := d.manage(ctx, policy.Checkpoint, &rec, nil, worker.Request{Op: "checkpoints"})
	if err != nil {
		return nil, checkpointsOut{}, err
	}
	return nil, checkpointsOut{append([]worker.Checkpoint{}, res.Checkpoints...)}, nil
}

type checkpointCreateIn struct {
	VM   string `json:"vm" jsonschema:"VM name or ID"`
	Name string `json:"name" jsonschema:"name of the new checkpoint, up to 100 characters"`
}

func (d Deps) checkpointCreate(ctx context.Context, _ *mcp.CallToolRequest, in checkpointCreateIn) (*mcp.CallToolResult, checkpointsOut, error) {
	var invalid error
	if n := utf8.RuneCountInString(in.Name); n == 0 || n > maxName {
		invalid = fmt.Errorf("the name must have 1 to %d characters", maxName)
	}
	rec := audit.Record{Tool: "vm_checkpoint_create", VM: in.VM}
	res, err := d.manage(ctx, policy.Checkpoint, &rec, invalid, worker.Request{Op: "checkpoint_create", Text: in.Name})
	if err != nil {
		return nil, checkpointsOut{}, err
	}
	return nil, checkpointsOut{res.Checkpoints}, nil
}

type checkpointIn struct {
	VM         string `json:"vm" jsonschema:"VM name or ID"`
	Checkpoint string `json:"checkpoint" jsonschema:"checkpoint name or ID"`
}

func (d Deps) checkpointApply(ctx context.Context, _ *mcp.CallToolRequest, in checkpointIn) (*mcp.CallToolResult, any, error) {
	if err := d.checkpoint(ctx, "vm_checkpoint_apply", "checkpoint_apply", in, false); err != nil {
		return nil, nil, err
	}
	return text("The VM is back at the checkpoint. Start it with vm_power."), nil, nil
}

func (d Deps) checkpointDelete(ctx context.Context, _ *mcp.CallToolRequest, in checkpointIn) (*mcp.CallToolResult, any, error) {
	if err := d.checkpoint(ctx, "vm_checkpoint_delete", "checkpoint_delete", in, true); err != nil {
		return nil, nil, err
	}
	return text("The checkpoint was deleted. Hyper-V may still merge its disks in the background."), nil, nil
}

// checkpoint finds the checkpoint of in and runs op on it.
func (d Deps) checkpoint(ctx context.Context, tool, op string, in checkpointIn, ownOnly bool) error {
	rec := audit.Record{Tool: tool, VM: in.VM}
	vm, err := d.admit(ctx, policy.Checkpoint, &rec, nil)
	if err != nil {
		return err
	}
	res, err := d.Manage.Call(ctx, worker.Request{Op: "checkpoints", VM: vm.ID})
	if err != nil {
		return d.record(ctx, rec, err)
	}
	c, err := policy.ResolveCheckpoint(res.Checkpoints, in.Checkpoint)
	if err == nil && ownOnly && !c.Own {
		err = errors.New("this checkpoint does not have the mark of tweezers with its own ID, so tweezers does not delete it; the user can delete it in Hyper-V Manager, also one that an older version of tweezers created")
	}
	rec.Detail = c.ID
	if err := d.record(ctx, rec, err); err != nil {
		return err
	}
	if _, err := d.Manage.Call(ctx, worker.Request{Op: op, VM: vm.ID, Checkpoint: c.ID, TimeoutMs: manageTimeoutMs}); err != nil {
		return d.record(ctx, rec, err)
	}
	return nil
}

func (d Deps) manage(ctx context.Context, need policy.Permission, rec *audit.Record, invalid error, req worker.Request) (*worker.Response, error) {
	vm, err := d.admit(ctx, need, rec, invalid)
	if err != nil {
		return nil, err
	}
	req.VM, req.TimeoutMs = vm.ID, manageTimeoutMs
	res, err := d.Manage.Call(ctx, req)
	if err != nil {
		return nil, d.record(ctx, *rec, err)
	}
	return res, nil
}

type execIn struct {
	VM      string `json:"vm" jsonschema:"VM name or ID"`
	Script  string `json:"script" jsonschema:"Windows PowerShell script"`
	Timeout int    `json:"timeout_seconds,omitempty" jsonschema:"1 to 600, default 60; the output is lost when it is reached"`
}

func (d Deps) exec(ctx context.Context, _ *mcp.CallToolRequest, in execIn) (*mcp.CallToolResult, *guest.Result, error) {
	if in.Timeout == 0 {
		in.Timeout = defaultExecSeconds
	}
	var invalid error
	switch {
	case in.Script == "" || len(in.Script) > maxScript:
		invalid = fmt.Errorf("the script must have 1 to %d bytes", maxScript)
	case in.Timeout < 1 || in.Timeout > maxExecSeconds:
		invalid = fmt.Errorf("timeout_seconds must be between 1 and %d", maxExecSeconds)
	}
	// Like typed text, a script may hold a password.
	rec := audit.Record{Tool: "vm_exec", VM: in.VM, Detail: fmt.Sprintf("%d bytes", len(in.Script))}
	vm, err := d.admit(ctx, policy.Exec, &rec, invalid)
	if err != nil {
		return nil, nil, err
	}
	if vm.State != "running" {
		return nil, nil, d.record(ctx, rec, fmt.Errorf("the VM is not running (state: %s)", vm.State))
	}
	res, err := d.Exec(ctx, vm, in.Script, time.Duration(in.Timeout)*time.Second)
	if err != nil {
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			err = fmt.Errorf("the script did not end in %d seconds; the session was closed, but programs it started may still run", in.Timeout)
		}
		return nil, nil, d.record(ctx, rec, err)
	}
	return nil, res, nil
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}
