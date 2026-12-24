package guest

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
)

func TestRunReportsFailure(t *testing.T) {
	// Goes through the whole host side; no VM has this ID.
	_, err := Run(t.Context(), cred.Credential{VMID: "00000000-0000-0000-0000-000000000001", User: "u", Password: "s3cret 秘密"}, "1", 30*time.Second)
	if err == nil || !strings.HasPrefix(err.Error(), "PowerShell Direct failed: ") || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("err = %v", err)
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	start := time.Now()
	_, err := runPowerShell(ctx, "Start-Sleep 60", "")
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 20*time.Second {
		t.Errorf("err = %v after %s", err, time.Since(start))
	}
}

// Scripts run in another process on the host instead of a guest: a job uses the same remoting.
func TestScript(t *testing.T) {
	const fake = "function Invoke-Command { param([guid]$VMId, $Credential, $ArgumentList, $ScriptBlock)\n" +
		"Start-Job -ScriptBlock $ScriptBlock -ArgumentList $ArgumentList | Receive-Job -Wait -AutoRemoveJob }\n"
	code := func(n int) *int { return &n }
	for _, tt := range []struct {
		script, stdout, stderr string // stderr is a part of it
		failed                 bool
		code                   *int
	}{
		{`"日本語"; [pscustomobject]@{a = 1; b = 2}`, "日本語\n\na b\n- -\n1 2", "", false, nil},
		{`"a"; cmd /c exit 5`, "a", "", false, code(5)},
		{`cmd /c exit 5; "a"; "b"; exit 3; "never"`, "a\nb", "", false, code(3)},
		{`cmd /c exit 5; exit $LASTEXITCODE`, "", "", false, code(5)},
		{`cmd /c exit 5; exit`, "", "", false, code(0)},
		{`function f { "f"; if ($true) { exit (2 + 2) } }; f; exit 1`, "f", "", false, code(4)},
		{`exit -1 # exit 7`, "", "", false, code(-1)},
		{`exit $(exit 6)`, "", "", false, code(6)},
		{`exit "text"`, "", "", false, code(0)},
		{`"a"; Invoke-Expression 'exit 3'; "never"`, "a", "exit code is not known", true, nil},
		{`"a"; Write-Error "bad"; "b"`, "a\nb", "bad", false, nil},
		{`"a"; throw "bad"`, "a", "bad", true, nil},
		{`"a`, "", "ParseException", true, nil},
	} {
		t.Run(tt.script, func(t *testing.T) {
			t.Parallel()
			r, err := runWith(t, fake, tt.script)
			if err != nil {
				t.Fatal(err)
			}
			codes := func(p *int) string {
				if p == nil {
					return "none"
				}
				return strconv.Itoa(*p)
			}
			if strings.TrimSpace(r.Stdout) != tt.stdout || !strings.Contains(r.Stderr, tt.stderr) || (tt.stderr == "") != (r.Stderr == "") || r.Failed != tt.failed || codes(r.ExitCode) != codes(tt.code) {
				t.Errorf("got %+v, exit code %s", r, codes(r.ExitCode))
			}
		})
	}
}

// A script can end the PowerShell process of the guest. The jobs of TestScript cannot stand in for that:
// Windows PowerShell sometimes misses that the process of a job is gone, and the job stays "Running".
func TestLostResult(t *testing.T) {
	for name, fake := range map[string]string{
		"nothing": "function Invoke-Command { }\n",
		"error":   "function Invoke-Command { throw 'the session ended' }\n",
	} {
		if r, err := runWith(t, fake, "1"); err == nil || !strings.HasPrefix(err.Error(), "PowerShell Direct failed: ") {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
}

// runWith runs the script of the host side with a function in place of Invoke-Command.
func runWith(t *testing.T, fake, text string) (*Result, error) {
	in, _ := json.Marshal(map[string]any{"vm": "00000000-0000-0000-0000-000000000001", "user": "u", "password": "p", "script": text, "limit": 1000})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
	defer cancel()
	out, err := runPowerShell(ctx, fake+strings.TrimPrefix(script, "\ufeff"), base64.StdEncoding.EncodeToString(in)+"\n")
	if err != nil {
		t.Fatal(err)
	}
	return decode(out)
}

const lockEnv = "TWEEZERS_TEST_LOCK"

// TestMain lets this program hold the lock of a VM as another process.
func TestMain(m *testing.M) {
	if id := os.Getenv(lockEnv); id != "" {
		if _, err := lock(context.Background(), id); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("locked")
		time.Sleep(time.Minute) // until it is killed
	}
	os.Exit(m.Run())
}

func TestLock(t *testing.T) {
	const id = "00000000-0000-0000-0000-00000000AAAA"
	var running, most atomic.Int32
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			unlock, err := lock(t.Context(), id)
			if err != nil {
				t.Error(err)
				return
			}
			defer unlock()
			if n := running.Add(1); n > most.Load() {
				most.Store(n)
			}
			time.Sleep(20 * time.Millisecond)
			running.Add(-1)
		})
	}
	wg.Wait()
	if most.Load() != 1 {
		t.Errorf("%d calls ran at the same time", most.Load())
	}

	other := exec.Command(os.Args[0])
	other.Env = append(os.Environ(), lockEnv+"="+strings.ToLower(id))
	out, err := other.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	defer other.Process.Kill()
	if line, _ := bufio.NewReader(out).ReadString('\n'); line != "locked\n" {
		t.Fatalf("the other process: %q", line)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := lock(ctx, id); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v while another process holds the lock", err)
	}
	if unlock, err := lock(t.Context(), "other-vm"); err != nil {
		t.Errorf("another VM: %v", err)
	} else {
		unlock()
	}
	other.Process.Kill()
	other.Wait()
	ctx, cancel = context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	unlock, err := lock(ctx, id)
	if err != nil {
		t.Fatalf("after the other process was killed: %v", err)
	}
	unlock()
}

func TestDecode(t *testing.T) {
	enc := func(s string) []byte {
		return []byte("noise\r\n" + base64.StdEncoding.EncodeToString([]byte(s)) + "\r\n")
	}
	r, err := decode(enc(`{"stdout":"あ\r\nb\r\n","stderr":"","failed":false,"exitCode":3,"truncated":true}`))
	if err != nil || r.Stdout != "あ\nb" || r.ExitCode == nil || *r.ExitCode != 3 || !r.Truncated {
		t.Errorf("decode = %+v, %v", r, err)
	}
	if _, err := decode(enc(`{"error":"denied"}`)); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Errorf("err = %v", err)
	}
	for _, bad := range []string{"", "???", "YWJj"} {
		if _, err := decode([]byte(bad)); err == nil {
			t.Errorf("decode(%q) succeeded", bad)
		}
	}
}
