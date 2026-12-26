package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/vmlock"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

func (d Deps) addChanges(s *server) {
	destructive := &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)}
	addTool(s, &mcp.Tool{
		Name:        "vm_dvd",
		Description: "Insert an allowed ISO, replacing an allowed ISO first, or eject all allowed ISOs." + goesOn,
		Annotations: destructive,
	}, d.dvd, oneOf("action", []string{"insert", "eject"}))
	addTool(s, &mcp.Tool{
		Name:        "vm_configure",
		Description: "Change the processor count or memory of an off VM. Sizes in MB must be even. To change mode, give startup for static and all three sizes for dynamic." + goesOn,
		Annotations: destructive,
	}, d.configure, oneOf("memory_mode", []string{"dynamic", "static"}), atLeast("cpu", 1), atLeast("memory_startup_mb", 2), atLeast("memory_minimum_mb", 2), atLeast("memory_maximum_mb", 2))
	addTool(s, &mcp.Tool{
		Name:        "vm_network",
		Description: "Connect a VM adapter to an allowed switch or disconnect it. The current switch must also be allowed." + goesOn,
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(true)},
	}, d.network, oneOf("action", []string{"connect", "disconnect"}))
}

type changeOut struct {
	operationOut
	changeResult
}

type changeResult struct {
	Before     any   `json:"before,omitempty" jsonschema:"previous configuration or switch name"`
	After      any   `json:"after,omitempty" jsonschema:"new configuration or switch name"`
	DriveAdded *bool `json:"drive_added,omitempty"`
}

type change struct {
	vm    worker.VM
	rec   audit.Record
	watch func(int)
}

func (d Deps) change(ctx context.Context, call *mcp.CallToolRequest, rec audit.Record, need policy.Permission, invalid error, work func(context.Context, change) (changeResult, error)) (*mcp.CallToolResult, changeOut, error) {
	vm, err := d.admit(ctx, need, &rec, cmp.Or(invalid, d.ops.room()))
	if err != nil {
		return nil, changeOut{}, err
	}
	out, err := d.run(ctx, call, vm, rec, func(ctx context.Context, watch func(int)) (operationResult, error) {
		// Two partial changes must not both read the same old settings and undo each other.
		unlock, err := vmlock.Lock(ctx, "settings", vm.ID)
		if err != nil {
			return operationResult{}, err
		}
		defer unlock()
		result, err := work(ctx, change{vm, rec, watch})
		return operationResult{changeResult: result}, err
	})
	return nil, changeOut{out.operationOut, out.changeResult}, err
}

func (d Deps) apply(ctx context.Context, c change, req worker.Request, detail string) error {
	c.rec.Detail = detail
	if err := d.record(ctx, c.rec, nil); err != nil {
		return err
	}
	req.VM, req.TimeoutMs, req.Watch = c.vm.ID, manageTimeoutMs, c.watch
	if req.Op == "dvd" && req.Path != "" {
		// Call can return on cancellation while the worker is still inserting the ISO.
		// Keep the file locked until the reply.
		if err := ctx.Err(); err != nil {
			return err
		}
		ctx = context.WithoutCancel(ctx)
	}
	_, err := d.Manage.Call(ctx, req)
	return err
}

type configureIn struct {
	VM      string `json:"vm" jsonschema:"VM name or ID"`
	CPU     int    `json:"cpu,omitempty" jsonschema:"number of virtual processors"`
	Mode    string `json:"memory_mode,omitempty" jsonschema:"dynamic or static"`
	Startup int    `json:"memory_startup_mb,omitempty" jsonschema:"startup size, or the fixed size for static memory"`
	Minimum int    `json:"memory_minimum_mb,omitempty" jsonschema:"minimum for dynamic memory"`
	Maximum int    `json:"memory_maximum_mb,omitempty" jsonschema:"maximum for dynamic memory"`
}

type settings struct {
	CPU     int    `json:"cpu"`
	Mode    string `json:"memory_mode"`
	Startup int    `json:"memory_startup_mb"`
	Minimum int    `json:"memory_minimum_mb,omitempty"`
	Maximum int    `json:"memory_maximum_mb,omitempty"`
}

func configuration(cpu int, m worker.Memory) settings {
	s := settings{CPU: cpu, Mode: m.Mode, Startup: m.StartupMB}
	if m.Mode == "dynamic" {
		s.Minimum, s.Maximum = m.MinimumMB, m.MaximumMB
	}
	return s
}

func (d Deps) configure(ctx context.Context, call *mcp.CallToolRequest, in configureIn) (*mcp.CallToolResult, changeOut, error) {
	rec := audit.Record{Tool: "vm_configure", VM: in.VM}
	memory := in.Mode != "" || in.Startup != 0 || in.Minimum != 0 || in.Maximum != 0
	need := policy.CPU
	var invalid error
	if in.CPU == 0 && !memory {
		invalid = errors.New("give cpu or a memory setting")
	}
	if in.CPU != 0 {
		invalid = d.Policy.Check(policy.CPU)
		if invalid == nil && in.CPU > d.Policy.MaxCPU {
			invalid = errors.New("cpu exceeds --max-cpu; check vm_list")
		}
	}
	if memory && invalid == nil {
		need = policy.Memory
		for _, n := range []int{in.Startup, in.Minimum, in.Maximum} {
			if n%2 != 0 || n > d.Policy.MaxMemoryMB {
				invalid = cmp.Or(d.Policy.Check(policy.Memory), errors.New("give even sizes in MB within --max-memory; check vm_list"))
				break
			}
		}
	}
	return d.change(ctx, call, rec, need, invalid, func(ctx context.Context, c change) (changeResult, error) {
		i, err := d.readInfo(ctx, c.vm, "state", "cpu", "memory")
		if err != nil {
			return changeResult{}, err
		}
		if i.State != "off" {
			return changeResult{}, errors.New("shut down the VM before changing CPU or memory")
		}
		if i.CPU < 1 || i.Memory.Mode != "dynamic" && i.Memory.Mode != "static" {
			return changeResult{}, errors.New("check the VM's CPU and memory in Hyper-V Manager")
		}
		req := worker.Request{Op: "configure", CPU: in.CPU}
		m := i.Memory
		if memory {
			m, err = in.memory(m)
			if err != nil {
				return changeResult{}, err
			}
			req.Memory = &m
		}
		before, after := configuration(i.CPU, i.Memory), configuration(cmp.Or(in.CPU, i.CPU), m)
		err = d.apply(ctx, c, req, fmt.Sprintf("before %+v after %+v", before, after))
		return changeResult{Before: before, After: after}, err
	})
}

func (in configureIn) memory(old worker.Memory) (worker.Memory, error) {
	mode := cmp.Or(in.Mode, old.Mode)
	// Require every size on a mode change so an old value above the limit cannot become active.
	if mode != old.Mode && (in.Startup == 0 || mode == "dynamic" && (in.Minimum == 0 || in.Maximum == 0)) {
		return old, errors.New("to change memory mode give memory_startup_mb and, for dynamic, memory_minimum_mb and memory_maximum_mb")
	}
	m := worker.Memory{Mode: mode, StartupMB: cmp.Or(in.Startup, old.StartupMB), MinimumMB: cmp.Or(in.Minimum, old.MinimumMB), MaximumMB: cmp.Or(in.Maximum, old.MaximumMB)}
	if mode == "static" {
		if in.Minimum != 0 || in.Maximum != 0 {
			return old, errors.New("omit memory_minimum_mb and memory_maximum_mb for static memory")
		}
		m.MinimumMB, m.MaximumMB = m.StartupMB, m.StartupMB
	}
	if m.MinimumMB < 1 || m.MinimumMB > m.StartupMB || m.StartupMB > m.MaximumMB {
		return old, errors.New("choose memory sizes with minimum <= startup <= maximum")
	}
	return m, nil
}
