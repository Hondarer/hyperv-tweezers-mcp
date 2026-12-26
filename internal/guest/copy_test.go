package guest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
)

const localSession = `
function New-PSSession { param($VMId,$Credential) 'local' }
function Remove-PSSession {}
function Invoke-Command { param($Session,$ArgumentList,$ScriptBlock) & $ScriptBlock @ArgumentList }
`

func localScript() string { return localSession + strings.TrimPrefix(copyScript, "\ufeff") }

var testAccount = cred.Credential{VMID: "00000000-0000-0000-0000-000000000001", User: "test", Password: "dummy"}

func TestCopyOutsideRoot(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(dir, "link"), outside).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
	path := filepath.Join(outside, "file")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, to := range []bool{true, false} {
		tr := Transfer{Folder: dir, Relative: "link/file", To: to, Overwrite: true, GuestPath: filepath.Join(dir, "guest")}
		if !to {
			tr.GuestPath = path
		}
		if _, err := tr.copy(t.Context(), testAccount, func(int) {}, localScript(), 30*time.Second); err == nil {
			t.Errorf("to=%t: followed the junction", to)
		}
	}
}

func TestCopyStalled(t *testing.T) {
	tr := Transfer{Folder: t.TempDir(), Relative: "file"}
	_, err := tr.copy(t.Context(), testAccount, func(int) {}, "$null = [Console]::ReadLine(); $null = [Console]::ReadLine()", 50*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "no copy progress") {
		t.Fatalf("stalled: %v", err)
	}
	if entries, err := os.ReadDir(tr.Folder); err != nil || len(entries) != 0 {
		t.Errorf("after timeout: %v, %v", entries, err)
	}
}

func TestCopyLostSession(t *testing.T) {
	dir := t.TempDir()
	tr := Transfer{Folder: dir, Relative: "source", GuestPath: filepath.Join(dir, "guest"), To: true}
	if err := os.WriteFile(filepath.Join(dir, tr.Relative), nil, 0600); err != nil {
		t.Fatal(err)
	}
	script := strings.Replace(localScript(), "[Console]::WriteLine($start)", "[Environment]::Exit(1)", 1)
	_, err := tr.copy(t.Context(), testAccount, func(int) {}, script, 30*time.Second)
	left, _ := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if len(left) != 1 || err == nil || !strings.Contains(err.Error(), left[0]) {
		t.Errorf("left %q, error %v", left, err)
	}
}

func TestTransfer(t *testing.T) {
	for _, to := range []bool{true, false} {
		for _, what := range []string{"copy", "empty", "overwrite", "exists", "race", "cancel", "limit", "growth", "hash"} {
			t.Run(fmt.Sprintf("to=%t/%s", to, what), func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				host := filepath.Join(dir, "host")
				path := filepath.Join(dir, "[日本語]'$.txt")
				src, dst := host, path
				if !to {
					src, dst = dst, src
				}
				data := bytes.Repeat([]byte{0, 255, 17}, chunk/3+10)
				if what == "empty" {
					data = nil
				}
				write := func(p string, b []byte) {
					if err := os.WriteFile(p, b, 0600); err != nil {
						t.Fatal(err)
					}
				}
				write(src, data)
				tr := Transfer{Folder: dir, Relative: "host", GuestPath: path, To: to, Limit: int64(len(data)), Overwrite: what == "overwrite"}
				original := []byte("original")
				script := localScript()
				switch what {
				case "overwrite", "exists":
					write(dst, original)
				case "limit":
					tr.Limit--
				case "hash":
					script = strings.ReplaceAll(script, "[BitConverter]::ToString($global:digest.Hash)", "'wrong'")
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				watch := func(p int) {
					if p == 0 || p == 100 {
						return
					}
					switch what {
					case "cancel":
						cancel()
					case "race":
						write(dst, original)
					case "growth":
						f, e := os.OpenFile(src, os.O_APPEND|os.O_WRONLY, 0600)
						if e != nil {
							t.Fatal(e)
						}
						_, e = f.Write(original)
						f.Close()
						if e != nil {
							t.Fatal(e)
						}
					}
				}
				r, err := tr.copy(ctx, testAccount, watch, script, 30*time.Second)
				got, e := os.ReadFile(dst)
				if what == "growth" && !to {
					what = "copy" // a log of the guest: what it held at the start arrives
				}
				switch what {
				case "copy", "overwrite", "empty":
					if err != nil || e != nil || !bytes.Equal(got, data) || r.Bytes != int64(len(data)) || r.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
						t.Errorf("copy = %+v, %v; read %d bytes, %v", r, err, len(got), e)
					}
				case "race", "exists":
					if err == nil || !bytes.Equal(got, original) {
						t.Errorf("destination was replaced: %v", err)
					}
				default:
					want := map[string]error{"cancel": context.Canceled, "limit": tooLarge, "growth": tooLarge, "hash": mismatch}[what]
					if !errors.Is(err, want) || !errors.Is(e, os.ErrNotExist) {
						t.Errorf("copy = %v, read = %v", err, e)
					}
				}
				entries, _ := os.ReadDir(dir)
				for _, entry := range entries {
					if strings.HasSuffix(entry.Name(), ".tmp") {
						t.Errorf("left %s", entry.Name())
					}
				}
			})
		}
	}
}

// The agent learns why the guest refused.
func TestCopyReason(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing", "file")
	for name, c := range map[string]struct {
		to           bool
		script, want string
	}{
		"to a missing folder": {true, localScript(), "the guest could not copy the file: "},
		"from a missing file": {false, localScript(), "the guest could not copy the file: "},
		"no session":          {true, strings.Replace(localScript(), "'local'", "throw '接続できません'", 1), "check the stored account and the guest: 接続できません"},
	} {
		tr := Transfer{Folder: dir, Relative: "file", GuestPath: missing, To: c.to, Overwrite: true}
		_, err := tr.copy(t.Context(), testAccount, func(int) {}, c.script, 30*time.Second)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "may remain") || strings.Contains(err.Error(), "Open") || name != "no session" && !strings.Contains(err.Error(), "missing") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestProbe(t *testing.T) {
	for _, tt := range []struct {
		body      string
		retry, ok bool
	}{
		{"'session'", false, true},
		{"Write-Error -ErrorId InvalidVMState -Message '停止' -ErrorAction Stop", true, false},
		{"throw [Net.Sockets.SocketException]::new(10061)", true, false},
		{"throw [Management.Automation.Remoting.PSRemotingDataStructureException]::new('dummy')", true, false},
		{"throw [Management.Automation.Remoting.PSDirectException]::new('dummy')", false, false},
		{"throw [UnauthorizedAccessException]::new('dummy')", false, false},
		{"throw 'dummy'", false, false},
	} {
		t.Run(tt.body, func(t *testing.T) {
			t.Parallel()
			retry, err := probe(t.Context(), testAccount, strings.Replace(localScript(), "'local'", tt.body, 1))
			if retry != tt.retry || (err == nil) != tt.ok || err != nil && strings.Contains(err.Error(), "dummy") {
				t.Errorf("retry=%t, err=%v", retry, err)
			}
		})
	}
}
