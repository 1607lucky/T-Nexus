package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"TNexus/crypto"
)

func TestExportConfigBackupNoPlaintext(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	_ = crypto.InitVault()

	s := New()
	_ = s.SaveServer(Server{
		Alias: "web1", Host: "10.0.0.1", User: "root", Port: 22,
		Password: "super-secret-pass", AIPolicy: PolicyApproval,
	})

	out := filepath.Join(dir, "backup.zip")
	path, err := s.ExportConfigBackup(out, false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "super-secret-pass") {
		t.Fatal("plaintext password leaked into zip")
	}
	if len(b) < 40 {
		t.Fatalf("zip too small: %d", len(b))
	}
}

func TestExportImportConfigBackupRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	_ = crypto.InitVault()

	s := New()
	_ = s.SaveServer(Server{
		Alias: "web1", Host: "10.0.0.1", User: "root", Port: 22,
		Password: "super-secret-pass", AIPolicy: PolicyApproval,
	})
	zipPath := filepath.Join(dir, "backup.zip")
	if _, err := s.ExportConfigBackup(zipPath, false); err != nil {
		t.Fatal(err)
	}
	_ = s.DeleteServer("web1")
	if len(s.ListServerAliases()) != 0 {
		t.Fatal("expected empty after delete")
	}
	if _, err := s.ImportConfigBackup(zipPath); err != nil {
		t.Fatal(err)
	}
	aliases := s.ListServerAliases()
	if len(aliases) != 1 || aliases[0] != "web1" {
		t.Fatalf("after import: %v", aliases)
	}
}

func TestTNEXUSAIModeEnvOverrides(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	t.Setenv("TNEXUS_AI_MODE", "emergency")
	crypto.SetConfigHomeFunc(func() string { return dir })
	_ = crypto.InitVault()
	s := New()
	st := s.GetSettings()
	st.AIMode = AIModeNormal
	st.EmergencyStop = false
	_ = s.UpdateSettings(st)
	ok, _, why := s.evaluateGlobalAI()
	if ok {
		t.Fatalf("env emergency should deny: %s", why)
	}
}
