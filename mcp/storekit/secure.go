package storekit

import (
	"fmt"
	"os"
	"strings"

	"TNexus/crypto"
)

// EnsureDEK 无主密码时惰性 InitVault；已设主密码且锁定则返回 ErrLocked。
func EnsureDEK() error {
	if !crypto.IsLocked() {
		return nil
	}
	_ = crypto.InitVault()
	if crypto.IsLocked() {
		return crypto.ErrLocked
	}
	return nil
}

// ReadSecureFile 优先读加密文件；若无则回退旧明文（供迁移）。
func ReadSecureFile(encName, legacyName string) ([]byte, error) {
	root, err := HomeDir()
	if err != nil {
		return nil, err
	}
	encPath := Join(root, encName)
	if b, err := os.ReadFile(encPath); err == nil && len(b) > 0 {
		if err := EnsureDEK(); err != nil {
			return nil, err
		}
		plain, err := crypto.DecryptText(strings.TrimSpace(string(b)))
		if err != nil {
			return nil, fmt.Errorf("解密 %s 失败: %w", encName, err)
		}
		return []byte(plain), nil
	}
	if legacyName == "" {
		return nil, os.ErrNotExist
	}
	legacyPath := Join(root, legacyName)
	b, err := os.ReadFile(legacyPath)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// WriteSecureFile 加密落盘到 encName，成功后删除 legacy 明文。
func WriteSecureFile(encName, legacyName string, plain []byte) error {
	if err := EnsureDEK(); err != nil {
		return err
	}
	root, err := HomeDir()
	if err != nil {
		return err
	}
	enc, err := crypto.EncryptText(string(plain))
	if err != nil {
		return err
	}
	if enc == "" && len(plain) > 0 {
		return fmt.Errorf("加密结果为空")
	}
	encPath := Join(root, encName)
	if err := WriteFileAtomic(encPath, []byte(enc), 0600); err != nil {
		return err
	}
	if legacyName != "" {
		_ = os.Remove(Join(root, legacyName))
	}
	return nil
}

// MigrateSecureFileIfNeeded 若仍只有明文、且凭据库可用，则加密迁移一次。
func MigrateSecureFileIfNeeded(encName, legacyName string) {
	if crypto.IsLocked() || legacyName == "" {
		return
	}
	root, err := HomeDir()
	if err != nil {
		return
	}
	encPath := Join(root, encName)
	if _, err := os.Stat(encPath); err == nil {
		return
	}
	legacyPath := Join(root, legacyName)
	b, err := os.ReadFile(legacyPath)
	if err != nil || len(b) == 0 {
		return
	}
	_ = WriteSecureFile(encName, legacyName, b)
}
