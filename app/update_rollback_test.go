package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRollbackUnstableUpdate(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	backup := filepath.Join(t.TempDir(), "T-Nexus.app.backup")
	if err := os.MkdirAll(backup, 0o755); err != nil {
		t.Fatalf("准备备份: %v", err)
	}

	MarkUpdatePending("1.0.0", "1.1.0", "/Applications/T-Nexus.app", backup)

	// 第一次启动：给一次确认机会，不回滚
	if p, _ := RollbackUnstableUpdate(); p != "" {
		t.Fatalf("首次启动不应回滚，实际 %s", p)
	}
	// 第二次启动仍 pending：说明新版本上次没活到确认时间，回滚
	p, from := RollbackUnstableUpdate()
	if p != backup || from != "1.0.0" {
		t.Fatalf("应回滚到 %s (from=1.0.0)，实际 %s (from=%s)", backup, p, from)
	}
	// 状态已清除，不会反复回滚
	if p, _ := RollbackUnstableUpdate(); p != "" {
		t.Fatalf("回滚后不应再次触发，实际 %s", p)
	}
}

func TestRollbackSkipsMissingBackup(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	MarkUpdatePending("1.0.0", "1.1.0", "/Applications/T-Nexus.app", filepath.Join(t.TempDir(), "missing.backup"))
	_, _ = RollbackUnstableUpdate() // attempts=1
	if p, _ := RollbackUnstableUpdate(); p != "" {
		t.Fatalf("备份不存在时不应回滚，实际 %s", p)
	}
	if st := readUpdateState(); st.Pending {
		t.Fatal("备份缺失后应清除 pending，避免死循环")
	}
}

func TestConfirmUpdateStableClearsBackup(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	backup := filepath.Join(t.TempDir(), "old.exe.old")
	if err := os.WriteFile(backup, []byte("old"), 0o600); err != nil {
		t.Fatalf("准备备份: %v", err)
	}
	MarkUpdatePending("1.0.0", "1.1.0", "/tmp/T-Nexus.exe", backup)
	ConfirmUpdateStable()
	if st := readUpdateState(); st.Pending {
		t.Fatal("确认后应清除 pending")
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatalf("确认后应删除回滚备份: %v", err)
	}
}

func TestAbortUpdatePending(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	MarkUpdatePending("1.0.0", "1.1.0", "/tmp/x", "/tmp/x.old")
	AbortUpdatePending()
	if st := readUpdateState(); st.Pending {
		t.Fatal("安装失败后应清除 pending")
	}
	if p, _ := RollbackUnstableUpdate(); p != "" {
		t.Fatalf("清除后不应回滚，实际 %s", p)
	}
}
