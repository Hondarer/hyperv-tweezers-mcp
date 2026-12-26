package tools

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hondarer/hyperv-tweezers-mcp/internal/cred"
	"github.com/hondarer/hyperv-tweezers-mcp/internal/policy"
)

func TestDoctor(t *testing.T) {
	l, records := logged(t)
	f := &fake{}
	cs := connect(t, Deps{Worker: f, Policy: policy.Policy{AllowVMs: []string{labID, "missing"}}, Audit: l, HideDisabled: true,
		Accounts: func() ([]cred.Credential, error) { return []cred.Credential{{VMID: labID, User: "private user"}}, nil }})
	res, text := call(t, cs, "tweezers_doctor", nil)
	var out struct {
		Checks []map[string]string `json:"checks"`
	}
	if res.IsError || res.StructuredContent == nil || json.Unmarshal([]byte(text), &out) != nil || len(out.Checks) == 0 || strings.Contains(text, "prod") || strings.Contains(text, "private user") {
		t.Fatalf("doctor: %s", text)
	}
	for _, check := range out.Checks {
		if _, ok := check["fix"]; !ok || check["item"] == "" || check["status"] == "" || check["detail"] == "" {
			t.Errorf("check: %v", check)
		}
	}
	for _, want := range []string{"lab", "missing", "account stored", "yes", "writable"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	if got := records(); len(got) != 1 || got[0].Tool != "tweezers_doctor" {
		t.Errorf("records: %v", got)
	}
	n := len(f.calls)
	if res, text := call(t, cs, "tweezers_doctor", map[string]any{"vm": "private"}); !res.IsError || strings.Contains(text, "private") || len(f.calls) != n {
		t.Errorf("arguments: %s", text)
	}
	l.Close()
	if res, text := call(t, cs, "tweezers_doctor", nil); !res.IsError || len(f.calls) != n {
		t.Errorf("closed log: %s", text)
	}
}
