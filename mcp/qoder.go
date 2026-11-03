package mcp

import (
	"os"
	"path/filepath"
	"strings"

	"TNexus/data"
)

// qoderTarget 一个 Qoder 产品族的配置根目录。
// Qoder 全线产品（IDE / CLI / Agent 面板 / JetBrains 插件）共用同一个产品数据目录：
//   - IDE 读 <root>/mcp.json（顶层 mcpServers），这是它「添加 MCP」时写的文件；
//   - CLI 与 Agent 运行时读 <root>/settings.json（同样是顶层 mcpServers）。
//
// 国内版与海外版各有一套目录（~/.qoder 与 ~/.qoder-cn），两套都要写才能覆盖全部产品。
type qoderTarget struct {
	ID    string
	Label string
	Root  string
}

// qoderConfigDir Qoder 的用户配置目录，默认 ~/.qoder；
// Qoder 支持用 QODER_CONFIG_DIR 覆盖，跟随该变量才不会把配置写到它不读的位置。
func qoderConfigDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("QODER_CONFIG_DIR")); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".qoder"), nil
}

// qoderTargets 列出需要接入的 Qoder 产品目录。
// 只看本机真实存在的目录，避免给没装的产品凭空造配置；
// 一个都没有时退回默认目录，方便先接入后安装。
func qoderTargets() []qoderTarget {
	if dir := strings.TrimSpace(os.Getenv("QODER_CONFIG_DIR")); dir != "" {
		return []qoderTarget{{ID: "qoder", Label: "Qoder", Root: dir}}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	candidates := []qoderTarget{
		{ID: "qoder", Label: "Qoder", Root: filepath.Join(home, ".qoder")},
		{ID: "qoder-cn", Label: "Qoder CN", Root: filepath.Join(home, ".qoder-cn")},
	}
	out := make([]qoderTarget, 0, len(candidates))
	for _, t := range candidates {
		if dirExists(t.Root) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		out = append(out, candidates[0])
	}
	return out
}

// qoderConfigFiles 一个 Qoder 目录下需要写入的配置文件。
// mcp.json 给 IDE，settings.json 给 CLI/Agent；两者都是 JSON 顶层 mcpServers。
func qoderConfigFiles(root string) []string {
	return []string{
		filepath.Join(root, "mcp.json"),
		filepath.Join(root, "settings.json"),
	}
}

// qoderSettingsPath 兼容旧调用：默认产品目录下的 settings.json
func qoderSettingsPath() (string, error) {
	dir, err := qoderConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// qoderPrimaryConfigPath 界面上展示的主配置路径（IDE 实际读取的文件）
func qoderPrimaryConfigPath() string {
	targets := qoderTargets()
	if len(targets) == 0 {
		return ""
	}
	return filepath.Join(targets[0].Root, "mcp.json")
}

// qoderInstalled 本机是否装过任意一个 Qoder 产品
func qoderInstalled() bool {
	for _, t := range qoderTargets() {
		if dirExists(t.Root) {
			return true
		}
	}
	return false
}

// qoderLinked 所有已存在的 Qoder 产品目录都必须写入 t-nexus 才算接入完成，
// 只写了 CLI 的 settings.json、漏了 IDE 的 mcp.json 会显示未接入，提示用户重新接入。
func qoderLinked() bool {
	targets := qoderTargets()
	if len(targets) == 0 {
		return false
	}
	for _, t := range targets {
		for _, path := range qoderConfigFiles(t.Root) {
			if !jsonHasMCPServer(path) {
				return false
			}
		}
	}
	return true
}

// jsonHasMCPServer 读 JSON 配置判断顶层 mcpServers 里是否有 t-nexus
func jsonHasMCPServer(path string) bool {
	root, err := readJSONFile(path)
	if err != nil {
		return false
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		return false
	}
	_, ok := servers[serverKey]
	return ok
}

// upsertMCPServer 合并写入一个 MCP 服务器条目，保留文件里其它配置
func upsertMCPServer(path string, entry map[string]any) error {
	root, err := readJSONFile(path)
	if err != nil {
		return err
	}
	servers := mcpServersMap(root)
	servers[serverKey] = entry
	return writeJSONFile(path, root)
}

// removeMCPServer 删除一个 MCP 服务器条目，其它配置与服务器保留
func removeMCPServer(path string) error {
	if !pathExists(path) {
		return nil
	}
	root, err := readJSONFile(path)
	if err != nil {
		return err
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		return nil
	}
	delete(servers, serverKey)
	return writeJSONFile(path, root)
}

// qoderHTTPEntry Qoder 的 Streamable HTTP 形制：type + url + headers，
// 与 Cursor 同一条链路——请求直接进桌面进程，用桌面那份 DEK，
// 因此凭据库解锁后立即生效，不需要任何侧车代理。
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

// installQoder 写入全部 Qoder 产品的配置：IDE 的 mcp.json + CLI 的 settings.json，
// 海外版与国内版目录一并覆盖。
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

// migrateQoderConfigs 老版本只写了 CLI 的 settings.json，Qoder IDE 读的 mcp.json 是空的。
// 启动时把已有条目原样补写到缺失的配置文件（含国内版目录），用户不必再点一次接入。
func (s *Service) migrateQoderConfigs() {
	entry := findQoderEntry()
	if entry == nil {
		return
	}
	for _, t := range qoderTargets() {
		// 不给没装的产品凭空造目录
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

// findQoderEntry 从现有配置里取一份 t-nexus 条目作为补写模板
func findQoderEntry() map[string]any {
	for _, t := range qoderTargets() {
		for _, path := range qoderConfigFiles(t.Root) {
			root, err := readJSONFile(path)
			if err != nil {
				continue
			}
			servers, _ := root["mcpServers"].(map[string]any)
			if servers == nil {
				continue
			}
			if entry, ok := servers[serverKey].(map[string]any); ok {
				return entry
			}
		}
	}
	return nil
}
