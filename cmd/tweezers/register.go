package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
)

const registerSynopsis = `usage: tweezers register --agent AGENT [--name NAME] [options]
`

const registerAbout = `
Prints the command or the settings that register this tweezers.exe as an MCP server of an agent.
Nothing is run or written. The options are those of the server and are checked in the same way.

AGENT is one of:
  claude   a "claude mcp add" command for PowerShell
  codex    the [mcp_servers.NAME] table of ~/.codex/config.toml
  copilot  the mcpServers entry of mcp-config.json of GitHub Copilot CLI
  vscode   the servers entry of .vscode/mcp.json
  agy      the mcpServers entry of the MCP settings of Antigravity
  json     an object with only the command and its arguments

example:
  tweezers register --agent claude --allow-vm my-test-vm --allow-input

options:
`

var (
	registerAgents = []string{"claude", "codex", "copilot", "vscode", "agy", "json"}
	registerName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
)

func parseRegister(args []string) (o options, agent, name string, fs *flag.FlagSet, err error) {
	fs = flag.NewFlagSet("register", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&agent, "agent", "", "`agent` to print the registration for")
	fs.StringVar(&name, "name", "tweezers", "`name` of the server in the agent: letters, digits, _ and -")
	fs.BoolVar(&o.mcp, "mcp", false, "accepted and ignored; the registration always has it")
	o.addTo(fs)
	err = o.read(fs, args)
	switch {
	case err != nil:
	case fs.NArg() != 0:
		err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
	case agent == "":
		err = fmt.Errorf("--agent is required; use one of: %s", strings.Join(registerAgents, ", "))
	case !slices.Contains(registerAgents, agent):
		err = fmt.Errorf("unknown agent %q; use one of: %s", agent, strings.Join(registerAgents, ", "))
	case !registerName.MatchString(name):
		err = errors.New("the name may hold only letters, digits, _ and -, and starts with a letter or a digit")
	}
	return o, agent, name, fs, err
}

func registerMain(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && isHelp(args[0]) {
		args = []string{"--help"}
	}
	o, agent, name, fs, err := parseRegister(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, registerSynopsis, registerAbout)
		fs.SetOutput(stdout)
		fs.PrintDefaults()
		return 0
	}
	var exe, out string
	if err == nil {
		if exe, err = os.Executable(); err != nil {
			fmt.Fprintln(stderr, "tweezers:", err)
			return 1
		}
		var argv []string
		if argv, err = o.args(); err == nil {
			out, err = registration(agent, name, exe, argv)
		}
	}
	if err != nil {
		return failUsage(stderr, "tweezers register", registerSynopsis, err.Error())
	}
	fmt.Fprint(stdout, out)
	return 0
}

// args returns the command line that gives a server these options. Paths become absolute, because an agent
// starts the server in a folder of its own choice.
func (o options) args() ([]string, error) {
	argv := []string{"--mcp"}
	for _, vm := range o.policy.AllowVMs {
		argv = append(argv, "--allow-vm", vm)
	}
	for _, f := range []struct {
		name    string
		on      bool
		actions []string
	}{
		{"--allow-input", o.policy.AllowInput, nil},
		{"--allow-power", o.policy.AllowPower.All, o.policy.AllowPower.Of(policy.PowerActions)},
		{"--allow-checkpoint", o.policy.AllowCheckpoint.All, o.policy.AllowCheckpoint.Of(policy.CheckpointActions)},
		{"--allow-exec", o.policy.AllowExec, nil},
	} {
		if f.on {
			argv = append(argv, f.name)
		} else if len(f.actions) != 0 {
			argv = append(argv, f.name+"="+strings.Join(f.actions, ","))
		}
	}
	list := func(name string, values []string) {
		for _, v := range values {
			argv = append(argv, name, v)
		}
	}
	number := func(name string, n int, unit string) {
		if n != 0 {
			argv = append(argv, name, strconv.Itoa(n)+unit)
		}
	}
	list("--allow-copy-to", o.policy.CopyTo)
	list("--allow-copy-from", o.policy.CopyFrom)
	number("--copy-limit", o.policy.CopyLimitMB, "MB")
	list("--allow-iso", o.policy.ISO)
	number("--max-cpu", o.policy.MaxCPU, "")
	number("--max-memory", o.policy.MaxMemoryMB, "MB")
	list("--allow-switch", o.policy.Switches)
	if o.policy.AllowCreate {
		argv = append(argv, "--allow-create")
	}
	for _, t := range o.policy.Templates {
		argv = append(argv, "--allow-template", t.Name+"="+t.Path)
	}
	number("--max-vms", o.policy.MaxVMs, "")
	number("--max-disk", o.policy.MaxDiskMB, "MB")
	if o.policy.CreateDir != "" {
		argv = append(argv, "--create-dir", o.policy.CreateDir)
	}
	if o.hide {
		argv = append(argv, "--hide-disabled-tools")
	}
	for _, f := range []struct{ name, path string }{{"--audit-log", o.auditLog}, {"--worker", o.worker}} {
		if f.path == "" {
			continue
		}
		abs, err := filepath.Abs(f.path)
		if err != nil {
			return nil, err
		}
		argv = append(argv, f.name, abs)
	}
	return argv, nil
}

// registration returns the text that registers the command exe with args as the server name of agent.
func registration(agent, name, exe string, args []string) (string, error) {
	command, list := jsonString(exe), stringArray(args, jsonString)
	switch agent {
	case "claude":
		words := append([]string{"claude", "mcp", "add", name, "--", exe}, args...)
		for i, w := range words {
			// Windows PowerShell 5.1 does not pass these to a program unchanged, however they are quoted.
			if strings.Contains(w, `"`) || strings.Contains(w, " ") && strings.HasSuffix(w, `\`) {
				return "", errors.New(`PowerShell cannot pass a value with " or with a \ at the end; use the ID of the VM or the switch, or another folder`)
			}
			words[i] = quotePowerShell(w)
		}
		return strings.Join(words, " ") + "\n", nil
	case "codex":
		return fmt.Sprintf("[mcp_servers.%s]\ncommand = %s\nargs = %s\n", name, tomlString(exe), stringArray(args, tomlString)), nil
	case "copilot":
		return fmt.Sprintf("{\n  \"mcpServers\": {\n    %q: {\n      \"type\": \"local\",\n      \"command\": %s,\n      \"args\": %s,\n      \"tools\": [\"*\"]\n    }\n  }\n}\n", name, command, list), nil
	case "vscode":
		return fmt.Sprintf("{\n  \"servers\": {\n    %q: {\n      \"type\": \"stdio\",\n      \"command\": %s,\n      \"args\": %s\n    }\n  }\n}\n", name, command, list), nil
	case "agy":
		return fmt.Sprintf("{\n  \"mcpServers\": {\n    %q: {\n      \"command\": %s,\n      \"args\": %s\n    }\n  }\n}\n", name, command, list), nil
	case "json":
		return fmt.Sprintf("{\n  \"command\": %s,\n  \"args\": %s\n}\n", command, list), nil
	}
	return "", errors.New("unknown agent")
}

// plainWord matches a word that PowerShell does not treat specially.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_+=:./\\-]+$`)

func quotePowerShell(word string) string {
	if word == "--" {
		// PowerShell removes a bare -- when the command is a script, as claude.ps1 of npm is. Double quotes
		// keep it in cmd.exe too.
		return `"--"`
	}
	if plainWord.MatchString(word) {
		return word
	}
	// PowerShell ends a string at typographic single quotes too. Any of them is written twice.
	quoted := regexp.MustCompile("['\u2018\u2019\u201a\u201b]").ReplaceAllString(word, "$0$0")
	return "'" + quoted + "'"
}

func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string cannot fail
	return strings.TrimSuffix(b.String(), "\n")
}

// tomlString writes s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteRune('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	return `"` + b.String() + `"`
}

func stringArray(list []string, quote func(string) string) string {
	quoted := make([]string, len(list))
	for i, s := range list {
		quoted[i] = quote(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}
