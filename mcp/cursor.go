package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func cursorMCPPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cursor", "mcp.json"), nil
}

func readJSONFile(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	var m map[string]any
	if len(strings.TrimSpace(string(b))) == 0 {
		return map[string]any{}, nil
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("解析 JSON 失败: %w", err)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

func writeJSONFile(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0644)
}

func mcpServersMap(root map[string]any) map[string]any {
	raw, ok := root["mcpServers"]
	if !ok {
		m := map[string]any{}
		root["mcpServers"] = m
		return m
	}
	if m, ok := raw.(map[string]any); ok {
		return m
	}
	m := map[string]any{}
	root["mcpServers"] = m
	return m
}

func (s *Service) httpEntry(plain string) map[string]any {
	headers := map[string]any{}
	if strings.TrimSpace(plain) != "" {
		headers["Authorization"] = "Bearer " + plain
	}
	return map[string]any{
		"url":     s.httpURL(),
		"headers": headers,
	}
}

// InstallCursor 签发 Token 并写入 ~/.cursor/mcp.json（兼容旧 API）
func (s *Service) InstallCursor(opts IssueOpts) (IssuedToken, error) {
	return s.InstallClient("cursor", InstallOpts{
		TokenName: opts.Name,
		Servers:   opts.Servers,
		CIDRs:     opts.CIDRs,
	})
}
