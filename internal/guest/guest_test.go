package guest

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
)

func TestRunReportsFailure(t *testing.T) {
	// Goes through the whole host side; no VM has this ID.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	_, err := Run(ctx, cred.Credential{VMID: "00000000-0000-0000-0000-000000000001", User: "u", Password: "s3cret 秘密"}, "1")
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
