package tools

import (
	"cmp"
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

// ExecFunc runs a script in the guest with the stored credential of the VM. It calls started when the script no longer
// waits for others.
type ExecFunc func(ctx context.Context, vm worker.VM, script guest.Script, started func()) (*guest.Result, error)

// goesOn ends the descriptions of the tools that use Deps.run.
const goesOn = " If it takes longer than 50 seconds, the result holds a number for vm_operation_status instead."

func (d Deps) addManage(s *server) {
	powerActions := policy.PowerActions
	if d.HideDisabled {
		powerActions = d.Policy.Permitted().Power
	}
	destructive := &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)}
	addTool(s, &mcp.Tool{
		Name: "vm_power",
		Description: "Start or stop a VM and wait for it. shutdown and restart ask the guest, which may refuse; " +
			"turn_off cuts the power and loses unsaved data. save keeps the memory on the host and stops the VM until start; pause stops it until resume. After start, use vm_wait to know when the guest is ready." + goesOn,
		Annotations: destructive,
	}, d.power, oneOf("action", powerActions))
	addTool(s, &mcp.Tool{
		Name:        "vm_checkpoint_list",
		Description: "List the checkpoints of a VM, oldest first.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)},
	}, d.checkpointList)
	addTool(s, &mcp.Tool{
		Name:        "vm_checkpoint_create",
		Description: "Create a checkpoint of a VM, to return to later." + goesOn,
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)},
	}, d.checkpointCreate, length("name", 1, maxName))
	addTool(s, &mcp.Tool{
		Name: "vm_checkpoint_apply",
		Description: "Return a VM to a checkpoint. Everything since then is lost unless another checkpoint holds it. " +
			"The VM must be off or saved, and is so afterwards, so start it with vm_power." + goesOn,
		Annotations: destructive,
	}, d.checkpointApply)
	addTool(s, &mcp.Tool{
		Name:        "vm_checkpoint_delete",
		Description: "Delete a checkpoint that tweezers created. The current state of the VM is kept." + goesOn,
		Annotations: destructive,
	}, d.checkpointDelete)
	addTool(s, &mcp.Tool{
		Name: "vm_exec",
		Description: "Run a script in a running VM and return its output: PowerShell in Windows, bash (or sh without bash) in Linux through SSH. Nothing shows on the screen. " +
			"It runs with the account that the user stored, in a new session per call: elevated in Windows if that is an administrator, and as root in Linux only with sudo." + goesOn,
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(true)},
	}, d.exec, between("timeout_seconds", 1, maxExecSeconds))
}

type powerIn struct {
	VM     string `json:"vm" jsonschema:"VM name or ID"`
	Action string `json:"action" jsonschema:"start, shutdown, restart, turn_off, save, pause or resume"`
}

type powerOut struct {
	operationOut
	Started string `json:"started,omitempty" jsonschema:"started before restart, for vm_wait"`
}

func (d Deps) power(ctx context.Context, req *mcp.CallToolRequest, in powerIn) (*mcp.CallToolResult, powerOut, error) {
	done, ok := map[string]string{
		"start": "The VM is running; the guest may still be starting.", "shutdown": "The VM is off.",
		"restart": "The guest accepted the restart.", "turn_off": "The VM is off.",
		"save": "The VM is saved; start continues it.", "pause": "The VM is paused; resume continues it.", "resume": "The VM is running.",
	}[in.Action]
	var invalid error
	if !ok {
		in.Action = "invalid action"
		invalid = errors.New("unknown action; use start, shutdown, restart, turn_off, save, pause or resume")
	}
	rec := audit.Record{Tool: "vm_power", VM: in.VM, Detail: in.Action}
	vm, err := d.admit(ctx, policy.Power(in.Action), &rec, cmp.Or(invalid, d.ops.room()))
	if err != nil {
		return nil, powerOut{}, err
	}
	switch in.Action {
	case "start", "shutdown", "restart":
		if vm.State == "paused" {
			err = errPaused
		}
	case "save":
		if vm.State != "running" && vm.State != "paused" {
			err = errors.New("save requires a running or paused VM")
		}
	case "pause":
		if vm.State != "running" {
			err = errors.New("pause requires a running VM")
		}
	case "resume":
		if vm.State != "paused" {
			err = errors.New("resume requires a paused VM")
		}
	}
	if err != nil {
		return nil, powerOut{}, d.record(ctx, rec, err)
	}
	out, err := d.manage(ctx, req, vm, rec, worker.Request{Op: "power", Action: in.Action}, done)
	return sentence(out), powerOut{out.operationOut, out.Started}, err
}

type checkpointsOut struct {
	Checkpoints []worker.Checkpoint `json:"checkpoints"`
}

type checkpointListIn struct {
	VM string `json:"vm" jsonschema:"VM name or ID"`
}

func (d Deps) checkpointList(ctx context.Context, _ *mcp.CallToolRequest, in checkpointListIn) (*mcp.CallToolResult, checkpointsOut, error) {
	rec := audit.Record{Tool: "vm_checkpoint_list", VM: in.VM}
	vm, err := d.admit(ctx, policy.Checkpoint("list"), &rec, nil)
	if err != nil {
		return nil, checkpointsOut{}, err
	}
	list, err := d.checkpoints(ctx, vm)
	if err != nil {
		return nil, checkpointsOut{}, d.record(ctx, rec, err)
	}
	return nil, checkpointsOut{list}, nil
}

// checkpoints asks Worker, although Manage makes the changes: that one may be busy for minutes.
func (d Deps) checkpoints(ctx context.Context, vm worker.VM) ([]worker.Checkpoint, error) {
	res, err := d.Worker.Call(ctx, worker.Request{Op: "checkpoints", VM: vm.ID})
	if err != nil {
		return nil, err
	}
	return append([]worker.Checkpoint{}, res.Checkpoints...), nil
}

type checkpointCreateIn struct {
	VM   string `json:"vm" jsonschema:"VM name or ID"`
	Name string `json:"name" jsonschema:"name of the new checkpoint, up to 100 characters"`
}

func (d Deps) checkpointCreate(ctx context.Context, req *mcp.CallToolRequest, in checkpointCreateIn) (*mcp.CallToolResult, checkpointOut, error) {
	var invalid error
	if n := utf8.RuneCountInString(in.Name); n == 0 || n > maxName {
		invalid = fmt.Errorf("the name must have 1 to %d characters", maxName)
	}
	rec := audit.Record{Tool: "vm_checkpoint_create", VM: in.VM}
	vm, err := d.admit(ctx, policy.Checkpoint("create"), &rec, cmp.Or(invalid, d.ops.room()))
	if err != nil {
		return nil, checkpointOut{}, err
	}
	out, err := d.manage(ctx, req, vm, rec, worker.Request{Op: "checkpoint_create", Text: in.Name}, "")
	return nil, checkpointOut{out.operationOut, out.Checkpoints}, err
}

type checkpointIn struct {
	VM         string `json:"vm" jsonschema:"VM name or ID"`
	Checkpoint string `json:"checkpoint" jsonschema:"checkpoint name or ID"`
}

func (d Deps) checkpointApply(ctx context.Context, req *mcp.CallToolRequest, in checkpointIn) (*mcp.CallToolResult, operationOut, error) {
	return d.checkpoint(ctx, req, "apply", in, "The VM is back at the checkpoint. Start it with vm_power.")
}

func (d Deps) checkpointDelete(ctx context.Context, req *mcp.CallToolRequest, in checkpointIn) (*mcp.CallToolResult, operationOut, error) {
	return d.checkpoint(ctx, req, "delete", in, "The checkpoint was deleted. Hyper-V may still merge its disks in the background.")
}

// checkpoint finds the checkpoint of in and applies or deletes it.
func (d Deps) checkpoint(ctx context.Context, req *mcp.CallToolRequest, action string, in checkpointIn, done string) (*mcp.CallToolResult, operationOut, error) {
	rec := audit.Record{Tool: "vm_checkpoint_" + action, VM: in.VM}
	vm, err := d.admit(ctx, policy.Checkpoint(action), &rec, d.ops.room())
	if err != nil {
		return nil, operationOut{}, err
	}
	list, err := d.checkpoints(ctx, vm)
	if err != nil {
		return nil, operationOut{}, d.record(ctx, rec, err)
	}
	c, err := policy.ResolveCheckpoint(list, in.Checkpoint)
	if err == nil && action == "delete" && !c.Own {
		err = errors.New("this checkpoint does not have the mark of tweezers with its own ID, so tweezers does not delete it; the user can delete it in Hyper-V Manager, also one that an older version of tweezers created")
	}
	rec.Detail = c.ID
	if err := d.record(ctx, rec, err); err != nil {
		return nil, operationOut{}, err
	}
	out, err := d.manage(ctx, req, vm, rec, worker.Request{Op: "checkpoint_" + action, Checkpoint: c.ID}, done)
	return sentence(out), out.operationOut, err
}

// manage runs a recorded operation. done is what to tell when it succeeded.
func (d Deps) manage(ctx context.Context, call *mcp.CallToolRequest, vm worker.VM, rec audit.Record, req worker.Request, done string) (operationResult, error) {
	req.VM, req.TimeoutMs = vm.ID, manageTimeoutMs
	return d.run(ctx, call, vm, rec, func(ctx context.Context, watch func(int)) (operationResult, error) {
		var started string
		if req.Op == "power" && req.Action == "restart" {
			s, err := d.status(ctx, vm.ID)
			if err != nil {
				return operationResult{}, err
			}
			if s.State == "paused" {
				return operationResult{}, errPaused
			}
			if s.State != "running" || s.Started == "" {
				return operationResult{}, errors.New("cannot read the start time; check that the VM is running with vm_info")
			}
			started = s.Started
		}
		req.Watch = watch
		res, err := d.Manage.Call(ctx, req)
		if err != nil {
			return operationResult{}, err
		}
		return operationResult{operationOut: operationOut{Message: done}, Started: started, Checkpoints: res.Checkpoints}, nil
	})
}

// sentence returns the message of a finished operation as text. The SDK writes the JSON there otherwise, which an
// agent that reads only the text needs for the number of the operation.
func sentence(out operationResult) *mcp.CallToolResult {
	if out.State != "done" {
		return nil
	}
	return text(out.Message)
}

type execIn struct {
	VM      string `json:"vm" jsonschema:"VM name or ID"`
	Script  string `json:"script" jsonschema:"Windows PowerShell script, or shell script for a Linux guest"`
	Sudo    bool   `json:"sudo,omitempty" jsonschema:"run as root with sudo, only for Linux guests"`
	Timeout int    `json:"timeout_seconds,omitempty" jsonschema:"1 to 600, default 60; the output is lost when it is reached"`
}

func (d Deps) exec(ctx context.Context, req *mcp.CallToolRequest, in execIn) (*mcp.CallToolResult, execOut, error) {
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
	if in.Sudo {
		rec.Detail += ", sudo"
	}
	vm, err := d.admit(ctx, policy.Exec, &rec, cmp.Or(invalid, d.ops.room()))
	if err != nil {
		return nil, execOut{}, err
	}
	if vm.State != "running" {
		return nil, execOut{}, d.record(ctx, rec, fmt.Errorf("the VM is not running (state: %s)", vm.State))
	}
	out, err := d.run(ctx, req, vm, rec, func(ctx context.Context, watch func(int)) (operationResult, error) {
		res, err := d.Exec(ctx, vm, guest.Script{Text: in.Script, Sudo: in.Sudo, Timeout: time.Duration(in.Timeout) * time.Second}, func() { watch(-1) })
		if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
			if errors.Is(err, guest.ErrStillRunning) {
				err = fmt.Errorf("the script did not end in %d seconds; %w", in.Timeout, guest.ErrStillRunning)
			} else {
				err = fmt.Errorf("the script did not end in %d seconds; the session was closed, but programs it started may still run", in.Timeout)
			}
		}
		if err != nil {
			return operationResult{}, err
		}
		return operationResult{execResult: scriptResult(res)}, nil
	})
	return nil, execOut{out.operationOut, out.execResult}, err
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}
