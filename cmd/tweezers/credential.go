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
	"github.com/hondarer/hyperv-tweezers-mcp/internal/guest"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/worker"
)

const credentialSynopsis = `usage: tweezers credential set [--user NAME] [--password-stdin] [--key FILE]
                               [--address HOST] [--host-key FINGERPRINT] VM
       tweezers credential set [--user NAME] [--password-stdin] [--key FILE] --template NAME
       tweezers credential delete VM
       tweezers credential delete --template NAME
       tweezers credential list
`

const credentialAbout = `
Stores the guest account that vm_exec and the file copies use, in Windows Credential Manager.
VM is a name or an ID. For a Linux guest, run set while the VM runs: it also stores the key of the
SSH server, so that the password never goes to another computer.
The account of a template is used by all VMs that vm_create makes from it. A Linux guest must then
offer SSH over a Hyper-V socket; for the network, store an account for each VM.

commands:
  set     store the account of a VM; asks for what is not given
  delete  delete the account of a VM or a template
  list    list the VMs and templates, the user names, how to sign in and the stored addresses

options of set:
  --user NAME       user name in the VM
  --password-stdin  read the password from the first line of standard input (needs --user)
  --template NAME   the name of --allow-template instead of a VM; also for delete

options of set for a Linux guest:
  --key FILE              sign in with this private key; the password is then only for sudo
  --address HOST          IP address or host name, when tweezers does not find the guest
  --host-key FINGERPRINT  the key that the SSH server must show (SHA256:...), instead of a question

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
		case args[0] == "delete" && len(rest) == 2 && rest[0] == "--template":
			err = credentialDeleteTemplate(rest[1])
		case args[0] == "delete" && (len(rest) != 1 || strings.HasPrefix(rest[0], "--template")):
			err = usageError("delete needs exactly one VM, or --template and a name")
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

// setOptions is the command line of credential set.
type setOptions struct {
	vm, template, user, key, address, hostKey string
	fromStdin                                 bool
}

func setFlags() (*flag.FlagSet, *setOptions) {
	o := new(setOptions)
	fs := flag.NewFlagSet("credential set", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&o.user, "user", "", "")
	fs.StringVar(&o.template, "template", "", "")
	fs.StringVar(&o.key, "key", "", "")
	fs.StringVar(&o.address, "address", "", "")
	fs.StringVar(&o.hostKey, "host-key", "", "")
	fs.BoolVar(&o.fromStdin, "password-stdin", false, "")
	return fs, o
}

func parseSet(args []string) (*setOptions, error) {
	fs, o := setFlags()
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return o, err
	case err != nil:
		return o, usageError("an option is unknown or has no valid value")
	case o.template != "" && fs.NArg() != 0:
		return o, usageError("give either --template or a VM")
	case o.template != "" && !policy.IsTemplateName(o.template):
		return o, usageError("--template needs the name of a template, not its file")
	case o.template != "" && (o.address != "" || o.hostKey != ""):
		return o, usageError("--address and --host-key are not for templates: each VM has its own")
	case o.template == "" && fs.NArg() != 1:
		return o, usageError("set needs exactly one VM, after the options, or --template")
	case o.fromStdin && o.user == "":
		return o, usageError("--password-stdin needs --user")
	case o.hostKey != "" && !strings.HasPrefix(o.hostKey, "SHA256:"):
		return o, usageError("--host-key needs a fingerprint that starts with SHA256:")
	case strings.ContainsAny(o.address, " /\\@[]"):
		return o, usageError("--address needs an IP address or a host name, without a user name and a port")
	}
	empty := ""
	fs.Visit(func(f *flag.Flag) {
		if f.Value.String() == "" {
			empty = f.Name
		}
	})
	if empty != "" {
		return o, usageError("--" + empty + " needs a value")
	}
	o.vm = fs.Arg(0)
	return o, nil
}

func credentialSet(args []string, stderr io.Writer) error {
	o, err := parseSet(args)
	if err != nil {
		return err
	}
	console := term.IsTerminal(int(os.Stdin.Fd()))
	c := cred.Credential{User: o.user}
	if o.key != "" {
		if c.Key, err = readKey(o.key, stderr); err != nil {
			return err
		}
	}
	in := bufio.NewReader(os.Stdin)
	note := ""
	if o.template != "" {
		c.VMID, c.VMName = cred.TemplateID(o.template), o.template
	} else if note, err = chooseVM(o, &c, in, console, stderr); err != nil {
		return err
	}

	if c.User == "" {
		fmt.Fprint(stderr, "User name in the VM: ")
		line, err := in.ReadString('\n')
		if err != nil {
			return errors.New("no user name was entered")
		}
		c.User = strings.TrimSpace(line)
	}
	switch {
	case o.fromStdin:
		line, err := in.ReadString('\n')
		if err != nil && line == "" {
			return errors.New("standard input holds no password")
		}
		c.Password = strings.TrimRight(line, "\r\n")
	case o.key != "" && !console: // the key is enough
	default:
		prompt := "Password: "
		if o.key != "" {
			prompt = "Password for sudo (empty for none): "
		}
		if c.Password, err = readSecret(prompt, stderr); err != nil {
			return errors.New("the password cannot be read here; use a console, or --password-stdin")
		}
	}
	if err := cred.Set(c); err != nil {
		return err
	}
	if note != "" {
		fmt.Fprintln(stderr, note)
	}
	return nil
}

// chooseVM finds the VM of o and puts it into c, with the key of its SSH server. note is what to tell the user.
func chooseVM(o *setOptions, c *cred.Credential, in *bufio.Reader, console bool, stderr io.Writer) (note string, err error) {
	client, vm, err := findVM(o.vm)
	if err != nil {
		return "", err
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	res, err := client.Call(ctx, worker.Request{Op: "status", VM: vm.ID})
	if err != nil {
		return "", err
	}
	if res.Status == nil {
		return "", errors.New("the worker returned no VM state")
	}
	ask := func() (guest.HostKey, error) {
		return (&guest.Guests{Worker: client}).HostKey(ctx, vm, o.address)
	}
	confirm := func(fingerprint string) bool {
		if !console {
			return false
		}
		fmt.Fprintf(stderr, "The SSH server of the VM showed the key %s\nCompare it with the output of this command in the VM: ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub\nIs it the same key? [y/N] ", fingerprint)
		line, _ := in.ReadString('\n')
		return strings.EqualFold(strings.TrimSpace(line), "y")
	}
	hostKey, note, err := serverKey(*res.Status, o, ask, confirm)
	if err != nil {
		return "", err
	}
	c.VMID, c.VMName, c.SSH = vm.ID, vm.Name, cred.SSH{HostKey: hostKey, Address: o.address}
	return note, nil
}

func readSecret(prompt string, stderr io.Writer) (string, error) {
	fmt.Fprint(stderr, prompt)
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(stderr)
	return string(b), err
}

func readKey(path string, stderr io.Writer) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("the file of --key cannot be opened")
	}
	defer f.Close()
	text, err := io.ReadAll(io.LimitReader(f, 1<<16))
	if err != nil {
		return nil, errors.New("the file of --key cannot be read")
	}
	key, err := guest.ParseKey(text, nil)
	if !errors.Is(err, guest.ErrPassphrase) {
		return key, err
	}
	passphrase, err := readSecret("Passphrase of the private key: ", stderr)
	if err != nil {
		return nil, errors.New("the private key has a passphrase, which cannot be read here; use a console")
	}
	return guest.ParseKey(text, []byte(passphrase))
}

const againLater = "While the VM runs, repeat tweezers credential set."

// serverKey returns the key of the SSH server to store with the account, and what to tell the user. ask gets the key
// from the server and confirm lets the user compare its fingerprint.
func serverKey(s worker.Status, o *setOptions, ask func() (guest.HostKey, error), confirm func(string) bool) (key, note string, err error) {
	forLinux := o.key != "" || o.address != "" || o.hostKey != ""
	switch {
	case s.Kernel == "windows" && forLinux:
		return "", "", errors.New("--key, --address and --host-key are only for Linux guests")
	case s.Kernel == "windows":
		return "", "", nil
	case s.Kernel != "" && s.Kernel != "linux":
		return "", "", errors.New("this guest runs neither Windows nor Linux")
	case s.Kernel == "" && forLinux:
		return "", "", errors.New("--key, --address and --host-key need a VM that runs and has started Linux. Start it and try again")
	case s.Kernel == "":
		return "", "The account is stored. If the VM has a Linux guest, tweezers also needs the key of its SSH server. " + againLater, nil
	}
	k, err := ask()
	switch {
	case err != nil && o.hostKey != "":
		return "", "", err
	case err != nil:
		return "", "The account is stored without the key of the SSH server: " + err.Error() + ". Without the key, only a Hyper-V socket is used. " + againLater, nil
	case o.hostKey != "" && o.hostKey != k.Fingerprint:
		return "", "", fmt.Errorf("the SSH server showed another key than --host-key: %s. Nothing was stored", k.Fingerprint)
	case o.hostKey != "", k.Certain:
		return k.Key, "", nil
	case !confirm(k.Fingerprint):
		return "", "", fmt.Errorf("the key of the SSH server was not confirmed: %s. Nothing was stored. Compare it in the VM, and give it with --host-key", k.Fingerprint)
	}
	return k.Key, "", nil
}

// credentialDelete looks at the stored entries only, so that it also works after the VM was removed.
func credentialDelete(nameOrID string) error {
	list, err := cred.List()
	if err != nil {
		return err
	}
	var found []cred.Credential
	for _, c := range list {
		if !c.IsTemplate() && policy.Means(nameOrID, worker.VM{ID: c.VMID, Name: c.VMName}) {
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

func credentialDeleteTemplate(name string) error {
	if !policy.IsTemplateName(name) {
		return usageError("--template needs the name of a template, not its file")
	}
	err := cred.Delete(cred.TemplateID(name))
	if errors.Is(err, cred.ErrNotFound) {
		return errors.New("no account is stored for this template")
	}
	return err
}

func credentialList(stdout io.Writer) error {
	list, err := cred.List()
	if err != nil {
		return err
	}
	for _, c := range list {
		how := "password"
		if c.HasKey {
			how = "key"
		}
		fmt.Fprintln(stdout, strings.TrimRight(fmt.Sprintf("%s  %s  %s  %s  %s", c.VMID, c.VMName, c.User, how, c.Address), " "))
	}
	return nil
}

// findVM returns the VM and the client that found it, which the caller closes.
func findVM(nameOrID string) (_ *worker.Client, vm worker.VM, err error) {
	path, err := workerPath("")
	if err != nil {
		return nil, vm, err
	}
	client := worker.NewClient(path)
	defer func() {
		if err != nil {
			client.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := client.Call(ctx, worker.Request{Op: "list"})
	if err != nil {
		return nil, vm, err
	}
	vm, err = policy.Policy{AllowVMs: []string{nameOrID}}.Resolve(res.VMs, nameOrID)
	return client, vm, err
}
