// tweezers is an MCP server that operates Hyper-V virtual machines from the host:
//
//	tweezers --mcp --allow-vm NAME [--allow-input] [--allow-power] [--allow-checkpoint] [--allow-exec]
//
// Standard output carries MCP JSON-RPC only; diagnostics go to standard error.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/tools"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/version"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const usage = `usage: tweezers --mcp --allow-vm NAME [options]
       tweezers credential set|delete|list    guest accounts for vm_exec
       tweezers version

tweezers is an MCP server on standard input and output that operates Hyper-V virtual machines
from the host. The user must be in Hyper-V Administrators or Administrators.

Options:
`

func main() {
	log.SetOutput(os.Stderr)
	log.SetPrefix("tweezers: ")
	log.SetFlags(0)
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type options struct {
	mcp      bool
	policy   policy.Policy
	worker   string
	auditLog string
}

func parse(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("tweezers", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	fs.BoolVar(&o.mcp, "mcp", false, "serve MCP over standard input and output")
	fs.Func("allow-vm", "allow the VM with this `name or ID` (repeatable; without it no VM can be used)", func(s string) error {
		if s == "" {
			return errors.New("the name is empty")
		}
		o.policy.AllowVMs = append(o.policy.AllowVMs, s)
		return nil
	})
	fs.BoolVar(&o.policy.AllowInput, "allow-input", false, "allow keyboard and mouse input; without this and the options below the VMs can only be viewed")
	fs.BoolVar(&o.policy.AllowPower, "allow-power", false, "allow starting and stopping the VMs")
	fs.BoolVar(&o.policy.AllowCheckpoint, "allow-checkpoint", false, "allow listing, creating and applying checkpoints, and deleting those that tweezers created")
	fs.BoolVar(&o.policy.AllowExec, "allow-exec", false, "allow running PowerShell in the VMs with the accounts of \"tweezers credential\"")
	fs.StringVar(&o.auditLog, "audit-log", "", "append a record of each tool call to this `file` (typed text and scripts are not recorded)")
	fs.StringVar(&o.worker, "worker", "", "`path` of tweezers-worker.exe (default: next to tweezers.exe)")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() != 0 || !o.mcp {
		fs.Usage()
		return o, errors.New("wrong usage")
	}
	return o, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		fmt.Fprintln(stdout, version.Version)
		return 0
	}
	if len(args) > 0 && args[0] == "credential" {
		return credentialMain(args[1:], stdout, stderr)
	}
	o, err := parse(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return 2
	}
	if err := serve(o); err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

func serve(o options) error {
	path, err := workerPath(o.worker)
	if err != nil {
		return err
	}
	var logger *audit.Logger
	if o.auditLog != "" {
		if logger, err = audit.Open(o.auditLog); err != nil {
			return fmt.Errorf("open the audit log: %w", err)
		}
		defer logger.Close()
	}
	client := worker.NewClient(path)
	defer client.Close()
	manage := worker.NewClient(path) // started with the first power or checkpoint operation
	defer manage.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	server := tools.NewServer(tools.Deps{Worker: client, Manage: manage, Exec: execInGuest, Policy: o.policy, Audit: logger})
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

// workerPath returns the absolute path of the worker, which is next to this executable by default.
func workerPath(path string) (string, error) {
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		path = filepath.Join(filepath.Dir(exe), "tweezers-worker.exe")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("the worker was not found: %w", err)
	}
	return path, nil
}

func execInGuest(ctx context.Context, vm worker.VM, script string) (*guest.Result, error) {
	c, err := cred.Get(vm.ID)
	if errors.Is(err, cred.ErrNotFound) {
		return nil, errors.New("no account is stored for this VM; the user can store one with: tweezers credential set VM")
	}
	if err != nil {
		return nil, fmt.Errorf("read the stored account: %w", err)
	}
	return guest.Run(ctx, c, script)
}
