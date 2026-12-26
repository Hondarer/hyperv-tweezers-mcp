package guest

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/vmlock"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

// Guests runs scripts in guests and copies files with the way that fits the kernel of the guest: PowerShell Direct for
// Windows and SSH for Linux.
type Guests struct {
	Worker interface {
		Call(context.Context, worker.Request) (*worker.Response, error)
	}
	// Account returns the stored credential of a VM.
	Account func(vm worker.VM) (cred.Credential, error)
	// Replaced in tests. network returns the open connections and addresses of the host.
	network network
}

// Script is what Guests.Exec runs.
type Script struct {
	Text    string
	Sudo    bool // as root, only for Linux
	Timeout time.Duration
}

var errUnknownKernel = errors.New("it is not known yet whether this guest runs Windows or Linux. After a start, wait with vm_wait until exec. " +
	"If that does not help, the integration service key_value (Key-Value Pair Exchange) of the VM is disabled; the user can enable it in Hyper-V Manager")

// kernel returns "windows" or "linux".
func (g *Guests) kernel(ctx context.Context, vm worker.VM) (string, error) {
	res, err := g.Worker.Call(ctx, worker.Request{Op: "status", VM: vm.ID})
	switch {
	case err != nil:
		return "", err
	case res.Status == nil:
		return "", errors.New("the worker returned no VM state")
	case res.Status.Kernel == "windows", res.Status.Kernel == "linux":
		return res.Status.Kernel, nil
	case res.Status.Kernel == "":
		return "", errUnknownKernel
	}
	return "", errors.New("this guest runs neither Windows nor Linux; use the screen, keyboard and mouse")
}

// Exec runs a script in the guest. Calls for the same VM run one at a time; started tells that the turn has come.
func (g *Guests) Exec(ctx context.Context, vm worker.VM, s Script, started func()) (*Result, error) {
	c, err := g.Account(vm)
	if err != nil {
		return nil, err
	}
	kernel, err := g.kernel(ctx, vm)
	if err != nil {
		return nil, err
	}
	if kernel == "linux" {
		unlock, err := vmlock.Lock(ctx, vmlock.Exec, vm.ID)
		if err != nil {
			return nil, err
		}
		defer unlock()
		started()
		return g.runShell(ctx, vm, c, s)
	}
	if s.Sudo {
		return nil, errors.New("sudo is only for Linux guests; in Windows the script has the rights of the stored account")
	}
	r, err := Run(ctx, c, s.Text, s.Timeout, started)
	if r != nil {
		r.Shell = "powershell"
	}
	return r, err
}

// Copy copies a file between the host and the guest.
func (g *Guests) Copy(ctx context.Context, vm worker.VM, t Transfer, watch func(int)) (Copied, error) {
	c, err := g.Account(vm)
	if err != nil {
		return Copied{}, err
	}
	kernel, err := g.kernel(ctx, vm)
	if err != nil {
		return Copied{}, err
	}
	if linux := strings.HasPrefix(t.GuestPath, "/"); linux != (kernel == "linux") {
		if linux {
			return Copied{}, errors.New("this is a Windows guest: guest_path must start with a drive")
		}
		return Copied{}, errors.New("this is a Linux guest: guest_path must start with /")
	}
	if kernel != "linux" {
		return Copy(ctx, c, t, watch)
	}
	unlock, err := vmlock.Lock(ctx, vmlock.Exec, vm.ID)
	if err != nil {
		return Copied{}, err
	}
	defer unlock()
	watch(0)
	return g.copyShell(ctx, vm, c, t, watch, copyIdle)
}

// Ready signs in and does nothing. retry tells that a later try may succeed.
func (g *Guests) Ready(ctx context.Context, vm worker.VM) (retry bool, err error) {
	c, err := g.Account(vm)
	if err != nil {
		return false, err
	}
	kernel, err := g.kernel(ctx, vm)
	if err != nil {
		return errors.Is(err, errUnknownKernel), err
	}
	if kernel != "linux" {
		return Ready(ctx, c)
	}
	unlock, err := vmlock.Lock(ctx, vmlock.Exec, vm.ID)
	if err != nil {
		return false, err
	}
	defer unlock()
	client, err := g.signIn(ctx, vm, c)
	if err != nil {
		return !final(err), err
	}
	client.Close()
	return false, nil
}
