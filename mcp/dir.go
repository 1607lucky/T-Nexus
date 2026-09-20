package mcp

import (
	"os"
	"path/filepath"

	"TNexus/data"
)

const (
	dirName      = "mcp"
	settingsFile = "settings.yaml"
	tokensFile   = "tokens.yaml"
	auditFile    = "audit.jsonl"
	runtimeFile  = "runtime.json"
	serversFile  = "servers.yaml"
	vaultFile          = "vault.yaml"
	sensitiveVaultFile = "sensitive_vault.yaml"
	falsePositivesFile = "false_positives.yaml"
	databasesFile      = "databases.yaml"
	userSkillsDir      = "skills-user"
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
		return ""
	}
	dir := filepath.Join(root, name)
	_ = os.MkdirAll(dir, 0700)
	return dir
}
