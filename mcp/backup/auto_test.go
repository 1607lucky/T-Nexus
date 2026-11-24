package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNormalizeTargetAndS3Prefix(t *testing.T) {
	if NormalizeTarget("S3") != TargetS3 {
		t.Fatal("s3")
	}
	if NormalizeTarget("") != TargetLocal {
		t.Fatal("local")
	}
	if got := NormalizeS3Prefix(" /backups/x "); got != "backups/x/" {
		t.Fatalf("prefix=%q", got)
	}
	if NormalizeS3Prefix("  ") != "" {
		t.Fatal("empty")
	}
}

func TestValidateTarget(t *testing.T) {
	dir := t.TempDir()
	if err := ValidateTarget(TargetSpec{Label: "prod", Target: TargetLocal, Dir: dir}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTarget(TargetSpec{Label: " ", Target: TargetLocal, Dir: dir}); err == nil {
		t.Fatal("empty label")
	}
	if err := ValidateTarget(TargetSpec{Label: "prod", Target: TargetLocal, Dir: filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("missing dir")
	}
	if err := ValidateTarget(TargetSpec{Label: "prod", Target: TargetS3, S3Alias: "obj", S3Prefix: "a/"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateTarget(TargetSpec{Label: "prod", Target: TargetS3, S3Alias: "", S3Prefix: "a/"}); err == nil {
		t.Fatal("need alias")
	}
}

func TestDueAndPruneLocal(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	if !Due("", 7, now) {
		t.Fatal("empty last should due")
	}
	recent := now.Add(-24 * time.Hour).Format(time.RFC3339)
	if Due(recent, 7, now) {
		t.Fatal("within interval")
	}
	old := now.Add(-8 * 24 * time.Hour).Format(time.RFC3339)
	if !Due(old, 7, now) {
		t.Fatal("past interval")
	}

	dir := t.TempDir()
	names := []string{
		AutoBackupPrefix + "a-20260101-010101.zip",
		AutoBackupPrefix + "a-20260102-010101.zip",
		AutoBackupPrefix + "a-20260103-010101.zip",
		"other.zip",
	}
	for i, n := range names {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		ts := time.Unix(int64(1000+i), 0)
		_ = os.Chtimes(p, ts, ts)
	}
	PruneLocal(dir, 2)
	left := ListLocal(dir)
	if len(left) != 2 {
		t.Fatalf("keep 2, got %d %+v", len(left), left)
	}
}

func TestKeysToPrune(t *testing.T) {
	keys := []string{"p/" + AutoBackupPrefix + "b.zip", "p/" + AutoBackupPrefix + "c.zip", "p/" + AutoBackupPrefix + "a.zip"}
	got := KeysToPrune(FilterAutoObjectKeys(keys), 2)
	if len(got) != 1 {
		t.Fatalf("prune=%v", got)
	}
}
