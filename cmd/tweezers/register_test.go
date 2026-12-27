package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const printArgs = "TWEEZERS_TEST_PRINT_ARGS"

// TestMain lets the test executable stand in for the program of an agent and print its arguments.
func TestMain(m *testing.M) {
	if mode := os.Getenv(doctorWorker); mode != "" {
		runDoctorWorker(mode)
		return
	}
	if os.Getenv(printArgs) != "" {
		_ = json.NewEncoder(os.Stdout).Encode(os.Args[1:])
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestRegistration(t *testing.T) {
	const exe = `C:\Program Files\tw\tweezers.exe`
	args := []string{"--mcp", "--allow-vm", `it's "テスト" VM`, "--allow-input"}
	for agent, want := range map[string]string{
		"codex": `[mcp_servers.lab]
command = "C:\\Program Files\\tw\\tweezers.exe"
args = ["--mcp", "--allow-vm", "it's \"テスト\" VM", "--allow-input"]
`,
		"copilot": `{
  "mcpServers": {
    "lab": {
      "type": "local",
      "command": "C:\\Program Files\\tw\\tweezers.exe",
      "args": ["--mcp", "--allow-vm", "it's \"テスト\" VM", "--allow-input"],
      "tools": ["*"]
    }
  }
}
`,
		"vscode": `{
  "servers": {
    "lab": {
      "type": "stdio",
      "command": "C:\\Program Files\\tw\\tweezers.exe",
      "args": ["--mcp", "--allow-vm", "it's \"テスト\" VM", "--allow-input"]
    }
  }
}
`,
		"agy": `{
  "mcpServers": {
    "lab": {
      "command": "C:\\Program Files\\tw\\tweezers.exe",
      "args": ["--mcp", "--allow-vm", "it's \"テスト\" VM", "--allow-input"]
    }
  }
}
`,
		"json": `{
  "command": "C:\\Program Files\\tw\\tweezers.exe",
  "args": ["--mcp", "--allow-vm", "it's \"テスト\" VM", "--allow-input"]
}
`,
	} {
		got, err := registration(agent, "lab", exe, args)
		if err != nil || got != want {
			t.Errorf("%s: %v\n%s\nwant\n%s", agent, err, got, want)
		}
		if agent != "codex" && !json.Valid([]byte(got)) {
			t.Errorf("%s: not valid JSON", agent)
		}
	}
	if _, err := registration("claude", "lab", exe, args); err == nil {
		t.Error(`claude: a value with " was accepted`)
	}
	got, err := registration("claude", "lab", exe, []string{"--mcp", "--allow-vm", "My Test VM", "--allow-input"})
	if want := `claude mcp add lab "--" 'C:\Program Files\tw\tweezers.exe' --mcp --allow-vm 'My Test VM' --allow-input` + "\n"; err != nil || got != want {
		t.Errorf("claude: %v\n%s\nwant\n%s", err, got, want)
	}
}

// The printed command must reach the program unchanged through the PowerShell that the user has.
func TestRegistrationInPowerShell(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"--mcp", "--allow-power=start,shutdown", "--allow-vm", "My Test VM", "--allow-vm", "it's ‘a’ $env:X `n; (1,2) & | > @{} # テスト", "--allow-vm", "%PATH%"}
	line, err := registration("claude", "lab", `C:\Program Files\tw\tweezers.exe`, args)
	if err != nil {
		t.Fatal(err)
	}
	// claude is a program or, when npm installed it, a script that starts the program.
	dir := t.TempDir()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	shim := filepath.Join(dir, "claude.ps1")
	program, script := filepath.Join(dir, "program.ps1"), filepath.Join(dir, "script.ps1")
	for path, text := range map[string]string{
		shim:    "& " + quote(self) + " $args\nexit $LASTEXITCODE\n",
		program: "Set-Alias claude " + quote(self) + "\n" + line,
		script:  "Set-Alias claude " + quote(shim) + "\n" + line,
	} {
		if err := os.WriteFile(path, []byte("\ufeff"+text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want := append([]string{"mcp", "add", "lab", "--", `C:\Program Files\tw\tweezers.exe`}, args...)
	for _, shell := range []string{"powershell.exe", "pwsh.exe"} {
		path, err := exec.LookPath(shell)
		if err != nil {
			t.Logf("%s is not installed", shell)
			continue
		}
		for _, file := range []string{program, script} {
			cmd := exec.Command(path, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", file)
			cmd.Env = append(os.Environ(), printArgs+"=1")
			out, err := cmd.Output()
			if err != nil {
				t.Errorf("%s %s: %v", shell, filepath.Base(file), err)
				continue
			}
			var got []string
			if err := json.Unmarshal(out, &got); err != nil {
				t.Errorf("%s %s: %v: %q", shell, filepath.Base(file), err, out)
			} else if !slices.Equal(got, want) {
				t.Errorf("%s %s:\n  got  %q\n  want %q", shell, filepath.Base(file), got, want)
			}
		}
	}
}

// The registration permits what the options permit. An option without a value stays one, so that it also covers the
// actions that a later version adds.
func TestRegisterActions(t *testing.T) {
	for _, c := range []struct{ given, want string }{
		{"", ""},
		{"--allow-power", "--allow-power"},
		{"--allow-power=turn_off,start", "--allow-power=start,turn_off"},
		{"--allow-power=start --allow-power=start,shutdown", "--allow-power=start,shutdown"},
		{"--allow-power=start,shutdown,restart,turn_off,save,pause,resume", "--allow-power=start,shutdown,restart,turn_off,save,pause,resume"},
		{`--allow-switch lan --max-memory 8gb --max-cpu 4 --allow-iso C:\iso\ --copy-limit 500MB --allow-copy-from c:/in --allow-copy-to C:\a --allow-copy-to C:\b`,
			`--allow-copy-to C:\a --allow-copy-to C:\b --allow-copy-from c:\in --copy-limit 500MB --allow-iso C:\iso --max-cpu 4 --max-memory 8192MB --allow-switch lan`},
		{"--allow-power=start --allow-power", "--allow-power"},
		{"--allow-checkpoint=list,create --allow-power", "--allow-power --allow-checkpoint=list,create"},
		{`--create-dir c:/vms/ --max-disk 32gb --max-vms 2 --allow-template b=C:\b.vhdx --allow-template a=c:/x/../a.VHDX --allow-create`,
			`--allow-create --allow-template b=C:\b.vhdx --allow-template a=c:\a.VHDX --max-vms 2 --max-disk 32768MB --create-dir c:\vms`},
		{"--hide-disabled-tools --allow-exec", "--allow-exec --hide-disabled-tools"},
	} {
		o, _, err := parse(append([]string{"--mcp"}, strings.Fields(c.given)...))
		if err != nil {
			t.Errorf("%s: %v", c.given, err)
			continue
		}
		argv, err := o.args()
		if got := strings.Join(argv[1:], " "); err != nil || got != c.want {
			t.Errorf("%s: got %s, want %s", c.given, got, c.want)
		}
		if again, _, err := parse(argv); err != nil || !reflect.DeepEqual(again.policy, o.policy) && c.given != "--allow-power=start --allow-power" && !reflect.DeepEqual(again.policy.Permitted(), o.policy.Permitted()) {
			t.Errorf("%s: the registration permits %+v", c.given, again.policy.Permitted())
		}
	}
}

func TestRegisterCommand(t *testing.T) {
	register := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := run(append([]string{"register"}, args...), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	self, _ := os.Executable()
	log, _ := filepath.Abs("audit.jsonl")
	code, out, _ := register("--agent", "json", "--mcp", "--allow-exec", "--allow-vm", "a", "--audit-log", "audit.jsonl", "--allow-vm=b")
	var got struct {
		Command string
		Args    []string
	}
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil {
		t.Fatalf("exit code %d, %v: %s", code, err, out)
	}
	want := []string{"--mcp", "--allow-vm", "a", "--allow-vm", "b", "--allow-exec", "--audit-log", log}
	if got.Command != self || !slices.Equal(got.Args, want) {
		t.Errorf("got %+v, want %s %q", got, self, want)
	}
	// The registered options must start a server with the same settings.
	if o, _, err := parse(got.Args); err != nil || !slices.Equal(o.policy.AllowVMs, []string{"a", "b"}) || !o.policy.AllowExec || o.policy.AllowInput || o.auditLog != log {
		t.Errorf("parse: %+v, %v", o, err)
	}
	if code, out, _ := register("--agent", "vscode", "--allow-vm", "a"); code != 0 || !strings.Contains(out, `"tweezers": {`) {
		t.Errorf("default name: exit code %d, %s", code, out)
	}
	for _, args := range [][]string{
		{}, {"--allow-vm", "a"}, {"--agent", "bogus"}, {"--agent", "json", "--name", "a b"}, {"--agent", "json", "--name", "-a"},
		{"--agent", "json", "--allow-vm", ""}, {"--agent", "json", "--bogus"}, {"--agent", "json", "extra"}, {"--agent", "claude", "--allow-vm", `a"b`},
	} {
		if code, out, stderr := register(args...); code != 2 || out != "" || !strings.Contains(stderr, "\nusage: tweezers register") {
			t.Errorf("register %q: exit code %d, %q, %q", args, code, out, stderr)
		}
	}
}
