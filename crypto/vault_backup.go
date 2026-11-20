package crypto

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	// BackupVaultMetaName 配置备份 zip 内的凭据库元数据文件名
	BackupVaultMetaName = "vault_meta.yaml"
	// BackupVaultWrappedDEKName 主密码模式下 Wrapped DEK（仍需主密码解开）
	BackupVaultWrappedDEKName = "vault_wrapped_dek"
	// BackupVaultDEKName 基础模式下可迁移的 DEK（base64）；持有 zip 即等于持有全部凭据，须妥善保管
	BackupVaultDEKName = "vault_dek"
)

// ExportKeyMaterial 导出可随配置备份迁移的钥匙材料。
// 主密码模式：Wrapped DEK（导入后锁定，用主密码解锁）。
// 基础模式：附带可迁移 DEK（导入后直接可用；zip 需妥善保管）。
func ExportKeyMaterial() (metaYAML []byte, wrappedDEK, plainDEKB64 string, err error) {
	return globalVault.exportKeyMaterial()
}

func (v *vault) exportKeyMaterial() ([]byte, string, string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked || len(v.dek) != dekLen {
		return nil, "", "", ErrLocked
	}
	meta := metaFile{
		HasMasterPassword: v.hasMaster,
		IdleLockMinutes:   v.idleMinutes,
	}
	b, err := yaml.Marshal(meta)
	if err != nil {
		return nil, "", "", err
	}
	if v.hasMaster {
		wrapped, _, err := v.readKeyring(keyringWrappedDEK)
		if err != nil || strings.TrimSpace(wrapped) == "" {
			return nil, "", "", fmt.Errorf("无法读取主密码包装密钥")
		}
		return b, wrapped, "", nil
	}
	return b, "", base64.StdEncoding.EncodeToString(v.dek), nil
}

// ApplyImportedKeyMaterial 导入备份中的钥匙材料并重载内存状态。
// wrapped：主密码模式，写入后锁定。
// plainDEKB64：基础模式可迁移 DEK，写入后保持解锁。
func ApplyImportedKeyMaterial(metaYAML []byte, wrappedDEK, plainDEKB64 string) error {
	return globalVault.applyImportedKeyMaterial(metaYAML, wrappedDEK, plainDEKB64)
}

func (v *vault) applyImportedKeyMaterial(metaYAML []byte, wrappedDEK, plainDEKB64 string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = os.MkdirAll(v.home(), 0700)
	var meta metaFile
	if len(metaYAML) > 0 {
		_ = yaml.Unmarshal(metaYAML, &meta)
	}
	wrappedDEK = strings.TrimSpace(wrappedDEK)
	plainDEKB64 = strings.TrimSpace(plainDEKB64)

	if meta.HasMasterPassword || wrappedDEK != "" {
		if wrappedDEK == "" {
			return fmt.Errorf("备份为开主密码模式，但缺少钥匙材料，无法恢复凭据")
		}
		if err := v.writeKeyring(keyringWrappedDEK, wrappedDEK); err != nil {
			return fmt.Errorf("写入包装密钥失败: %w", err)
		}
		_ = v.deleteKeyring(keyringDEK)
		v.clearDEKLocked()
		v.hasMaster = true
		v.idleMinutes = meta.IdleLockMinutes
		v.failCount = 0
		v.lockedUntil = time.Time{}
		v.initErr = ""
		return v.saveMetaLocked()
	}

	if plainDEKB64 != "" {
		raw, err := base64.StdEncoding.DecodeString(plainDEKB64)
		if err != nil || len(raw) != dekLen {
			return fmt.Errorf("备份内凭据库钥匙无效")
		}
		if err := v.writeKeyring(keyringDEK, plainDEKB64); err != nil {
			return fmt.Errorf("写入凭据库钥匙失败: %w", err)
		}
		_ = v.deleteKeyring(keyringWrappedDEK)
		v.clearDEKLocked()
		v.dek = raw
		v.unlocked = true
		v.hasMaster = false
		v.idleMinutes = meta.IdleLockMinutes
		v.failCount = 0
		v.lockedUntil = time.Time{}
		v.lastActivity = time.Now()
		v.initErr = ""
		return v.saveMetaLocked()
	}

	// 旧备份无钥匙：不改本机凭据库（同机同 DEK 时凭据仍可用）
	return nil
}

// BackupHasVaultKey 备份 zip 是否带有可恢复的凭据库钥匙
func BackupHasVaultKey(wrappedDEK, plainDEKB64 string) bool {
	return strings.TrimSpace(wrappedDEK) != "" || strings.TrimSpace(plainDEKB64) != ""
}

// KeyMaterialPortable 备份是否带有可换机恢复的钥匙
func KeyMaterialPortable(metaYAML []byte, wrappedDEK, plainDEKB64 string) bool {
	hasMaster, _ := ParseBackupVaultMeta(metaYAML)
	if hasMaster {
		return strings.TrimSpace(wrappedDEK) != ""
	}
	return strings.TrimSpace(wrappedDEK) != "" || strings.TrimSpace(plainDEKB64) != ""
}

// ParseBackupVaultMeta 解析备份内 vault_meta.yaml
func ParseBackupVaultMeta(metaYAML []byte) (hasMaster bool, idleMinutes int) {
	var meta metaFile
	if len(metaYAML) == 0 {
		return false, 0
	}
	_ = yaml.Unmarshal(metaYAML, &meta)
	return meta.HasMasterPassword, meta.IdleLockMinutes
}
