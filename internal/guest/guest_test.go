package guest

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
)

func TestRunReportsFailure(t *testing.T) {
	// Goes through the whole host side; no VM has this ID.
	_, err := Run(t.Context(), cred.Credential{VMID: "00000000-0000-0000-0000-000000000001", User: "u", Password: "s3cret 秘密"}, "1", 30*time.Second, func() {})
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
		{`exit $LASTEXITCODE`, "", "", false, code(0)},
		{`cmd /c exit 5; exit $null`, "", "", false, code(0)},
		{`exit (Get-Item C:\nope)`, "", "PathNotFound", false, code(0)},
		{`exit (1, 2)`, "", "", false, code(0)},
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

// Errors show the script and the positions of the caller, although "exit" was changed in it.
func TestErrorPosition(t *testing.T) {
	const fake = "function Invoke-Command { param([guid]$VMId, $Credential, $ArgumentList, $ScriptBlock)\n" +
		"Start-Job -ScriptBlock $ScriptBlock -ArgumentList $ArgumentList | Receive-Job -Wait -AutoRemoveJob }\n"
	const long = "$null = 'a line that is longer than the eighty characters after which PowerShell usually starts a new one'; "
	for _, tt := range []struct {
		script      string
		line, start int // of the error; 0 when it has no position in the script
		quoted      string
	}{
		{`if ($false) { exit 3 }; Get-Item C:\nope`, 1, 25, `Get-Item C:\nope`},
		{`Get-Item C:\nope; exit 3`, 1, 1, `Get-Item C:\nope`},
		{`exit (Get-Item C:\nope)`, 1, 7, `Get-Item C:\nope`},
		{`if ($false) { exit }; if ($false) { exit 1 }; throw "bad"`, 1, 47, `throw "bad"`},
		{"if ($false) { exit }\r\nif ($false) { exit 1 }; Get-Item C:\\nope\r\nexit 4", 2, 25, `Get-Item C:\nope`},
		{`function f { if ($false) { exit 1 }; Get-Item C:\nope }; f; exit 2`, 1, 38, `Get-Item C:\nope`},
		{`function f { Write-Error "bad" }; f; exit 3`, 1, 35, "f"},
		{`if ($false) { exit 3 }; Invoke-Expression 'Get-Item C:\nope'`, 1, 1, `Get-Item C:\nope`},
		{long + `Write-Error "bad"; exit 3`, 0, 0, ""},
		{"Write-Error \"bad\"\r\nif ($false) { exit }; exit 3", 0, 0, ""},
		{`Write-Error "bad"`, 0, 0, ""},
		{`if ($false) { "no exit" }; Get-Item C:\nope`, 1, 28, `Get-Item C:\nope`},
	} {
		t.Run(tt.script, func(t *testing.T) {
			t.Parallel()
			r, err := runWith(t, fake, tt.script)
			if err != nil {
				t.Fatal(err)
			}
			if r.Stderr == "" || strings.Contains(r.Stderr, "tweezersExit") || strings.Contains(r.Stderr, "[scriptblock]") {
				t.Errorf("errors: %s", r.Stderr)
			}
			if tt.line == 0 {
				if want := strings.ReplaceAll(tt.script, "\r\n", "\n") + " : bad\n    + CategoryInfo"; !strings.HasPrefix(r.Stderr, want) || !strings.Contains(r.Stderr, "+ FullyQualifiedErrorId") {
					t.Errorf("errors do not begin with the script: %s", r.Stderr)
				}
				return
			}
			line := strings.Split(tt.script, "\r\n")[tt.line-1]
			if strings.HasPrefix(tt.script, "if ($false) { exit 3 }; Invoke-") {
				line = tt.quoted // the text of Invoke-Expression is a script of its own
			}
			// The words before the numbers depend on the language of Windows.
			want := fmt.Sprintf(`:%d [^\n]*:%d\n\+ %s\n\+ {%d}%s\n`, tt.line, tt.start, regexp.QuoteMeta(line), tt.start, strings.Repeat("~", len(tt.quoted)))
			if !regexp.MustCompile(want).MatchString(r.Stderr) {
				t.Errorf("no match of %s in %s", want, r.Stderr)
			}
		})
	}
}

// The script of runWith keeps 1000 characters each of the output and of the errors.
func TestLimit(t *testing.T) {
	const fake = "function Invoke-Command { param([guid]$VMId, $Credential, $ArgumentList, $ScriptBlock)\n" +
		"Start-Job -ScriptBlock $ScriptBlock -ArgumentList $ArgumentList | Receive-Job -Wait -AutoRemoveJob }\n"
	for name, tt := range map[string]struct {
		script         string
		stdout, stderr int // at least
		truncated      bool
	}{
		"output at the limit":   {`'x' * 998; exit 3`, 998, 0, false}, // and a line ending
		"output over the limit": {`'x' * 999; exit 3`, 1000, 0, true},
		"many lines":            {`1..100000 | ForEach-Object { 'line' }; exit 3`, 0, 0, true},
		"error at the limit":    {`cmd /c "echo $('x' * 999)>&2"; exit 3`, 0, 0, false},
		"many errors":           {`1..3000 | ForEach-Object { Write-Error "bad $_" }; 'end'; exit 3`, 3, 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, err := runWith(t, fake, tt.script)
			if err != nil {
				t.Fatal(err)
			}
			out, errs := utf8.RuneCountInString(r.Stdout), utf8.RuneCountInString(r.Stderr)
			if r.Truncated != tt.truncated || r.Failed || r.ExitCode == nil || *r.ExitCode != 3 || out < tt.stdout || out > 1000 || errs < tt.stderr || errs > 1000 {
				t.Errorf("%d and %d characters, %+v", out, errs, r)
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
