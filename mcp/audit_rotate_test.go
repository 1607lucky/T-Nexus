package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuditRotateAndPrune(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	root, err := homeDir()
	if err != nil {
		t.Fatalf("homeDir: %v", err)
	}
	line := `{"time":"2026-10-25T00:00:00+08:00","source":"test","tool":"x"}` + "\n"
	big := strings.Repeat(line, auditRotateBytes/len(line)+2)
	if err := os.WriteFile(join(root, auditFile), []byte(big), 0o600); err != nil {
		t.Fatalf("写入主文件: %v", err)
	}

	a := newAuditLog()
	a.mu.Lock()
	a.rotateLocked(root)
	a.mu.Unlock()

	if _, err := os.Stat(join(root, auditFile)); !os.IsNotExist(err) {
		t.Fatal("超过阈值的主文件应被归档")
	}
	matches, _ := filepath.Glob(join(root, "audit-*.jsonl"))
	if len(matches) != 1 {
		t.Fatalf("应有 1 个归档，实际 %d", len(matches))
	}

	// 造多余归档：保留数量应被裁剪到 auditArchiveKeep
	for i := 0; i < auditArchiveKeep+3; i++ {
		p := join(root, fmt.Sprintf("audit-2026010%d-000000.jsonl", i%10))
		if err := os.WriteFile(p, []byte(line), 0o600); err != nil {
			t.Fatalf("造归档: %v", err)
		}
		old := time.Now().Add(-time.Duration(i+1) * time.Hour)
		_ = os.Chtimes(p, old, old)
	}
	if removed := a.PruneArchives(0); removed == 0 {
		t.Fatal("应删除超出保留数量的归档")
	}
	matches, _ = filepath.Glob(join(root, "audit-*.jsonl"))
	if len(matches) > auditArchiveKeep {
		t.Fatalf("归档应裁剪到 %d，实际 %d", auditArchiveKeep, len(matches))
	}
}

func TestAuditMaintainKeepsRecentEntries(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	root, err := homeDir()
	if err != nil {
		t.Fatalf("homeDir: %v", err)
	}
	fresh := `{"time":"` + time.Now().Format(time.RFC3339) + `","source":"test","tool":"fresh"}` + "\n"
	stale := `{"time":"2020-01-01T00:00:00+08:00","source":"test","tool":"stale"}` + "\n"
	if err := os.WriteFile(join(root, auditFile), []byte(stale+fresh), 0o600); err != nil {
		t.Fatalf("写入主文件: %v", err)
	}
	a := newAuditLog()
	purged, _ := a.Maintain(30)
	if purged != 1 {
		t.Fatalf("应清理 1 条过期记录，实际 %d", purged)
	}
	left := a.Query(10)
	if len(left) != 1 || left[0].Tool != "fresh" {
		t.Fatalf("只应保留 fresh，实际 %+v", left)
	}
}
