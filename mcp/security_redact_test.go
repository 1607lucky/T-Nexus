package mcp

import (
	"strings"
	"testing"

	"TNexus/crypto"
)

func TestApplyRedact(t *testing.T) {
	out := applyRedact("password=SuperSecretValue99", nil)
	if strings.Contains(out, "SuperSecretValue99") {
		t.Fatalf("password not redacted: %q", out)
	}
	if !strings.Contains(out, "[REDACTED:") {
		t.Fatalf("expected REDACTED marker: %q", out)
	}
	pem := "-----BEGIN RSA PRIVATE KEY-----\nABCDEF\n-----END RSA PRIVATE KEY-----"
	out = applyRedact(pem, nil)
	if strings.Contains(out, "ABCDEF") {
		t.Fatalf("pem not redacted: %q", out)
	}
}

func TestSanitizeAuditParams(t *testing.T) {
	s := sanitizeAuditParams(map[string]any{
		"server":  "web1",
		"content": "secret-body",
		"path":    "/tmp/a",
	})
	if strings.Contains(s, "secret-body") {
		t.Fatalf("content leaked: %s", s)
	}
	if !strings.Contains(s, "[REDACTED]") {
		t.Fatalf("expected redacted: %s", s)
	}
}

func TestCheckOutbound(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	_ = crypto.InitVault()
	s := New()
	st := s.GetSettings()
	st.OutboundAllowlistDisabled = false
	_ = s.UpdateSettings(st)
	ok, why, bad := s.checkOutbound("curl https://evil-not-in-list.example/x")
	if ok || why == "" || len(bad) == 0 {
		t.Fatalf("expected outbound escalate: ok=%v why=%q bad=%v", ok, why, bad)
	}
	ok, _, _ = s.checkOutbound("curl https://github.com/foo")
	if !ok {
		t.Fatal("github should be allowlisted")
	}
}
