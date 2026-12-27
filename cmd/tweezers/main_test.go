package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/session"
)

// The cases do not reach Hyper-V or the stored accounts.
func TestCommandLine(t *testing.T) {
	stdinIsTerminal = func() bool { return false }
	const general, credential, version = "usage: tweezers --mcp", "usage: tweezers credential set", "usage: tweezers version"
	for _, c := range []struct {
		args string
		code int
		want string // start of standard output for code 0, part of standard error otherwise
	}{
		{"help", 0, general},
		{"-h", 0, general},
		{"--help", 0, general},
		{"--mcp --help", 0, general},
		{"help credential", 0, credential},
		{"help version", 0, version},
		{"credential help", 0, credential},
		{"credential --help", 0, credential},
		{"credential set --help", 0, credential},
		{"credential set --user u --help", 0, credential},
		{"credential delete -h", 0, credential},
		{"credential list --help", 0, credential},
		{"version help", 0, version},
		{"help register", 0, "usage: tweezers register"},
		{"help call", 0, "usage: tweezers call"},
		{"call --help", 0, "usage: tweezers call"},
		{"call help", 0, "usage: tweezers call"},
		{"call vm_list --help", 0, "usage: tweezers call"},
		{"help tools", 0, "usage: tweezers tools"},
		{"tools -h", 0, "usage: tweezers tools"},
		{"help session", 0, "usage: tweezers session start"},
		{"help session stop", 0, "usage: tweezers session start"},
		{"session --help", 0, "usage: tweezers session start"},
		{"session start --help", 0, "usage: tweezers session start"},
		{"session list help", 0, "usage: tweezers session start"},
		{"register --help", 0, "usage: tweezers register"},
		{"register --agent claude --help", 0, "usage: tweezers register"},
		{"version --help", 0, version},
		{"version", 0, "dev"},
		{"--version", 0, "dev"},
		{"", 2, "tweezers: give --mcp to serve MCP, or a command"},
		{"bogus", 2, `tweezers: unknown command "bogus"`},
		{"help bogus", 2, `tweezers: unknown command "bogus"`},
		{"--bogus", 2, "tweezers: flag provided but not defined: -bogus"},
		{"--allow-vm lab", 2, "tweezers: --mcp is required"},
		{"--mcp lab", 2, `tweezers: unexpected argument "lab"`},
		{"--mcp --allow-vm", 2, "tweezers: flag needs an argument: -allow-vm"},
		{"--mcp --allow-power=start,bogus", 2, `tweezers: invalid value "start,bogus" for -allow-power: unknown action; use one or more of start,shutdown,restart,turn_off,save,pause,resume,`},
		{"--mcp --allow-power=", 2, `tweezers: invalid value "" for -allow-power: unknown action`},
		{"--mcp --allow-power=false", 2, `tweezers: invalid value "false" for -allow-power: unknown action`},
		{"--mcp --allow-power start", 2, `tweezers: unexpected argument "start"`},
		{"--mcp --allow-checkpoint=start", 2, `tweezers: invalid value "start" for -allow-checkpoint: unknown action; use one or more of list,create,apply,delete,`},
		{`--mcp --allow-copy-to work`, 2, "tweezers: invalid value \"work\" for flag -allow-copy-to: the folder must be an absolute path"},
		{`--mcp --allow-iso \\server\iso`, 2, "tweezers: invalid value"},
		{"--mcp --copy-limit 1.5GB", 2, `tweezers: invalid value "1.5GB" for flag -copy-limit: use a whole number with MB or GB`},
		{"--mcp --copy-limit 0MB", 2, "tweezers: invalid value"},
		{"--mcp --max-memory 4096", 2, "tweezers: invalid value"},
		{"--mcp --max-cpu 0", 2, `tweezers: invalid value "0" for flag -max-cpu: use a number of 1 or more`},
		{"--mcp --max-vms 2", 2, "tweezers: --allow-template, --max-vms, --max-disk and --create-dir need --allow-create"},
		{`--mcp --allow-template a=C:\a.vhdx`, 2, "tweezers: --allow-template, --max-vms, --max-disk and --create-dir need --allow-create"},
		{`--mcp --allow-create --allow-template a=C:\a.vhd`, 2, "tweezers: invalid value"},
		{`--mcp --allow-create --allow-template a=a.vhdx`, 2, "tweezers: invalid value"},
		{`--mcp --allow-create --allow-template a=C:\a:b.vhdx`, 2, "tweezers: invalid value"},
		{`--mcp --allow-create --allow-template a/b=C:\a.vhdx`, 2, "tweezers: invalid value"},
		{`--mcp --allow-create --allow-template C:\a.vhdx`, 2, "tweezers: invalid value"},
		{`--mcp --allow-create --allow-template a=C:\a.vhdx --allow-template A=C:\b.vhdx`, 2, "tweezers: invalid value"},
		{"--mcp --allow-create --max-vms 0", 2, "tweezers: invalid value"},
		{"--mcp --allow-create --max-disk 64", 2, "tweezers: invalid value"},
		{"--mcp --allow-create --max-disk 500MB", 2, "tweezers: invalid value"},
		{"--mcp --allow-create --create-dir vms", 2, "tweezers: invalid value"},
		{"doctor --max-vms 2", 2, "tweezers doctor: --allow-template"},
		{"register --agent json --max-vms 2", 2, "tweezers register: --allow-template"},
		{"session start --max-vms 2", 2, "tweezers session: --allow-template"},
		{"session start --allow-power=bogus", 2, "tweezers session: invalid value"},
		{"call", 2, "tweezers call: the name of the tool"},
		{"call vm_list --bogus", 2, "tweezers call: an option is unknown"},
		{"tools --bogus", 2, "tweezers tools: an option is unknown"},
		{"session", 2, "tweezers session: a command is required"},
		{"session bogus", 2, "tweezers session: unknown command"},
		{"session list --session a", 2, "tweezers session: flag provided but not defined"},
		{"session status --allow-vm a", 2, "tweezers session: flag provided but not defined"},
		{"session stop a", 2, "tweezers session: unexpected argument"},
		{"session start --mcp", 2, "tweezers session: flag provided but not defined"},
		{"session start --allow-vm a", 2, "tweezers session: a session is started by the user in a terminal"},
		{"version 1", 2, `tweezers version: unexpected argument "1"`},
		{"credential", 2, "tweezers credential: a command is required"},
		{"credential bogus", 2, "tweezers credential: unknown command"},
		{"credential set", 2, "tweezers credential: set needs exactly one VM"},
		{"credential set --password-stdin lab", 2, "tweezers credential: --password-stdin needs --user"},
		{"credential set --host-key MD5:00 lab", 2, "tweezers credential: --host-key needs a fingerprint"},
		{"credential set --address u@host lab", 2, "tweezers credential: --address needs an IP address or a host name"},
		{"credential set --key= lab", 2, "tweezers credential: --key needs a value"},
		{"credential set --template win lab", 2, "tweezers credential: give either --template or a VM"},
		{`credential set --template C:\win.vhdx`, 2, "tweezers credential: --template needs the name"},
		{"credential set --template win --address a", 2, "tweezers credential: --address and --host-key are not for templates"},
		{"credential set --template win --password-stdin", 2, "tweezers credential: --password-stdin needs --user"},
		{"credential delete --template", 2, "tweezers credential: delete needs exactly one VM"},
		{"credential delete --template a/b", 2, "tweezers credential: --template needs the name"},
		{"credential delete", 2, "tweezers credential: delete needs exactly one VM"},
		{"credential list lab", 2, "tweezers credential: list takes no arguments"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(strings.Fields(c.args), &stdout, &stderr)
		used, unused, ok := &stdout, &stderr, strings.HasPrefix(stdout.String(), c.want)
		if c.code != 0 {
			used, unused, ok = &stderr, &stdout, strings.HasPrefix(stderr.String(), c.want) && strings.Contains(stderr.String(), "\nusage: ")
		}
		if code != c.code || !ok || unused.Len() != 0 {
			t.Errorf("tweezers %s: exit code %d, output %q, other output %q", c.args, code, used, unused)
		}
	}
}

func TestUsageErrorsHideArguments(t *testing.T) {
	const secret = "Pa55word"
	for _, args := range [][]string{
		{"credential", secret},
		{"credential", "set", "lab", secret},
		{"credential", "set", "--password=" + secret, "lab"},
		{"credential", "set", "--password-stdin=" + secret, "lab"},
		{"credential", "set", "--user", "u", "-" + secret, "lab"},
		{"credential", "set", "--address", "u:" + secret + "@host", "lab"},
		{"credential", "set", "--host-key", secret, "lab"},
		{"credential", "delete", "lab", secret},
		{"credential", "delete", "--template", secret + "!"},
		{"credential", "set", "--template", secret, "lab"},
		{"credential", "set", "--template", secret + "!"},
		{"credential", "list", secret},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 || strings.Contains(stdout.String()+stderr.String(), secret) {
			t.Errorf("tweezers %q: exit code %d, %s%s", args, code, &stdout, &stderr)
		}
	}
}

func TestDescribe(t *testing.T) {
	for _, c := range []struct {
		state session.State
		want  []string
	}{
		{session.State{Name: "a"}, []string{`Session "a" is running`, "no VM can be used without --allow-vm", "view the screen\n", "audit log:  none"}},
		{session.State{AllowedVMs: []string{"x", "y"}, Permitted: policy.Policy{AllowInput: true, AllowExec: true, AllowPower: policy.Actions{Names: []string{"turn_off", "start"}}}.Permitted(), AuditLog: `C:\a.jsonl`, Elevated: true},
			[]string{"x, y\n"}},
		{session.State{Permitted: policy.Policy{CopyTo: []string{`C:\a`, `C:\b`}, MaxCPU: 4, MaxMemoryMB: 8192, Switches: []string{"lan"}}.Permitted()},
			[]string{"view the screen, up to 4 processors, up to 8192 MB of memory\n", "copy to VMs from: C:\\a, C:\\b\n", "switches: lan\n"}},
		{session.State{Permitted: policy.Policy{AllowCreate: true, Templates: []policy.Template{{Name: "win", Path: `C:\secret.vhdx`}}}.Permitted()},
			[]string{"only those that tweezers created\n", "view the screen, create and delete VMs (up to 4 at a time)\n", "templates: win\n"}},
		{session.State{AllowedVMs: []string{"x", "y"}, Permitted: policy.Policy{AllowInput: true, AllowExec: true, AllowPower: policy.Actions{Names: []string{"turn_off", "start"}}}.Permitted(), AuditLog: `C:\a.jsonl`, Elevated: true},
			[]string{"x, y\n", "view the screen, input, power (start, turn_off), exec\n", `C:\a.jsonl`, "without elevation"}},
	} {
		var b bytes.Buffer
		describe(&b, c.state)
		for _, want := range c.want {
			if !strings.Contains(b.String(), want) {
				t.Errorf("%q is missing:\n%s", want, &b)
			}
		}
		if !c.state.Elevated && strings.Contains(b.String(), "elevated") {
			t.Errorf("not elevated:\n%s", &b)
		}
	}
}

// A template or a folder that is missing is an error at the start, not at the first vm_create.
func TestMissingFilesToCreateFrom(t *testing.T) {
	dir := t.TempDir()
	template := filepath.Join(dir, "a.vhdx")
	if err := os.WriteFile(template, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--allow-template", "win=" + template, "--create-dir", filepath.Join(dir, "none")}, "--create-dir was not found"},
		{[]string{"--allow-template", "win=" + filepath.Join(dir, "none.vhdx"), "--create-dir", dir}, "template win was not found"},
		{[]string{"--allow-template", "win=" + template, "--create-dir", dir}, ""},
	} {
		o, _, err := parse(append([]string{"--mcp", "--allow-create", "--worker", os.Args[0]}, c.args...))
		if err != nil {
			t.Fatal(err)
		}
		_, closeAll, err := newServer(o)
		if closeAll != nil {
			closeAll()
		}
		if (err != nil) != (c.want != "") || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v", c.args, err)
		}
	}
}
