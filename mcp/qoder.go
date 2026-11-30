package mcp

import (
	"strings"

	"TNexus/data"
	"TNexus/mcp/clients"
)

func qoderConfigDir() (string, error)       { return clients.QoderConfigDir() }
func qoderSettingsPath() (string, error)    { return clients.QoderSettingsPath() }
func qoderPrimaryConfigPath() string        { return clients.QoderPrimaryConfigPath() }
func qoderInstalled() bool                  { return clients.QoderInstalled() }
func qoderLinked() bool                     { return clients.QoderLinked() }
func qoderTargets() []clients.QoderTarget   { return clients.QoderTargets() }
func qoderConfigFiles(root string) []string { return clients.QoderConfigFiles(root) }
func jsonHasMCPServer(path string) bool     { return clients.HasServer(path) }
func upsertMCPServer(path string, entry map[string]any) error {
	return clients.UpsertServer(path, entry)
}
func removeMCPServer(path string) error { return clients.RemoveServer(path) }
func findQoderEntry() map[string]any    { return clients.FindQoderEntry() }

// qoderHTTPEntry Qoder 的 Streamable HTTP 形制：type + url + headers
func (s *Service) qoderHTTPEntry(plain string) map[string]any {
	entry := map[string]any{
		"type": "http",
		"url":  s.httpURL(),
	}
	if strings.TrimSpace(plain) != "" {
		entry["headers"] = map[string]any{"Authorization": "Bearer " + plain}
	}
	return entry
}

func (s *Service) installQoder(plain string) error {
	entry := s.qoderHTTPEntry(plain)
	for _, t := range qoderTargets() {
		for _, path := range qoderConfigFiles(t.Root) {
			if err := upsertMCPServer(path, entry); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) uninstallQoder() error {
	for _, t := range qoderTargets() {
		for _, path := range qoderConfigFiles(t.Root) {
			if err := removeMCPServer(path); err != nil {
				return err
			}
		}
	}
	_ = s.tokens.RevokeByClient("qoder")
	return nil
}

// migrateQoderConfigs 老版本只写了 CLI 的 settings.json，启动时补写到缺失文件。
func (s *Service) migrateQoderConfigs() {
	entry := findQoderEntry()
	if entry == nil {
		return
	}
	for _, t := range qoderTargets() {
		if !dirExists(t.Root) {
			continue
		}
		for _, path := range qoderConfigFiles(t.Root) {
			if jsonHasMCPServer(path) {
				continue
			}
			if err := upsertMCPServer(path, entry); err != nil {
				data.AppLogf("[qoder] 写入 MCP 配置失败 %s: %v", path, err)
			}
		}
	}
}
