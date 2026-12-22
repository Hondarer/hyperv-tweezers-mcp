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

const credentialUsage = `usage: tweezers credential set [--user NAME] [--password-stdin] VM
       tweezers credential delete VM
       tweezers credential list

Stores the guest account that vm_exec uses, in Windows Credential Manager. VM is a name or an ID.
`

func credentialMain(args []string, stdout, stderr io.Writer) int {
	err := errUsage
	if len(args) > 0 {
		switch args[0] {
		case "set":
			err = credentialSet(args[1:], stderr)
		case "delete":
			if len(args) == 2 {
				err = credentialDelete(args[1])
			}
		case "list":
			if len(args) == 1 {
				err = credentialList(stdout)
			}
		}
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage), errors.Is(err, flag.ErrHelp):
		fmt.Fprint(stderr, credentialUsage)
		return 2
	}
	fmt.Fprintln(stderr, "tweezers:", err)
	return 1
}

var errUsage = errors.New("wrong usage")

func credentialSet(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("credential set", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	user := fs.String("user", "", "")
	fromStdin := fs.Bool("password-stdin", false, "")
	if fs.Parse(args) != nil || fs.NArg() != 1 || *fromStdin && *user == "" {
		return errUsage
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
