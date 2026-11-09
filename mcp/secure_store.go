package mcp

import (
	"fmt"
	"os"
	"strings"

	"TNexus/crypto"
)

// ensureSecureDEK 无主密码时惰性 InitVault 拿 DEK；已设主密码且锁定则返回 ErrLocked。
func ensureSecureDEK() error {
	if !crypto.IsLocked() {
		return nil
	}
	_ = crypto.InitVault()
	if crypto.IsLocked() {
		return crypto.ErrLocked
	}
	return nil
}

// readSecureFile 优先读加密文件；若无则回退旧明文（供迁移）。
// 主密码锁定时加密文件无法解密，返回错误（不静默当空）。
func readSecureFile(encName, legacyName string) ([]byte, error) {
	root, err := homeDir()
	if err != nil {
		return nil, err
	}
	encPath := join(root, encName)
	if b, err := os.ReadFile(encPath); err == nil && len(b) > 0 {
		if err := ensureSecureDEK(); err != nil {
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
	legacyPath := join(root, legacyName)
	b, err := os.ReadFile(legacyPath)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// writeSecureFile 加密落盘到 encName，成功后删除 legacy 明文。
func writeSecureFile(encName, legacyName string, plain []byte) error {
	if err := ensureSecureDEK(); err != nil {
		return err
	}
	root, err := homeDir()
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
	encPath := join(root, encName)
	if err := writeFileAtomic(encPath, []byte(enc), 0600); err != nil {
		return err
	}
	if legacyName != "" {
		_ = os.Remove(join(root, legacyName))
	}
	return nil
}

// migrateSecureFileIfNeeded 若仍只有明文、且凭据库可用，则加密迁移一次。
func migrateSecureFileIfNeeded(encName, legacyName string) {
	if crypto.IsLocked() || legacyName == "" {
		return
	}
	root, err := homeDir()
	if err != nil {
		return
	}
	encPath := join(root, encName)
	if _, err := os.Stat(encPath); err == nil {
		return
	}
	legacyPath := join(root, legacyName)
	b, err := os.ReadFile(legacyPath)
	if err != nil || len(b) == 0 {
		return
	}
	_ = writeSecureFile(encName, legacyName, b)
}
