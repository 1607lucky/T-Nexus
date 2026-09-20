package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVaultBasicEncryptRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	SetConfigHomeFunc(func() string { return dir })
	if err := InitVault(); err != nil {
		t.Fatal(err)
	}
	st := GetStatus()
	if !st.Unlocked || st.Mode != "basic" {
		t.Fatalf("status: %+v", st)
	}
	enc, err := EncryptText("hello-密文")
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecryptText(enc)
	if err != nil || got != "hello-密文" {
		t.Fatalf("got %q err %v", got, err)
	}
	// 遗留密钥仍可读
	legacyEnc, err := encryptWithKey("legacy", legacyKey)
	if err != nil {
		t.Fatal(err)
	}
	got, err = DecryptText(legacyEnc)
	if err != nil || got != "legacy" {
		t.Fatalf("legacy migrate: %q %v", got, err)
	}
	_ = os.WriteFile(filepath.Join(dir, "touch"), []byte("1"), 0600)
}

func TestVaultMasterPasswordLock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	SetConfigHomeFunc(func() string { return dir })
	if err := InitVault(); err != nil {
		t.Fatal(err)
	}
	if err := SetMasterPassword("pass-123", "pass-123"); err != nil {
		t.Fatal(err)
	}
	Lock()
	if !IsLocked() {
		t.Fatal("should be locked")
	}
	if _, err := EncryptText("x"); err == nil {
		t.Fatal("encrypt while locked should fail")
	}
	if err := Unlock("wrong"); err == nil {
		t.Fatal("wrong password should fail")
	}
	if err := Unlock("pass-123"); err != nil {
		t.Fatal(err)
	}
	if IsLocked() {
		t.Fatal("should be unlocked")
	}
}

func TestResetForgotMasterPassword(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	SetConfigHomeFunc(func() string { return dir })
	if err := InitVault(); err != nil {
		t.Fatal(err)
	}
	if err := SetMasterPassword("old-pass", "old-pass"); err != nil {
		t.Fatal(err)
	}
	Lock()
	if err := ResetForgotMasterPassword(); err != nil {
		t.Fatal(err)
	}
	st := GetStatus()
	if !st.Unlocked || st.HasMasterPassword || st.Mode != "basic" {
		t.Fatalf("after reset: %+v", st)
	}
	if _, err := EncryptText("new-secret"); err != nil {
		t.Fatal(err)
	}
}
