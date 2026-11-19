package mcp

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	settingsFile:             true,
	tokensFile:               true,
	serversFile:              true,
	databasesFile:            true,
	s3File:                   true,
	pipelinesEncFile:         true,
	pipelinesFile:            true,
	pipelineGuardsEncFile:    true,
	pipelineGuardsFile:       true,
	pipelineRunsEncFile:      true,
	vaultFile:                true,
	sensitiveVaultFile:       true,
	falsePositivesFile:       true,
	"redaction.yaml":         true,
	notificationsFile:        true,
	webConsoleFile:           true,
	webUsersFile:             true,
	webPushFile:              true,
	builtinAIFile:            true,
	builtinAISessionsFile:    true,
	builtinAISessionsLegacy:  true,
	auditFile:                true,
	"known_hosts.json":       true,
	"MANIFEST.txt":           true,
}

// ExportConfigBackup 将 mcp 配置目录中的加密 YAML 打成 zip（不含明文、不含 audit 大文件可选）。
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

	meta := fmt.Sprintf("product=T-Nexus\nexportedAt=%s\nnote=passwords remain encrypted; do not share plaintext\n",
		time.Now().Format(time.RFC3339))
	w, err := zw.Create("MANIFEST.txt")
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(w, meta); err != nil {
		return "", err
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

// ImportConfigBackup 从加密配置 zip 恢复；先把当前 mcp 目录备份为 .pre-import-<ts>，再覆盖允许的文件。
func (s *Service) ImportConfigBackup(zipPath string) (string, error) {
	zipPath = strings.TrimSpace(zipPath)
	if zipPath == "" {
		return "", fmt.Errorf("请选择备份 zip")
	}
	root, err := homeDir()
	if err != nil {
		return "", err
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("无法打开备份: %w", err)
	}
	defer zr.Close()

	manifestOK := false
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if name == "MANIFEST.txt" {
			rc, err := f.Open()
			if err != nil {
				return "", err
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
		return "", fmt.Errorf("不是有效的 T-Nexus 配置备份（缺少 MANIFEST）")
	}

	cfgRoot := filepath.Dir(root)
	bakName := fmt.Sprintf("mcp.pre-import-%s", time.Now().Format("20060102-150405"))
	bakPath := filepath.Join(cfgRoot, bakName)
	if err := copyDir(root, bakPath); err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("备份当前配置失败: %w", err)
	}

	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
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
		ok := backupAllowedNames[base] || backupAllowedNames[name] ||
			strings.HasPrefix(name, userSkillsDir+"/") || strings.HasPrefix(name, "skills-user/")
		if !ok {
			continue
		}
		dest := join(root, name)
		if base == "known_hosts.json" {
			dest = filepath.Join(cfgRoot, "known_hosts.json")
		}
		if err := unzipFile(f, dest); err != nil {
			return "", fmt.Errorf("恢复 %s 失败: %w", name, err)
		}
	}

	s.ReloadConfigFromDisk()
	return bakPath, nil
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
	w, err := zw.Create(filepath.ToSlash(nameInZip))
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
