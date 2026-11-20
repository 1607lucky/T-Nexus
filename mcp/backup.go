package mcp

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"TNexus/crypto"
	"TNexus/data"
)

// 备份只打包已加密落盘的配置文件，绝不解密、不导出明文密码。
// 不含 runtime / usage 等运行态，也不含应用更新回滚用的 .backup。
var backupIncludeFiles = []string{
	settingsFile,
	tokensFile,
	serversFile,
	databasesFile,
	s3File,
	pipelinesEncFile,
	pipelinesFile, // 兼容尚未迁移的旧明文
	pipelineGuardsEncFile,
	pipelineGuardsFile,
	pipelineRunsEncFile,
	vaultFile,
	sensitiveVaultFile,
	falsePositivesFile,
	"redaction.yaml",
	notificationsFile,
	webConsoleFile,
	webUsersFile,
	webPushFile,
	builtinAIFile,
	builtinAISessionsFile,
	builtinAISessionsLegacy,
}

var backupAllowedNames = map[string]bool{
	settingsFile:                     true,
	tokensFile:                       true,
	serversFile:                      true,
	databasesFile:                    true,
	s3File:                           true,
	pipelinesEncFile:                 true,
	pipelinesFile:                    true,
	pipelineGuardsEncFile:            true,
	pipelineGuardsFile:               true,
	pipelineRunsEncFile:              true,
	vaultFile:                        true,
	sensitiveVaultFile:               true,
	falsePositivesFile:               true,
	"redaction.yaml":                 true,
	notificationsFile:                true,
	webConsoleFile:                   true,
	webUsersFile:                     true,
	webPushFile:                      true,
	builtinAIFile:                    true,
	builtinAISessionsFile:            true,
	builtinAISessionsLegacy:          true,
	auditFile:                        true,
	"known_hosts.json":               true,
	"MANIFEST.txt":                   true,
	crypto.BackupVaultMetaName:       true,
	crypto.BackupVaultWrappedDEKName: true,
	crypto.BackupVaultDEKName:        true,
}

// ExportConfigBackup 将 mcp 配置目录中的加密 YAML 打成 zip（不含明文密码）。
// 主密码模式：附带 Wrapped DEK，导入后需主密码解锁。
// 基础模式：附带可迁移 DEK，导入后即可用（请妥善保管 zip）。
func (s *Service) ExportConfigBackup(destPath string, includeAudit bool) (string, error) {
	destPath = strings.TrimSpace(destPath)
	if destPath == "" {
		return "", fmt.Errorf("请指定备份路径")
	}
	if !strings.HasSuffix(strings.ToLower(destPath), ".zip") {
		destPath += ".zip"
	}
	root, err := homeDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0700); err != nil {
		return "", err
	}
	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()

	vaultMeta, wrappedDEK, plainDEK, err := crypto.ExportKeyMaterial()
	if err != nil {
		return "", fmt.Errorf("导出凭据库钥匙失败: %w", err)
	}
	if !crypto.KeyMaterialPortable(vaultMeta, wrappedDEK, plainDEK) {
		return "", fmt.Errorf("无法打包凭据库钥匙，请确认本机已解锁")
	}
	hasMaster, _ := crypto.ParseBackupVaultMeta(vaultMeta)
	mode := "basic"
	note := "keep this zip private; it can restore credentials without a master password"
	if hasMaster {
		mode = "master"
		note = "unlock with master password after import"
	}
	meta := fmt.Sprintf("product=T-Nexus\nexportedAt=%s\nvaultPortable=true\nvaultMode=%s\nnote=%s\n",
		time.Now().Format(time.RFC3339), mode, note)
	w, err := zw.Create("MANIFEST.txt")
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(w, meta); err != nil {
		return "", err
	}
	if err := zipAddBytes(zw, crypto.BackupVaultMetaName, vaultMeta); err != nil {
		return "", err
	}
	if strings.TrimSpace(wrappedDEK) != "" {
		if err := zipAddBytes(zw, crypto.BackupVaultWrappedDEKName, []byte(wrappedDEK)); err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(plainDEK) != "" {
		if err := zipAddBytes(zw, crypto.BackupVaultDEKName, []byte(plainDEK)); err != nil {
			return "", err
		}
	}

	for _, name := range backupIncludeFiles {
		src := join(root, name)
		if err := zipAddFile(zw, src, name); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	cfgRoot := filepath.Dir(root)
	if hk := filepath.Join(cfgRoot, "known_hosts.json"); fileExists(hk) {
		if err := zipAddFile(zw, hk, "known_hosts.json"); err != nil {
			data.AppLogf("[backup] 打包 known_hosts 失败: %v", err)
		}
	}
	if includeAudit {
		if err := zipAddFile(zw, join(root, auditFile), auditFile); err != nil && !os.IsNotExist(err) {
			data.AppLogf("[backup] 打包审计日志失败: %v", err)
		}
	}
	// 用户 skills
	skillsDir := join(root, userSkillsDir)
	_ = filepath.Walk(skillsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		return zipAddFile(zw, path, rel)
	})
	return destPath, nil
}

// ImportBackupResult 导入结果
type ImportBackupResult struct {
	PreImportBackup string `json:"preImportBackup"`
	// VaultKeyRestored 是否从备份恢复了凭据库钥匙（可换机）
	VaultKeyRestored bool `json:"vaultKeyRestored"`
	// NeedsUnlock 导入后需主密码解锁
	NeedsUnlock bool `json:"needsUnlock"`
	// Warning 非空时前端应提示（例如旧备份无钥匙）
	Warning string `json:"warning"`
}

// ImportConfigBackup 从加密配置 zip 恢复；先把当前 mcp 目录备份为 .pre-import-<ts>，再覆盖允许的文件。
func (s *Service) ImportConfigBackup(zipPath string) (ImportBackupResult, error) {
	var out ImportBackupResult
	zipPath = strings.TrimSpace(zipPath)
	if zipPath == "" {
		return out, fmt.Errorf("请选择备份 zip")
	}
	root, err := homeDir()
	if err != nil {
		return out, err
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return out, fmt.Errorf("无法打开备份: %w", err)
	}
	defer zr.Close()

	manifestOK := false
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if name == "MANIFEST.txt" {
			rc, err := f.Open()
			if err != nil {
				return out, err
			}
			b, _ := io.ReadAll(io.LimitReader(rc, 4096))
			_ = rc.Close()
			if strings.Contains(string(b), "product=T-Nexus") {
				manifestOK = true
			}
			break
		}
	}
	if !manifestOK {
		return out, fmt.Errorf("不是有效的 T-Nexus 配置备份（缺少 MANIFEST）")
	}

	cfgRoot := filepath.Dir(root)
	bakName := fmt.Sprintf("mcp.pre-import-%s", time.Now().Format("20060102-150405"))
	bakPath := filepath.Join(cfgRoot, bakName)
	if err := copyDir(root, bakPath); err != nil && !os.IsNotExist(err) {
		return out, fmt.Errorf("备份当前配置失败: %w", err)
	}

	if err := os.MkdirAll(root, 0700); err != nil {
		return out, err
	}
	var vaultMeta []byte
	var wrappedDEK string
	var plainDEK string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(f.Name)
		if strings.Contains(name, "..") {
			continue
		}
		base := filepath.Base(name)
		ok := backupAllowedNames[base] || backupAllowedNames[name] ||
			strings.HasPrefix(name, userSkillsDir+"/") || strings.HasPrefix(name, "skills-user/")
		if !ok {
			continue
		}
		if base == crypto.BackupVaultMetaName || name == crypto.BackupVaultMetaName {
			b, err := readZipFile(f)
			if err != nil {
				return out, fmt.Errorf("读取凭据库元数据失败: %w", err)
			}
			vaultMeta = b
			continue
		}
		if base == crypto.BackupVaultWrappedDEKName || name == crypto.BackupVaultWrappedDEKName {
			b, err := readZipFile(f)
			if err != nil {
				return out, fmt.Errorf("读取凭据库钥匙失败: %w", err)
			}
			wrappedDEK = string(b)
			continue
		}
		if base == crypto.BackupVaultDEKName || name == crypto.BackupVaultDEKName {
			b, err := readZipFile(f)
			if err != nil {
				return out, fmt.Errorf("读取凭据库钥匙失败: %w", err)
			}
			plainDEK = string(b)
			continue
		}
		dest := join(root, name)
		if base == "known_hosts.json" {
			dest = filepath.Join(cfgRoot, "known_hosts.json")
		}
		if err := unzipFile(f, dest); err != nil {
			return out, fmt.Errorf("恢复 %s 失败: %w", name, err)
		}
	}

	hasKey := crypto.BackupHasVaultKey(wrappedDEK, plainDEK)
	if err := crypto.ApplyImportedKeyMaterial(vaultMeta, wrappedDEK, plainDEK); err != nil {
		return out, err
	}
	s.ReloadConfigFromDisk()
	out.PreImportBackup = bakPath
	out.VaultKeyRestored = hasKey
	st := crypto.GetStatus()
	out.NeedsUnlock = st.HasMasterPassword && !st.Unlocked
	if !hasKey {
		out.Warning = "此备份未含凭据库钥匙（旧版导出）。配置已恢复，但密文仍绑在导出时的本机钥匙上——即使主密码相同也无法换钥匙解开。请在仍能正常使用凭据的原环境，用当前版本重新导出后再导入"
		data.AppLogf("[backup] %s", out.Warning)
	}
	return out, nil
}

func unzipFile(f *zip.File, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, rc)
	return err
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		return data.WriteFileAtomic(target, b, 0600)
	})
}

func zipAddFile(zw *zip.Writer, src, nameInZip string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return zipAddBytes(zw, nameInZip, b)
}

func zipAddBytes(zw *zip.Writer, nameInZip string, b []byte) error {
	w, err := zw.Create(filepath.ToSlash(nameInZip))
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, 1<<20))
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
