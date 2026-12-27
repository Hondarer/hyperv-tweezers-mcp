package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sys/windows"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

type dvdIn struct {
	VM     string `json:"vm" jsonschema:"VM name or ID"`
	Action string `json:"action" jsonschema:"insert or eject"`
	ISO    string `json:"iso,omitempty" jsonschema:"absolute host path of an allowed ISO, only for insert"`
}

func (d Deps) dvd(ctx context.Context, call *mcp.CallToolRequest, in dvdIn) (*mcp.CallToolResult, changeOut, error) {
	rec := audit.Record{Tool: "vm_dvd", VM: in.VM, Detail: in.Action}
	var invalid error
	if (in.Action == "insert") != (in.ISO != "") {
		invalid = errors.New("give iso for insert and omit it for eject")
	}
	return d.change(ctx, call, rec, policy.ISO, invalid, func(ctx context.Context, c change) (changeResult, error) {
		i, err := d.readInfo(ctx, c.vm, "dvds")
		if err != nil {
			return changeResult{}, err
		}
		var allowed, empty []worker.DVD
		for _, drive := range i.DVDs {
			if drive.ID == "" {
				return changeResult{}, errors.New("cannot identify a DVD drive; check it in Hyper-V Manager")
			}
			if drive.Path == "" {
				empty = append(empty, drive)
			} else if _, ok := d.attachedISO(drive.Path); ok {
				allowed = append(allowed, drive)
			}
		}
		if in.Action == "eject" {
			if len(allowed) == 0 {
				return changeResult{}, errors.New("there is no allowed ISO to eject; check vm_info")
			}
			for _, drive := range allowed {
				req := worker.Request{Op: "dvd", Device: drive.ID, Expect: drive.Path}
				if err := d.apply(ctx, c, req, "eject "+drive.ID); err != nil {
					return changeResult{}, err
				}
			}
			return changeResult{DriveAdded: new(false)}, nil
		}
		var drive worker.DVD
		switch {
		case len(allowed) > 0:
			drive = allowed[0]
		case len(empty) > 0:
			drive = empty[0]
		case len(i.DVDs) > 0:
			return changeResult{}, errors.New("no drive is empty or holds an allowed ISO; check vm_info")
		case i.Generation != 2 && i.State != "off":
			return changeResult{}, errors.New("shut down the VM before adding a DVD drive")
		}
		file, path, err := d.openISO(in.ISO)
		if err != nil {
			return changeResult{}, err
		}
		defer file.Close()
		req := worker.Request{Op: "dvd", Device: drive.ID, Expect: drive.Path, Path: path}
		err = d.apply(ctx, c, req, "insert "+drive.ID+" "+path)
		return changeResult{DriveAdded: new(drive.ID == "")}, err
	})
}

func isoPath(path string) bool {
	return policy.IsLocalPath(path) && !strings.Contains(path[2:], ":") && strings.EqualFold(filepath.Ext(path), ".iso")
}

// Resolve junctions as well as symbolic links, using the object we actually opened.
func finalPath(f *os.File) string {
	buf := make([]uint16, 32768)
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(f.Fd()), &buf[0], uint32(len(buf)), 0)
	if err != nil || int(n) >= len(buf) {
		return ""
	}
	return strings.TrimPrefix(windows.UTF16ToString(buf[:n]), `\\?\`)
}

func (d Deps) allowedISO(path string) bool {
	if !isoPath(path) {
		return false
	}
	for _, dir := range d.Policy.ISO {
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		root := finalPath(f)
		f.Close()
		if !policy.IsLocalPath(root) {
			continue
		}
		if _, _, err := policy.Within([]string{root}, path); err == nil {
			return true
		}
	}
	return false
}

func (d Deps) attachedISO(path string) (string, bool) {
	if len(d.Policy.ISO) == 0 || !isoPath(path) {
		return "", false
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		// Hyper-V retains the path even after the file is removed.
		_, _, err = policy.Within(d.Policy.ISO, path)
		return path, err == nil || d.allowedISO(path)
	}
	if err != nil {
		return "", false
	}
	defer f.Close()
	resolved := finalPath(f)
	info, err := f.Stat()
	return resolved, err == nil && info.Mode().IsRegular() && d.allowedISO(resolved)
}

var errISO = errors.New("give the absolute path of a readable .iso file in a folder allowed with --allow-iso")

func (d Deps) openISO(path string) (*os.File, string, error) {
	path, allowed := d.attachedISO(path)
	if !allowed {
		return nil, "", errISO
	}
	f, resolved, err := openLocked(path)
	if err != nil || !d.allowedISO(resolved) {
		f.Close()
		return nil, "", errISO
	}
	return f, resolved, nil
}

// openLocked opens a file so that nobody can write, replace or delete it until it is closed. It also returns the path
// behind all links. The file is nil after an error.
func openLocked(path string) (*os.File, string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, "", err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, "", err
	}
	f := os.NewFile(uintptr(h), path)
	resolved := finalPath(f)
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || !policy.IsLocalPath(resolved) {
		f.Close()
		return nil, "", errors.New("this is not a file on a drive of the host")
	}
	return f, resolved, nil
}
