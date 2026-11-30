package crypto

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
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

func TestMigrateKeyringFromFallback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "")
	// 用内存版钥匙串替代系统钥匙串，避免测试改动真实 Keychain
	keyring.MockInit()
	v := &vault{configHomeFunc: func() string { return dir }}
	if err := v.writeFallback(keyringWrappedDEK, "wrapped-value"); err != nil {
		t.Fatalf("写兜底文件失败: %v", err)
	}
	// 模拟历史遗留：主密码模式开启后明文 DEK 仍留在钥匙串里
	if err := keyring.Set(keyringService, keyringDEK, "stale-dek"); err != nil {
		t.Fatalf("预置钥匙串失败: %v", err)
	}
	if !v.migrateKeyringLocked(keyringWrappedDEK) {
		t.Fatal("钥匙串可用时应迁移成功")
	}
	if got, err := keyring.Get(keyringService, keyringWrappedDEK); err != nil || got != "wrapped-value" {
		t.Fatalf("迁移后钥匙串值不对: %q %v", got, err)
	}
	if _, err := os.Stat(v.fallbackPath()); !os.IsNotExist(err) {
		t.Fatal("迁移成功后兜底文件应被删除")
	}
	if _, err := keyring.Get(keyringService, keyringDEK); err == nil {
		t.Fatal("主密码模式下明文 DEK 不应残留")
	}
}

func TestMigrateKeyringSkippedWhenForced(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	keyring.MockInit()
	v := &vault{configHomeFunc: func() string { return dir }}
	if err := v.writeFallback(keyringWrappedDEK, "wrapped-value"); err != nil {
		t.Fatalf("写兜底文件失败: %v", err)
	}
	if v.migrateKeyringLocked(keyringWrappedDEK) {
		t.Fatal("强制文件模式不应迁移")
	}
	if _, err := os.Stat(v.fallbackPath()); err != nil {
		t.Fatal("强制文件模式应保底文件")
	}
}
