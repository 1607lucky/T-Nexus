package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"TNexus/crypto"
)

func TestSkillsEvaluateAndGet(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	k := newKnowledge()
	names := k.ListSkillNames()
	if len(names) < 3 {
		t.Fatalf("expected builtin skills, got %v", names)
	}
	hits := k.Evaluate("新机器第一次探测 system_info")
	if len(hits) == 0 {
		t.Fatal("expected skill hits")
	}
	body, err := k.GetSkill("server-first-contact")
	if err != nil || !strings.Contains(body, "list_servers") {
		t.Fatalf("get skill: %v %q", err, body)
	}
	// user override
	userDir := filepath.Join(dir, "mcp", "skills-user")
	_ = os.MkdirAll(userDir, 0700)
	_ = os.WriteFile(filepath.Join(userDir, "server-first-contact.md"), []byte("---\ndescription: user override\ntriggers: [探测]\n---\n# user\n"), 0600)
	body, err = k.GetSkill("server-first-contact")
	if err != nil || !strings.Contains(body, "user override") {
		t.Fatalf("user override failed: %v %q", err, body)
	}
}

func TestVaultSaveRevealSubst(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatal(err)
	}
	s := New()
	saved, err := s.SaveInstalledManual(SaveInstalledOpts{
		Server: "",
		Kind:   "credential",
		Label:  "demo-db",
		Field:  "password",
		Value:  "p@ss-测试",
	})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := saved["id"].(string)
	if id == "" {
		t.Fatal("empty id")
	}
	// 落盘无明文
	b, _ := os.ReadFile(filepath.Join(dir, "mcp", "vault.yaml"))
	if strings.Contains(string(b), "p@ss-测试") {
		t.Fatal("plaintext leaked to vault.yaml")
	}
	plain, err := s.vault.RevealField(id, "password")
	if err != nil || plain != "p@ss-测试" {
		t.Fatalf("reveal: %v %q", err, plain)
	}
	out, used, err := s.SubstituteVaultPlaceholders("pwd={{vault:" + id + ".password}}")
	if err != nil || out != "pwd=p@ss-测试" || len(used) != 1 {
		t.Fatalf("subst: out=%q used=%v err=%v", out, used, err)
	}
	red := forceRedactPlains(out, used)
	if strings.Contains(red, "p@ss") {
		t.Fatalf("redact failed: %q", red)
	}
}

func TestVaultSaveInstalledManualUpdate(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatal(err)
	}
	s := New()
	created, err := s.SaveInstalledManual(SaveInstalledOpts{
		Kind: "credential", Label: "demo", Field: "password", Value: "old-secret", Notes: "n1",
	})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := created["id"].(string)
	// 只改标签/备注，密文应保留
	if _, err := s.SaveInstalledManual(SaveInstalledOpts{
		ID: id, Kind: "token", Label: "demo-renamed", Field: "password", Value: "", Notes: "n2",
	}); err != nil {
		t.Fatal(err)
	}
	plain, err := s.vault.RevealField(id, "password")
	if err != nil || plain != "old-secret" {
		t.Fatalf("keep secret: %v %q", err, plain)
	}
	meta := s.ListInstalledPublic("")
	found := false
	for _, m := range meta {
		if m["id"] == id {
			found = true
			if m["label"] != "demo-renamed" || m["kind"] != "token" || m["notes"] != "n2" {
				t.Fatalf("meta not updated: %+v", m)
			}
		}
	}
	if !found {
		t.Fatal("missing item")
	}
	// 换密文，且合并时不丢其它字段
	if _, err := s.vault.Save(VaultItem{
		ID: id, Kind: "token", Label: "demo-renamed",
		Secrets: map[string]string{"token": "tok-1"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveInstalledManual(SaveInstalledOpts{
		ID: id, Kind: "token", Label: "demo-renamed", Field: "password", Value: "new-secret",
	}); err != nil {
		t.Fatal(err)
	}
	pw, _ := s.vault.RevealField(id, "password")
	tok, _ := s.vault.RevealField(id, "token")
	if pw != "new-secret" || tok != "tok-1" {
		t.Fatalf("merge failed password=%q token=%q", pw, tok)
	}
}
