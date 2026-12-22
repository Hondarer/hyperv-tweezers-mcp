package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const credentialSynopsis = `usage: tweezers credential set [--user NAME] [--password-stdin] VM
       tweezers credential delete VM
       tweezers credential list
`

const credentialAbout = `
Stores the guest account that vm_exec uses, in Windows Credential Manager. VM is a name or an ID.

commands:
  set     store the account of a VM; asks for what is not given
  delete  delete the account of a VM
  list    list the VMs and the user names, without the passwords

options of set:
  --user NAME       user name in the VM
  --password-stdin  read the password from the first line of standard input (needs --user)

exit codes:
  0  success, or help was printed
  1  the operation failed
  2  wrong usage
`

func credentialMain(args []string, stdout, stderr io.Writer) int {
	var err error = usageError("a command is required: set, delete or list")
	if len(args) > 0 {
		switch rest := args[1:]; {
		case isHelp(args[0]), len(rest) == 1 && rest[0] != "help" && isHelp(rest[0]):
			err = flag.ErrHelp
		case args[0] == "set":
			err = credentialSet(rest, stderr)
		case args[0] == "delete" && len(rest) != 1:
			err = usageError("delete needs exactly one VM")
		case args[0] == "delete":
			err = credentialDelete(rest[0])
		case args[0] == "list" && len(rest) != 0:
			err = usageError("list takes no arguments")
		case args[0] == "list":
			err = credentialList(stdout)
		default:
			err = usageError("unknown command; use set, delete or list")
		}
	}
	var wrong usageError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(stdout, credentialSynopsis, credentialAbout)
		return 0
	case errors.As(err, &wrong):
		return failUsage(stderr, "tweezers credential", credentialSynopsis, wrong.Error())
	}
	fmt.Fprintln(stderr, "tweezers:", err)
	return 1
}

// usageError tells what is wrong with the command line. It never quotes an argument, which may be a
// password given in the wrong place.
type usageError string

func (e usageError) Error() string { return string(e) }

func credentialSet(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("credential set", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	user := fs.String("user", "", "")
	fromStdin := fs.Bool("password-stdin", false, "")
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return err
	case err != nil:
		return usageError("an option is unknown or has no valid value")
	case fs.NArg() != 1:
		return usageError("set needs exactly one VM, after the options")
	case *fromStdin && *user == "":
		return usageError("--password-stdin needs --user")
	}
	vm, err := findVM(fs.Arg(0))
	if err != nil {
		return err
	}
	in := bufio.NewReader(os.Stdin)
	if *user == "" {
		fmt.Fprint(stderr, "User name in the VM: ")
		line, err := in.ReadString('\n')
		if err != nil {
			return errors.New("no user name was entered")
		}
		*user = strings.TrimSpace(line)
	}
	var password string
	if *fromStdin {
		line, err := in.ReadString('\n')
		if err != nil && line == "" {
			return errors.New("standard input holds no password")
		}
		password = strings.TrimRight(line, "\r\n")
	} else {
		fmt.Fprint(stderr, "Password: ")
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(stderr)
		if err != nil {
			return errors.New("the password cannot be read here; use a console, or --password-stdin")
		}
		password = string(b)
	}
	return cred.Set(cred.Credential{VMID: vm.ID, VMName: vm.Name, User: *user, Password: password})
}

// credentialDelete looks at the stored entries only, so that it also works after the VM was removed.
func credentialDelete(nameOrID string) error {
	list, err := cred.List()
	if err != nil {
		return err
	}
	var found []cred.Credential
	for _, c := range list {
		if strings.EqualFold(c.VMID, nameOrID) {
			return cred.Delete(c.VMID)
		}
		if strings.EqualFold(c.VMName, nameOrID) {
			found = append(found, c)
		}
	}
	switch len(found) {
	case 0:
		return cred.ErrNotFound
	case 1:
		return cred.Delete(found[0].VMID)
	}
	return fmt.Errorf("%d entries have this name; use the ID from credential list", len(found))
}

func credentialList(stdout io.Writer) error {
	list, err := cred.List()
	if err != nil {
		return err
	}
	for _, c := range list {
		fmt.Fprintf(stdout, "%s  %s  %s\n", c.VMID, c.VMName, c.User)
	}
	return nil
}

func findVM(nameOrID string) (worker.VM, error) {
	path, err := workerPath("")
	if err != nil {
		return worker.VM{}, err
	}
	client := worker.NewClient(path)
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := client.Call(ctx, worker.Request{Op: "list"})
	if err != nil {
		return worker.VM{}, err
	}
	return policy.Policy{AllowVMs: []string{nameOrID}}.Resolve(res.VMs, nameOrID)
}
