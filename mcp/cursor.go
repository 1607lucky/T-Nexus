package mcp

import (
	"strings"

	"TNexus/mcp/clients"
)

func cursorMCPPath() (string, error) { return clients.CursorMCPPath() }

func readJSONFile(path string) (map[string]any, error) { return clients.ReadJSON(path) }
func writeJSONFile(path string, v any) error           { return clients.WriteJSON(path, v) }
func mcpServersMap(root map[string]any) map[string]any { return clients.ServersMap(root) }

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
