package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

type networkIn struct {
	VM      string `json:"vm" jsonschema:"VM name or ID"`
	Action  string `json:"action" jsonschema:"connect or disconnect"`
	Switch  string `json:"switch,omitempty" jsonschema:"allowed switch name or ID, only for connect"`
	Adapter string `json:"adapter,omitempty" jsonschema:"adapter name or ID from vm_info, required for multiple adapters"`
}

func (d Deps) network(ctx context.Context, call *mcp.CallToolRequest, in networkIn) (*mcp.CallToolResult, changeOut, error) {
	rec := audit.Record{Tool: "vm_network", VM: in.VM, Detail: in.Action}
	var invalid error
	if (in.Action == "connect") != (in.Switch != "") {
		invalid = errors.New("give switch for connect and omit it for disconnect")
	}
	return d.change(ctx, call, rec, policy.Network, invalid, func(ctx context.Context, c change) (changeResult, error) {
		i, err := d.readInfo(ctx, c.vm, "state", "networks")
		if err != nil {
			return changeResult{}, err
		}
		if i.State != "off" && i.State != "running" {
			return changeResult{}, errors.New("the VM must be off or running to change its network")
		}
		a, err := adapter(i.Networks, in.Adapter)
		if err != nil {
			return changeResult{}, err
		}
		res, err := d.Worker.Call(ctx, worker.Request{Op: "switches"})
		if err != nil {
			return changeResult{}, err
		}
		var before, after worker.Switch
		if a.SwitchID != "" {
			before, err = d.resolveSwitch(res.Switches, a.SwitchID)
			if err != nil || !strings.EqualFold(before.ID, a.SwitchID) {
				return changeResult{}, errors.New("the user must also allow the current switch by ID with --allow-switch")
			}
		} else if in.Action == "disconnect" {
			return changeResult{}, errors.New("this adapter is already disconnected; check vm_info")
		}
		if in.Action == "connect" {
			after, err = d.resolveSwitch(res.Switches, in.Switch)
			if err != nil {
				return changeResult{}, err
			}
		}
		req := worker.Request{Op: "network", Device: a.ID, Expect: a.SwitchID, Switch: after.ID}
		err = d.apply(ctx, c, req, fmt.Sprintf("%s from %s to %s", a.ID, a.SwitchID, after.ID))
		return changeResult{Before: before.Name, After: after.Name}, err
	})
}

func adapter(list []worker.Network, name string) (worker.Network, error) {
	var found []worker.Network
	for _, a := range list {
		if name == "" || strings.EqualFold(name, a.ID) || strings.EqualFold(name, a.Name) {
			found = append(found, a)
		}
	}
	if len(found) != 1 || found[0].ID == "" {
		return worker.Network{}, errors.New("give the name or ID of one adapter from vm_info")
	}
	return found[0], nil
}

func (d Deps) resolveSwitch(list []worker.Switch, name string) (worker.Switch, error) {
	s, err := d.Policy.ResolveSwitch(list, name)
	if err != nil {
		return worker.Switch{}, err
	}
	// An ID in the call must not bypass ambiguity in the user's allowlist.
	for _, allowed := range d.Policy.Switches {
		if match, err := d.Policy.ResolveSwitch(list, allowed); err == nil && match.ID == s.ID && s.ID != "" {
			return s, nil
		}
	}
	return worker.Switch{}, errors.New("the switch name is ambiguous; the user can allow it by ID with --allow-switch")
}
