// tweezers is an MCP server that operates Hyper-V virtual machines from the host:
//
//	tweezers --mcp --allow-vm NAME [--allow-input] [--allow-power[=ACTIONS]] [--allow-checkpoint[=ACTIONS]] [--allow-exec]
//
// "tweezers --help" lists the other options.
//
// "tweezers session start" serves the same tools to "tweezers call", for agents that can only use a shell.
//
// The exit code is 0 for success and help, 1 for a failure and 2 for wrong usage. Package cli defines more.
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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/sys/windows"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/audit"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/cli"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/tools"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/version"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const synopsis = `usage: tweezers --mcp --allow-vm NAME [options]
       tweezers register --agent AGENT [--name NAME] [options]
       tweezers session start|status|list|stop
       tweezers tools [TOOL ...]
       tweezers call TOOL [KEY=VALUE ...]
       tweezers credential set|delete|list
       tweezers doctor [options]
       tweezers version
       tweezers help [COMMAND]
`

const about = `
tweezers is an MCP server on standard input and output that operates Hyper-V virtual machines
from the host. The user must be in Hyper-V Administrators or Administrators.

commands:
  register    print the command or the settings that register tweezers with an agent
  session     keep the tools running for agents that use them from a shell
  tools       list the tools of a session
  call        call a tool of a session
  credential  store, delete or list the guest accounts for vm_exec and copying files
  doctor      check the host and the server options
  version     print the version

Run 'tweezers help COMMAND' for help with a command.

exit codes:
  0  success, or help was printed
  1  the operation failed
  2  wrong usage
  3  the operation goes on (call)
  4  no session, or the connection to it was lost (session, tools, call)
  5  interrupted (tools, call)

options:
`

const versionUsage = `usage: tweezers version
       tweezers --version

Prints the version.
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
	hide     bool
}

// parse reads the options of the server. It returns the flags too, which print the list of options.
func parse(args []string) (options, *flag.FlagSet, error) {
	var o options
	fs := flag.NewFlagSet("tweezers", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // run prints errors and the help
	fs.BoolVar(&o.mcp, "mcp", false, "serve MCP over standard input and output")
	o.addTo(fs)
	err := fs.Parse(args)
	switch {
	case err != nil:
	case len(args) == 0:
		err = errors.New("give --mcp to serve MCP, or a command")
	case fs.NArg() != 0 && fs.NArg() == len(args):
		err = fmt.Errorf("unknown command %q", fs.Arg(0))
	case fs.NArg() != 0:
		err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
	case !o.mcp:
		err = errors.New("--mcp is required to serve MCP")
	}
	return o, fs, err
}

// addTo adds the options that set what the tools may do. The server, register and session start take them.
func (o *options) addTo(fs *flag.FlagSet) {
	fs.Func("allow-vm", "allow the VM with this `name or ID` (repeatable; without it no VM can be used)", func(s string) error {
		if s == "" {
			return errors.New("the name is empty")
		}
		o.policy.AllowVMs = append(o.policy.AllowVMs, s)
		return nil
	})
	fs.BoolVar(&o.policy.AllowInput, "allow-input", false, "allow keyboard and mouse input; without this and the options below the VMs can only be viewed")
	fs.BoolFunc("allow-power", "allow starting and stopping the VMs; --allow-power=start,shutdown allows only these of "+strings.Join(policy.PowerActions, ","),
		actions(&o.policy.AllowPower, policy.PowerActions))
	fs.BoolFunc("allow-checkpoint", "allow listing, creating and applying checkpoints, and deleting those that tweezers created; --allow-checkpoint=list,create allows only these of "+strings.Join(policy.CheckpointActions, ","),
		actions(&o.policy.AllowCheckpoint, policy.CheckpointActions))
	fs.BoolVar(&o.policy.AllowExec, "allow-exec", false, "allow running PowerShell in the VMs with the accounts of \"tweezers credential\"")
	folder := func(name, usage string, list *[]string) {
		fs.Func(name, usage, func(s string) error {
			if !policy.IsLocalPath(s) {
				return errors.New(`the folder must be an absolute path that starts with a drive, such as C:\work`)
			}
			*list = append(*list, filepath.Clean(s))
			return nil
		})
	}
	folder("allow-copy-to", "allow sending files of this `folder` to the VMs with the accounts of \"tweezers credential\" (repeatable)", &o.policy.CopyTo)
	folder("allow-copy-from", "allow receiving files of the VMs into this `folder` with the same accounts (repeatable)", &o.policy.CopyFrom)
	fs.Func("copy-limit", "largest file that can be copied, as a `size` such as 500MB or 4GB (default 1GB)", size(&o.policy.CopyLimitMB))
	folder("allow-iso", "allow inserting and ejecting the ISO files of this `folder` (repeatable)", &o.policy.ISO)
	fs.Func("max-cpu", "allow changing the number of processors of the VMs up to this `number`", func(s string) error {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return errors.New("use a number of 1 or more")
		}
		o.policy.MaxCPU = n
		return nil
	})
	fs.Func("max-memory", "allow changing the memory of the VMs up to this `size`, such as 8GB", size(&o.policy.MaxMemoryMB))
	fs.Func("allow-switch", "allow connecting the VMs to the virtual switch with this `name or ID` and disconnecting them from it (repeatable)", func(s string) error {
		if s == "" {
			return errors.New("the name is empty")
		}
		o.policy.Switches = append(o.policy.Switches, s)
		return nil
	})
	fs.BoolVar(&o.hide, "hide-disabled-tools", false, "leave the tools that are not allowed out of the list of tools; without this their errors tell which option allows them")
	fs.StringVar(&o.auditLog, "audit-log", "", "append a record of each tool call to this `file` (typed text and scripts are not recorded)")
	fs.StringVar(&o.worker, "worker", "", "`path` of tweezers-worker.exe (default: next to tweezers.exe)")
}

var sizeForm = regexp.MustCompile(`^([1-9][0-9]{0,6})(MB|GB)$`)

// size returns the function that reads a size into mb.
func size(mb *int) func(string) error {
	return func(s string) error {
		m := sizeForm.FindStringSubmatch(strings.ToUpper(s))
		if m == nil {
			return errors.New("use a whole number with MB or GB, such as 500MB or 4GB")
		}
		*mb, _ = strconv.Atoi(m[1]) // the form allows only digits
		if m[2] == "GB" {
			*mb *= 1024
		}
		return nil
	}
}

// actions returns the function that reads an option with or without a list of actions. Repeated options add up.
func actions(a *policy.Actions, known []string) func(string) error {
	return func(value string) error {
		if value == "true" { // what the flag package passes for an option without a value
			a.All = true
			return nil
		}
		return a.Add(value, known)
	}
}

func isHelp(arg string) bool {
	return arg == "help" || arg == "-h" || arg == "-help" || arg == "--help"
}

func printHelp(w io.Writer, fs *flag.FlagSet) {
	fmt.Fprint(w, synopsis, about)
	fs.SetOutput(w)
	fs.PrintDefaults()
}

// failUsage prints what is wrong and the short usage, and returns the exit code.
func failUsage(stderr io.Writer, command, synopsis, message string) int {
	// The flag package calls every option boolean that can stand without a value.
	message = strings.Replace(message, "invalid boolean value", "invalid value", 1)
	fmt.Fprintf(stderr, "%s: %s\n%sRun '%s --help' for help.\n", command, message, synopsis, command)
	return 2
}

func run(args []string, stdout, stderr io.Writer) int {
	// "help COMMAND" is the same as "COMMAND --help".
	if len(args) > 1 && isHelp(args[0]) {
		args = append(slices.Clone(args[1:]), "--help")
	}
	if len(args) > 0 {
		switch args[0] {
		case "credential":
			return credentialMain(args[1:], stdout, stderr)
		case "doctor":
			return doctorMain(args[1:], stdout, stderr)
		case "register":
			return registerMain(args[1:], stdout, stderr)
		case "session":
			return sessionMain(args[1:], stdout, stderr)
		case "tools":
			return cli.Tools(args[1:], cli.IO{In: os.Stdin, Out: stdout, Err: stderr})
		case "call":
			return cli.Call(args[1:], cli.IO{In: os.Stdin, Out: stdout, Err: stderr})
		case "version", "--version":
			return versionMain(args[1:], stdout, stderr)
		case "help":
			args = []string{"--help"}
		}
	}
	o, fs, err := parse(args)
	if errors.Is(err, flag.ErrHelp) {
		printHelp(stdout, fs)
		return 0
	}
	if err != nil {
		return failUsage(stderr, "tweezers", synopsis, err.Error())
	}
	if err := serve(o); err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

func versionMain(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 0:
		fmt.Fprintln(stdout, version.Version)
	case isHelp(args[0]):
		fmt.Fprint(stdout, versionUsage)
	default:
		return failUsage(stderr, "tweezers version", "usage: tweezers version\n", fmt.Sprintf("unexpected argument %q", args[0]))
	}
	return 0
}

func serve(o options) error {
	server, closeTools, err := newServer(o)
	if err != nil {
		return err
	}
	defer closeTools()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

// newServer returns the MCP server with the tools, and a function that ends what the tools started.
func newServer(o options) (*mcp.Server, func(), error) {
	path, err := workerPath(o.worker)
	if err != nil {
		return nil, nil, err
	}
	for _, folder := range slices.Concat(o.policy.CopyTo, o.policy.CopyFrom, o.policy.ISO) {
		if info, err := os.Stat(folder); err != nil {
			return nil, nil, fmt.Errorf("an allowed folder was not found: %w", err)
		} else if !info.IsDir() {
			return nil, nil, fmt.Errorf("%s is not a folder", folder)
		}
	}
	var logger *audit.Logger
	if o.auditLog != "" {
		if logger, err = audit.Open(o.auditLog); err != nil {
			return nil, nil, fmt.Errorf("open the audit log: %w", err)
		}
	}
	client := worker.NewClient(path)
	manage := worker.NewClient(path) // started with the first power or checkpoint operation
	server := tools.NewServer(tools.Deps{Worker: client, Manage: manage, Policy: o.policy, Audit: logger, HideDisabled: o.hide,
		Exec: execInGuest, Copy: copyInGuest, Ready: guestReady, Elevated: elevatedForCopy(), Accounts: cred.List})
	return server, func() {
		manage.Close()
		client.Close()
		logger.Close()
	}, nil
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

func elevatedForCopy() bool {
	// Token.IsElevated also returns false if the query fails. Refuse copies in that case.
	var elevation [4]byte
	var size uint32
	err := windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenElevation, &elevation[0], 4, &size)
	return err != nil || size != 4 || elevation != [4]byte{}
}

func guestAccount(vm worker.VM) (cred.Credential, error) {
	c, err := cred.Get(vm.ID)
	if errors.Is(err, cred.ErrNotFound) {
		return c, errors.New("no account is stored for this VM; the user can store one with: tweezers credential set VM")
	}
	if err != nil {
		return c, fmt.Errorf("read the stored account: %w", err)
	}
	return c, nil
}

func execInGuest(ctx context.Context, vm worker.VM, script string, timeout time.Duration, started func()) (*guest.Result, error) {
	c, err := guestAccount(vm)
	if err != nil {
		return nil, err
	}
	return guest.Run(ctx, c, script, timeout, started)
}

func guestReady(ctx context.Context, vm worker.VM) (bool, error) {
	c, err := guestAccount(vm)
	if err != nil {
		return false, err
	}
	return guest.Ready(ctx, c)
}

func copyInGuest(ctx context.Context, vm worker.VM, transfer guest.Transfer, watch func(int)) (guest.Copied, error) {
	c, err := guestAccount(vm)
	if err != nil {
		return guest.Copied{}, err
	}
	return guest.Copy(ctx, c, transfer, watch)
}
