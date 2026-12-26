// Package guest runs scripts in guests and copies files: with PowerShell Direct, which needs no network, in Windows and
// with SSH in Linux.
package guest

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/job"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/vmlock"
)

//go:embed exec.ps1
var script string

// MaxOutput limits standard output and the errors, in characters each.
const MaxOutput = 50000

// Result is what a script left behind.
type Result struct {
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr,omitempty" jsonschema:"error records and standard error of programs"`
	Failed    bool   `json:"failed" jsonschema:"the script stopped early, for example with a terminating error"`
	ExitCode  *int   `json:"exit_code,omitempty" jsonschema:"exit code of exit, or else of the last program that the script ran"`
	Shell     string `json:"shell,omitempty" jsonschema:"what ran the script: powershell, bash or sh"`
	Truncated bool   `json:"truncated,omitempty" jsonschema:"the output was cut"`
}

// Run runs a script in the guest with the given account. Each call uses a new process and session.
// When ctx ends or the timeout is reached, the process is killed and the session closes with it.
// Calls for the same VM run one at a time. The timeout does not include the time that a call waits for others, which
// ends with a call of started.
func Run(ctx context.Context, c cred.Credential, text string, timeout time.Duration, started func()) (*Result, error) {
	// PowerShell Direct mixes up sessions that are opened at the same time: they fail with errors about the
	// credential, and so may the ones that follow.
	unlock, err := vmlock.Lock(ctx, vmlock.Exec, c.VMID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	started()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	in, err := json.Marshal(map[string]any{"vm": c.VMID, "user": c.User, "password": c.Password, "script": text, "limit": MaxOutput})
	if err != nil {
		return nil, err
	}
	// The file has a BOM, as Windows PowerShell scripts do; it is not part of the command.
	out, err := runPowerShell(ctx, strings.TrimPrefix(script, "\ufeff"), base64.StdEncoding.EncodeToString(in)+"\n")
	if err != nil {
		return nil, err
	}
	return decode(out)
}

func decode(out []byte) (*Result, error) {
	lines := strings.Fields(string(out))
	if len(lines) == 0 {
		return nil, errors.New("PowerShell returned no result")
	}
	data, err := base64.StdEncoding.DecodeString(lines[len(lines)-1])
	if err != nil {
		return nil, errors.New("PowerShell returned an unexpected result")
	}
	var r struct {
		Stdout, Stderr, Error string
		Failed, Truncated     bool
		ExitCode              *int
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, errors.New("PowerShell returned an unexpected result")
	}
	if r.Error != "" {
		return nil, fmt.Errorf("PowerShell Direct failed: %s", strings.TrimSpace(r.Error))
	}
	text := func(s string) string { return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n") }
	return &Result{Stdout: text(r.Stdout), Stderr: text(r.Stderr), Failed: r.Failed, ExitCode: r.ExitCode, Truncated: r.Truncated}, nil
}

func powerShell(script string) (*exec.Cmd, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	// The script is a fixed text and waits for standard input, which holds everything that varies.
	cmd := exec.Command(filepath.Join(system, `WindowsPowerShell\v1.0\powershell.exe`),
		"-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodeCommand(script))
	// PowerShell 7 leaves its own module path in the environment, which breaks Windows PowerShell.
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "PSMODULEPATH=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	return cmd, nil
}

func runPowerShell(ctx context.Context, script, stdin string) ([]byte, error) {
	cmd, err := powerShell(script)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	cmd.Stdin, cmd.Stdout = strings.NewReader(stdin), &out
	cmd.WaitDelay = 2 * time.Second
	j, err := job.Start(cmd)
	if err != nil {
		return nil, fmt.Errorf("start PowerShell: %w", err)
	}
	defer j.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return nil, fmt.Errorf("PowerShell ended without a result: %w", err)
		}
		return out.Bytes(), nil
	case <-ctx.Done():
		cmd.Process.Kill()
		<-done
		return nil, ctx.Err()
	}
}

// encodeCommand returns the form that -EncodedCommand expects: Base64 of UTF-16 little endian.
func encodeCommand(s string) string {
	var b []byte
	for _, u := range windows.StringToUTF16(s) {
		if u != 0 {
			b = append(b, byte(u), byte(u>>8))
		}
	}
	return base64.StdEncoding.EncodeToString(b)
}
