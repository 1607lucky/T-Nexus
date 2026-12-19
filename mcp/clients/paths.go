package clients

import (
	"os"
	"path/filepath"
)

// HomeJoin 在用户主目录下拼接路径
func HomeJoin(parts ...string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{home}, parts...)...), nil
}

// MustUserHome 用户主目录（失败返回空串）
func MustUserHome() string {
	h, _ := os.UserHomeDir()
	return h
}

// PathExists 路径是否存在
func PathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// DirExists 是否为已存在目录
func DirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// CursorMCPPath ~/.cursor/mcp.json
func CursorMCPPath() (string, error) {
	return HomeJoin(".cursor", "mcp.json")
}

// ClaudeJSONPath ~/.claude.json
func ClaudeJSONPath() (string, error) {
	return HomeJoin(".claude.json")
}

// CursorLinked Cursor 是否已写入 t-nexus
func CursorLinked() bool {
	path, err := CursorMCPPath()
	if err != nil {
		return false
	}
	return HasServer(path)
}

// ClaudeLinked Claude Code 是否已写入 t-nexus
func ClaudeLinked() bool {
	path, err := ClaudeJSONPath()
	if err != nil {
		return false
	}
	return HasServer(path)
}

// WindsurfMCPPath ~/.codeium/windsurf/mcp_config.json
func WindsurfMCPPath() (string, error) {
	return HomeJoin(".codeium", "windsurf", "mcp_config.json")
}

// WindsurfLinked Windsurf 是否已写入 t-nexus
func WindsurfLinked() bool {
	path, err := WindsurfMCPPath()
	if err != nil {
		return false
	}
	return HasServer(path)
}

// GeminiSettingsPath ~/.gemini/settings.json
func GeminiSettingsPath() (string, error) {
	return HomeJoin(".gemini", "settings.json")
}

// GeminiLinked Gemini CLI 是否已写入 t-nexus
func GeminiLinked() bool {
	path, err := GeminiSettingsPath()
	if err != nil {
		return false
	}
	return HasServer(path)
}
