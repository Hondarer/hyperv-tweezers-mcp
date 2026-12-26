package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/doctor"
)

func (d Deps) addDoctor(s *server) {
	addTool(s, &mcp.Tool{
		Name:        "tweezers_doctor",
		Description: "Check the host, server options and allowed VMs without signing in. Each check reports ok, warning or error and how to fix a problem.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: new(false), OpenWorldHint: new(false)},
	}, d.doctor)
}

type doctorOut struct {
	Checks []doctor.Check `json:"checks"`
}

func (d Deps) doctor(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, doctorOut, error) {
	if err := d.record(ctx, audit.Record{Tool: "tweezers_doctor"}, nil); err != nil {
		return nil, doctorOut{}, err
	}
	c := doctor.Config{Worker: d.Worker, Policy: d.Policy, Accounts: d.Accounts, AuditLog: d.Audit.Path()}
	return nil, doctorOut{Checks: c.Run(ctx)}, nil
}
