package tools

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

type CopyFunc func(ctx context.Context, vm worker.VM, transfer guest.Transfer, watch func(int)) (guest.Copied, error)

type copyIn struct {
	VM        string `json:"vm" jsonschema:"VM name or ID"`
	HostPath  string `json:"host_path" jsonschema:"absolute file path in an allowed host folder"`
	GuestPath string `json:"guest_path" jsonschema:"absolute file path starting with a drive in the Windows guest"`
	Overwrite bool   `json:"overwrite,omitempty" jsonschema:"replace an existing destination file"`
}

type copyResult struct {
	Bytes  *int64 `json:"bytes,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

type copyOut struct {
	operationOut
	copyResult
}

func (d Deps) addCopy(s *server) {
	add := func(tool, direction string) {
		addTool(s, &mcp.Tool{
			Name:        tool,
			Description: "Copy one file " + direction + " with the stored account. The destination folder must exist." + goesOn,
			Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true), OpenWorldHint: new(false)},
		}, func(ctx context.Context, req *mcp.CallToolRequest, in copyIn) (*mcp.CallToolResult, copyOut, error) {
			return d.copyFile(ctx, req, tool, in)
		})
	}
	add("vm_copy_to", "from the host to a Windows guest")
	add("vm_copy_from", "from a Windows guest to the host")
}

func (d Deps) copyFile(ctx context.Context, req *mcp.CallToolRequest, tool string, in copyIn) (*mcp.CallToolResult, copyOut, error) {
	rec := audit.Record{Tool: tool, VM: in.VM}
	if d.Elevated {
		return nil, copyOut{}, d.record(ctx, rec, errors.New("file transfer is disabled when elevated; join Hyper-V Administrators and run tweezers without elevation"))
	}
	need, folders := policy.CopyFrom, d.Policy.CopyFrom
	if tool == "vm_copy_to" {
		need, folders = policy.CopyTo, d.Policy.CopyTo
	}
	tr := guest.Transfer{To: need == policy.CopyTo, GuestPath: in.GuestPath, Overwrite: in.Overwrite, Limit: int64(d.Policy.Permitted().CopyLimitMB) << 20}
	invalid := d.Policy.Check(need)
	if invalid == nil {
		tr.Folder, tr.Relative, invalid = policy.Within(folders, in.HostPath)
	}
	_, name := filepath.Split(in.GuestPath)
	if invalid == nil && (!policy.IsLocalPath(in.GuestPath) || !filepath.IsLocal(in.GuestPath[3:]) ||
		strings.ContainsAny(in.GuestPath[2:], ":*?\x00\r\n") || strings.TrimRight(name, ". ") == "") {
		invalid = errors.New("guest_path must name a file starting with a drive, without a stream or wildcard")
	}
	if invalid == nil {
		// What is not a path may be text for another tool, so only paths are recorded.
		rec.Detail = fmt.Sprintf("host %s, guest %s, overwrite %t", in.HostPath, in.GuestPath, in.Overwrite)
		invalid = d.ops.room()
	}
	vm, err := d.admit(ctx, need, &rec, invalid)
	if err != nil {
		return nil, copyOut{}, err
	}
	if vm.State == "paused" {
		return nil, copyOut{}, d.record(ctx, rec, errPaused)
	}
	if vm.State != "running" {
		return nil, copyOut{}, d.record(ctx, rec, fmt.Errorf("the VM is not running (state: %s)", vm.State))
	}
	out, err := d.run(ctx, req, vm, rec, func(ctx context.Context, watch func(int)) (operationResult, error) {
		r, err := d.Copy(ctx, vm, tr, watch)
		if err != nil {
			return operationResult{}, err
		}
		finished := rec
		finished.Detail += fmt.Sprintf(", %d bytes", r.Bytes)
		_ = d.record(ctx, finished, nil) // the file is there; an error would suggest that it is not
		return operationResult{copyResult: copyResult{Bytes: &r.Bytes, SHA256: r.SHA256}}, nil
	})
	return nil, copyOut{out.operationOut, out.copyResult}, err
}
