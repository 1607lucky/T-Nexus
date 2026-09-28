package mcp

import (
	"errors"
	"strings"
	"testing"
)

func TestHumanizeSSHAuthError(t *testing.T) {
	err := humanizeSSHAuthError(errors.New("ssh: unable to authenticate, no supported methods remain"))
	if err == nil || !strings.Contains(err.Error(), "密码或密钥不正确") {
		t.Fatalf("got %v", err)
	}
	passthrough := humanizeSSHAuthError(errors.New("connection refused"))
	if passthrough.Error() != "connection refused" {
		t.Fatalf("passthrough failed: %v", passthrough)
	}
}

func TestSaveServerRenameAlias(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	s := New()
	if err := s.SaveServer(Server{Alias: "old", Host: "127.0.0.1", Port: 22, User: "u", AIPolicy: PolicyDisabled}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveServer(Server{Alias: "new", PreviousAlias: "old", Host: "127.0.0.1", Port: 22, User: "u", AIPolicy: PolicyDisabled}); err != nil {
		t.Fatal(err)
	}
	aliases := s.ListServerAliases()
	if len(aliases) != 1 || aliases[0] != "new" {
		t.Fatalf("aliases=%v", aliases)
	}
	if _, err := s.serverByAlias("old"); err == nil {
		t.Fatal("old alias should be gone")
	}
}
