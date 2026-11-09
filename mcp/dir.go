package mcp

import (
	"os"
	"path/filepath"

	"TNexus/data"
)

const (
	dirName            = "mcp"
	settingsFile       = "settings.yaml"
	tokensFile         = "tokens.yaml"
	auditFile          = "audit.jsonl"
	runtimeFile        = "runtime.json"
	serversFile        = "servers.yaml"
	vaultFile          = "vault.yaml"
	sensitiveVaultFile = "sensitive_vault.yaml"
	falsePositivesFile = "false_positives.yaml"
	databasesFile      = "databases.yaml"
	s3File             = "s3.yaml"
	userSkillsDir      = "skills-user"
	notificationsFile  = "notifications.yaml"
	usageFile          = "usage.yaml"
)

func homeDir() (string, error) {
	root, err := data.ConfigHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, dirName)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

func join(elem ...string) string {
	return filepath.Join(elem...)
}

func mustHome() string {
	d, _ := homeDir()
	return d
}

func mustSubdir(name string) string {
	root, err := homeDir()
	if err != nil {
		data.AppLogf("[dir] 解析配置目录失败(%s): %v", name, err)
		return ""
	}
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		data.AppLogf("[dir] 创建目录失败 %s: %v", dir, err)
	}
	return dir
}

// writeFileAtomic 保留包内旧调用点，实现统一走 data.WriteFileAtomic
func writeFileAtomic(path string, b []byte, perm os.FileMode) error {
	return data.WriteFileAtomic(path, b, perm)
}
