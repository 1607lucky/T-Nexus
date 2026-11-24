package sensitive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"TNexus/crypto"
)

func TestExpireDueClearsSecretsKeepsHash(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	_ = crypto.InitVault()

	v := &Vault{items: []SensitiveEntry{
		{
			ID:        "sv_old",
			Status:    SensitiveStatusActive,
			Hash:      "abc",
			Secrets:   map[string]string{"value": "enc"},
			ExpiresAt: time.Now().Add(-time.Hour).Format(time.RFC3339),
		},
		{
			ID:        "sv_new",
			Status:    SensitiveStatusActive,
			Hash:      "def",
			Secrets:   map[string]string{"value": "enc"},
			ExpiresAt: time.Now().Add(24 * time.Hour).Format(time.RFC3339),
		},
	}}
	n, err := v.ExpireDue(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expired count=%d want 1", n)
	}
	if v.items[0].Status != SensitiveStatusExpired || len(v.items[0].Secrets) != 0 || v.items[0].Hash != "abc" {
		t.Fatalf("old entry not expired correctly: %+v", v.items[0])
	}
	if v.items[1].Status != SensitiveStatusActive || len(v.items[1].Secrets) == 0 {
		t.Fatalf("new entry should stay active: %+v", v.items[1])
	}
	b, err := os.ReadFile(filepath.Join(dir, "mcp", VaultFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "sv_old") || !strings.Contains(string(b), "expired") {
		t.Fatalf("disk should persist expired entry: %s", b)
	}
}

func TestPurgeExpiredRemovesExpiredRows(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	_ = crypto.InitVault()

	now := time.Now()
	v := &Vault{items: []SensitiveEntry{
		{
			ID:        "sv_expired",
			Status:    SensitiveStatusExpired,
			Hash:      "abc",
			CreatedAt: now.Add(-48 * time.Hour).Format(time.RFC3339),
			ExpiresAt: now.Add(-24 * time.Hour).Format(time.RFC3339),
		},
		{
			ID:        "sv_due",
			Status:    SensitiveStatusActive,
			Hash:      "due",
			Secrets:   map[string]string{"value": "enc"},
			CreatedAt: now.Add(-2 * time.Hour).Format(time.RFC3339),
			ExpiresAt: now.Add(-time.Hour).Format(time.RFC3339),
		},
		{
			ID:        "sv_active",
			Status:    SensitiveStatusActive,
			Hash:      "ok",
			Secrets:   map[string]string{"value": "enc"},
			CreatedAt: now.Format(time.RFC3339),
			ExpiresAt: now.Add(24 * time.Hour).Format(time.RFC3339),
		},
		{
			ID:        "sv_fp",
			Status:    SensitiveStatusDiscarded,
			Hash:      "fp",
			CreatedAt: now.Add(-time.Hour).Format(time.RFC3339),
		},
	}}
	n, err := v.PurgeExpired(now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("purged=%d want 2 (expired + due)", n)
	}
	if len(v.items) != 2 {
		t.Fatalf("remain=%d want 2: %+v", len(v.items), v.items)
	}
	ids := map[string]bool{}
	for _, it := range v.items {
		ids[it.ID] = true
	}
	if !ids["sv_active"] || !ids["sv_fp"] || ids["sv_expired"] || ids["sv_due"] {
		t.Fatalf("unexpected remain ids=%v", ids)
	}
}

func TestListMetaActiveFirst(t *testing.T) {
	now := time.Now()
	v := &Vault{items: []SensitiveEntry{
		{ID: "sv_old_active", Status: SensitiveStatusActive, CreatedAt: now.Add(-2 * time.Hour).Format(time.RFC3339), ExpiresAt: now.Add(24 * time.Hour).Format(time.RFC3339)},
		{ID: "sv_expired", Status: SensitiveStatusExpired, CreatedAt: now.Add(-time.Hour).Format(time.RFC3339)},
		{ID: "sv_new_active", Status: SensitiveStatusActive, CreatedAt: now.Format(time.RFC3339), ExpiresAt: now.Add(24 * time.Hour).Format(time.RFC3339)},
		{ID: "sv_fp", Status: SensitiveStatusDiscarded, CreatedAt: now.Add(-30 * time.Minute).Format(time.RFC3339)},
	}}
	meta := v.ListMeta()
	if len(meta) != 4 {
		t.Fatalf("len=%d", len(meta))
	}
	if meta[0]["id"] != "sv_new_active" || meta[1]["id"] != "sv_old_active" {
		t.Fatalf("active order want new then old, got %v %v", meta[0]["id"], meta[1]["id"])
	}
	if meta[2]["status"] != SensitiveStatusExpired || meta[3]["status"] != SensitiveStatusDiscarded {
		t.Fatalf("tail status got %v %v", meta[2]["status"], meta[3]["status"])
	}
}

func TestCaptureDedupeAndFalsePositive(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	_ = crypto.InitVault()
	v := Load()
	a, err := v.Capture("SameSecretValue42", "password", "secret", "web1", 7)
	if err != nil {
		t.Fatal(err)
	}
	b, err := v.Capture("SameSecretValue42", "password", "secret", "", 7)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != b.ID {
		t.Fatalf("dedupe want same id, got %s vs %s", a.ID, b.ID)
	}
	if len(v.ListMeta()) != 1 {
		t.Fatalf("want 1 meta after dedupe, got %d", len(v.ListMeta()))
	}
	if err := v.Discard(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Capture("SameSecretValue42", "password", "secret", "web1", 7); err == nil {
		t.Fatal("expected false positive skip")
	}
	if n := len(v.ListMeta()); n != 1 {
		t.Fatalf("want discarded meta kept, got %d", n)
	}
}
