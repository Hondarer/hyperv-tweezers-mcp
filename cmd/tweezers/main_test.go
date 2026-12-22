package main

import (
	"bytes"
	"strings"
	"testing"
)

// The cases do not reach Hyper-V or the stored accounts.
func TestCommandLine(t *testing.T) {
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
