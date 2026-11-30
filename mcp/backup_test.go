package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	_ = os.WriteFile(filepath.Join(dir, "mcp", webUsersFile), []byte("users: []\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "mcp", webConsoleFile), []byte("enabled: false\nhttpPort: 18767\n"), 0o600)
	zipPath := filepath.Join(dir, "backup.zip")
	if _, err := s.ExportConfigBackup(zipPath, false); err != nil {
		t.Fatal(err)
	}
	_ = s.DeleteServer("web1")
	_ = os.Remove(filepath.Join(dir, "mcp", webUsersFile))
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
	if _, err := os.Stat(filepath.Join(dir, "mcp", webUsersFile)); err != nil {
		t.Fatalf("web users should restore: %v", err)
	}
}

func TestRunAutoBackupPrune(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	_ = crypto.InitVault()

	s := New()
	st := s.GetSettings()
	st.AutoBackupEnabled = true
	st.BackupLabel = "test"
	st.AutoBackupTarget = autoBackupTargetLocal
	st.AutoBackupDir = filepath.Join(dir, "autos")
	st.AutoBackupKeep = 2
	_ = os.MkdirAll(st.AutoBackupDir, 0o700)
	_ = s.UpdateSettings(st)

	for i := 0; i < 3; i++ {
		if _, err := s.RunAutoBackup(true); err != nil {
			t.Fatal(err)
		}
		// 文件名精确到秒，需跨秒才不会互相覆盖
		time.Sleep(1100 * time.Millisecond)
	}
	list := s.ListAutoBackups()
	if len(list) != 2 {
		t.Fatalf("keep=2, got %d", len(list))
	}
}

func TestSanitizeBackupLabel(t *testing.T) {
	if _, err := SanitizeBackupLabel("  "); err == nil {
		t.Fatal("empty should fail")
	}
	got, err := SanitizeBackupLabel("  Prod/主站 01  ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "Prod-主站-01" {
		t.Fatalf("got %q", got)
	}
	name := ManualBackupFilename("prod")
	if !strings.HasPrefix(name, "t-nexus-backup-prod-") || !strings.HasSuffix(name, ".zip") {
		t.Fatalf("manual name: %s", name)
	}
	an := AutoBackupFilename("prod")
	if !strings.HasPrefix(an, "t-nexus-auto-prod-") || !strings.HasSuffix(an, ".zip") {
		t.Fatalf("auto name: %s", an)
	}
}

func TestNormalizeAutoBackupS3Prefix(t *testing.T) {
	if got := normalizeAutoBackupS3Prefix(" backups/tnexus "); got != "backups/tnexus/" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeAutoBackupS3Prefix("/a/b/"); got != "a/b/" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeAutoBackupS3Prefix(""); got != "" {
		t.Fatalf("empty should stay empty, got %q", got)
	}
}

func TestValidateAutoBackupTargetS3(t *testing.T) {
	err := validateAutoBackupTarget(Settings{AutoBackupTarget: "s3", BackupLabel: "x"})
	if err == nil {
		t.Fatal("expected alias/prefix required")
	}
	err = validateAutoBackupTarget(Settings{
		BackupLabel:        "prod",
		AutoBackupTarget:   "s3",
		AutoBackupS3Alias:  "oss",
		AutoBackupS3Prefix: "backups/",
	})
	if err != nil {
		t.Fatal(err)
	}
	err = validateAutoBackupTarget(Settings{
		AutoBackupTarget:   "s3",
		AutoBackupS3Alias:  "oss",
		AutoBackupS3Prefix: "backups/",
	})
	if err == nil {
		t.Fatal("label required")
	}
}

func TestImportBasicBackupOntoFreshMachine(t *testing.T) {
	dirA := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dirA)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dirA })
	if err := crypto.InitVault(); err != nil {
		t.Fatal(err)
	}
	sA := New()
	if err := sA.SaveServer(Server{
		Alias: "web1", Host: "10.0.0.1", User: "root", Port: 22,
		Password: "basic-secret", AIPolicy: PolicyApproval,
	}); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(dirA, "basic.zip")
	if _, err := sA.ExportConfigBackup(zipPath, false); err != nil {
		t.Fatal(err)
	}

	dirB := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dirB)
	crypto.SetConfigHomeFunc(func() string { return dirB })
	if err := crypto.InitVault(); err != nil {
		t.Fatal(err)
	}
	sB := New()
	if _, err := sB.ImportConfigBackup(zipPath); err != nil {
		t.Fatal(err)
	}
	st := crypto.GetStatus()
	if st.HasMasterPassword || !st.Unlocked {
		t.Fatalf("basic import should stay unlocked: %+v", st)
	}
	srv, err := sB.serverByAlias("web1")
	if err != nil {
		t.Fatal(err)
	}
	cred, err := srv.ToCred()
	if err != nil {
		t.Fatal(err)
	}
	if cred.Password != "basic-secret" {
		t.Fatalf("password: %q", cred.Password)
	}
}

func TestImportMasterBackupOntoBasicRequiresUnlock(t *testing.T) {
	crypto.SetKDFCostForTest(8, 1)
	dirA := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dirA)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dirA })
	if err := crypto.InitVault(); err != nil {
		t.Fatal(err)
	}
	sA := New()
	if err := sA.SaveServer(Server{
		Alias: "web1", Host: "10.0.0.1", User: "root", Port: 22,
		Password: "super-secret-pass", AIPolicy: PolicyApproval,
	}); err != nil {
		t.Fatal(err)
	}
	if err := crypto.SetMasterPassword("restore-pass", "restore-pass"); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(dirA, "portable.zip")
	if _, err := sA.ExportConfigBackup(zipPath, false); err != nil {
		t.Fatal(err)
	}

	dirB := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dirB)
	crypto.SetConfigHomeFunc(func() string { return dirB })
	if err := crypto.InitVault(); err != nil {
		t.Fatal(err)
	}
	stB := crypto.GetStatus()
	if stB.HasMasterPassword || !stB.Unlocked {
		t.Fatalf("machine B should start basic unlocked: %+v", stB)
	}
	sB := New()
	if _, err := sB.ImportConfigBackup(zipPath); err != nil {
		t.Fatal(err)
	}
	stAfter := crypto.GetStatus()
	if !stAfter.HasMasterPassword || stAfter.Unlocked {
		t.Fatalf("after import should lock with master: %+v", stAfter)
	}
	if err := crypto.Unlock("restore-pass"); err != nil {
		t.Fatal(err)
	}
	srv, err := sB.serverByAlias("web1")
	if err != nil {
		t.Fatal(err)
	}
	cred, err := srv.ToCred()
	if err != nil {
		t.Fatal(err)
	}
	if cred.Password != "super-secret-pass" {
		t.Fatalf("password after unlock: %q", cred.Password)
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
