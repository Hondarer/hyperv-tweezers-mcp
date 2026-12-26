package main

import (
	"bytes"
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
		{"--mcp --allow-power=start,bogus", 2, `tweezers: invalid value "start,bogus" for -allow-power: unknown action; use one or more of start,shutdown,restart,turn_off,`},
		{"--mcp --allow-power=", 2, `tweezers: invalid value "" for -allow-power: unknown action`},
		{"--mcp --allow-power=false", 2, `tweezers: invalid value "false" for -allow-power: unknown action`},
		{"--mcp --allow-power start", 2, `tweezers: unexpected argument "start"`},
		{"--mcp --allow-checkpoint=start", 2, `tweezers: invalid value "start" for -allow-checkpoint: unknown action; use one or more of list,create,apply,delete,`},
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
		{"credential", "delete", "lab", secret},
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
