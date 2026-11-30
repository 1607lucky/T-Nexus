package backup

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
	"TNexus/mcp/storekit"
)

// Result 导入结果
type Result struct {
	PreImportBackup  string `json:"preImportBackup"`
	VaultKeyRestored bool   `json:"vaultKeyRestored"`
	NeedsUnlock      bool   `json:"needsUnlock"`
	Warning          string `json:"warning"`
}

// Host 导入后刷新运行时（由 mcp.Service 实现）
type Host interface {
	ReloadConfigFromDisk()
}

// Spec 打包/恢复范围
type Spec struct {
	Include   []string
	Allowed   map[string]bool
	SkillsDir string
	AuditFile string
}

// Export 将 mcp 配置目录中的加密 YAML 打成 zip（不含明文密码）。
func Export(destPath string, includeAudit bool, spec Spec) (string, error) {
	destPath = strings.TrimSpace(destPath)
	if destPath == "" {
		return "", fmt.Errorf("请指定备份路径")
	}
	if !strings.HasSuffix(strings.ToLower(destPath), ".zip") {
		destPath += ".zip"
	}
	root, err := storekit.HomeDir()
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
	if err := ZipAddBytes(zw, crypto.BackupVaultMetaName, vaultMeta); err != nil {
		return "", err
	}
	if strings.TrimSpace(wrappedDEK) != "" {
		if err := ZipAddBytes(zw, crypto.BackupVaultWrappedDEKName, []byte(wrappedDEK)); err != nil {
			return "", err
		}
	}
	if strings.TrimSpace(plainDEK) != "" {
		if err := ZipAddBytes(zw, crypto.BackupVaultDEKName, []byte(plainDEK)); err != nil {
			return "", err
		}
	}

	for _, name := range spec.Include {
		src := storekit.Join(root, name)
		if err := ZipAddFile(zw, src, name); err != nil && !os.IsNotExist(err) {
			return "", err
		}
	}
	cfgRoot := filepath.Dir(root)
	if hk := filepath.Join(cfgRoot, "known_hosts.json"); FileExists(hk) {
		if err := ZipAddFile(zw, hk, "known_hosts.json"); err != nil {
			data.AppLogf("[backup] 打包 known_hosts 失败: %v", err)
		}
	}
	if includeAudit && spec.AuditFile != "" {
		if err := ZipAddFile(zw, storekit.Join(root, spec.AuditFile), spec.AuditFile); err != nil && !os.IsNotExist(err) {
			data.AppLogf("[backup] 打包审计日志失败: %v", err)
		}
	}
	skillsDir := storekit.Join(root, spec.SkillsDir)
	_ = filepath.Walk(skillsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		return ZipAddFile(zw, path, rel)
	})
	return destPath, nil
}

// Import 从加密配置 zip 恢复。
func Import(zipPath string, spec Spec, host Host) (Result, error) {
	var out Result
	zipPath = strings.TrimSpace(zipPath)
	if zipPath == "" {
		return out, fmt.Errorf("请选择备份 zip")
	}
	root, err := storekit.HomeDir()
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
	if err := CopyDir(root, bakPath); err != nil && !os.IsNotExist(err) {
		return out, fmt.Errorf("备份当前配置失败: %w", err)
	}

	if err := os.MkdirAll(root, 0700); err != nil {
		return out, err
	}
	var vaultMeta []byte
	var wrappedDEK string
	var plainDEK string
	skillsDir := spec.SkillsDir
	if skillsDir == "" {
		skillsDir = "skills-user"
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(f.Name)
		if strings.Contains(name, "..") {
			continue
		}
		base := filepath.Base(name)
		ok := spec.Allowed[base] || spec.Allowed[name] ||
			strings.HasPrefix(name, skillsDir+"/") || strings.HasPrefix(name, "skills-user/")
		if !ok {
			continue
		}
		if base == crypto.BackupVaultMetaName || name == crypto.BackupVaultMetaName {
			b, err := ReadZipFile(f)
			if err != nil {
				return out, fmt.Errorf("读取凭据库元数据失败: %w", err)
			}
			vaultMeta = b
			continue
		}
		if base == crypto.BackupVaultWrappedDEKName || name == crypto.BackupVaultWrappedDEKName {
			b, err := ReadZipFile(f)
			if err != nil {
				return out, fmt.Errorf("读取凭据库钥匙失败: %w", err)
			}
			wrappedDEK = string(b)
			continue
		}
		if base == crypto.BackupVaultDEKName || name == crypto.BackupVaultDEKName {
			b, err := ReadZipFile(f)
			if err != nil {
				return out, fmt.Errorf("读取凭据库钥匙失败: %w", err)
			}
			plainDEK = string(b)
			continue
		}
		dest := storekit.Join(root, name)
		if base == "known_hosts.json" {
			dest = filepath.Join(cfgRoot, "known_hosts.json")
		}
		if err := UnzipFile(f, dest); err != nil {
			return out, fmt.Errorf("恢复 %s 失败: %w", name, err)
		}
	}

	hasKey := crypto.BackupHasVaultKey(wrappedDEK, plainDEK)
	if err := crypto.ApplyImportedKeyMaterial(vaultMeta, wrappedDEK, plainDEK); err != nil {
		return out, err
	}
	if host != nil {
		host.ReloadConfigFromDisk()
	}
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
