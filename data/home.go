package data

import (
	"os"
	"path/filepath"
)

const productDir = ".t-nexus"

// ConfigHomeDir 返回 ~/.t-nexus（可用 TNEXUS_CONFIG_HOME 覆盖）
func ConfigHomeDir() (string, error) {
	if v := os.Getenv("TNEXUS_CONFIG_HOME"); v != "" {
		if err := os.MkdirAll(v, 0700); err != nil {
			return "", err
		}
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, productDir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}
