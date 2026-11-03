package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupQoderHome 把 HOME 与 QODER_CONFIG_DIR 隔离到临时目录
func setupQoderHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	t.Setenv("QODER_CONFIG_DIR", filepath.Join(home, ".qoder"))
	return home
}

// 接入 Qoder 必须写用户级 settings.json 的 mcpServers，且保留文件里已有的其它设置
func TestInstallQoderMergesSettings(t *testing.T) {
	home := setupQoderHome(t)
	s := newService()
	path := filepath.Join(home, ".qoder", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	// Qoder 的 settings.json 同时承载主题、模型等配置，不能被覆盖
	existing := `{"language":"Chinese","mcp":{"enableAllProjectMcpServers":true},"mcpServers":{"other":{"command":"foo"}}}`
	if err := os.WriteFile(path, []byte(existing), 0o644); err != nil {
		t.Fatalf("写初始配置失败: %v", err)
	}
	if _, err := s.InstallClient("qoder", InstallOpts{TokenName: "qoder-test"}); err != nil {
		t.Fatalf("接入 Qoder 失败: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读配置失败: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("写入的不是合法 JSON: %v", err)
	}
	if root["language"] != "Chinese" {
		t.Fatalf("无关设置丢失: %+v", root)
	}
	if _, ok := root["mcp"]; !ok {
		t.Fatalf("mcp 设置段丢失: %+v", root)
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		t.Fatalf("mcpServers 段丢失: %+v", root)
	}
	if _, ok := servers["other"]; !ok {
		t.Fatalf("已有服务器被覆盖: %+v", servers)
	}
	entry, ok := servers[serverKey].(map[string]any)
	if !ok {
		t.Fatalf("未写入 t-nexus: %+v", servers)
	}
	// Qoder 走 Streamable HTTP：与 Cursor 一致，直接用 127.0.0.1 的 /mcp
	if entry["type"] != "http" {
		t.Fatalf("应为 http 形制: %+v", entry)
	}
	if !strings.HasSuffix(asString(entry["url"]), "/mcp") {
		t.Fatalf("url 不对: %+v", entry)
	}
	headers, _ := entry["headers"].(map[string]any)
	if headers == nil || !strings.HasPrefix(asString(headers["Authorization"]), "Bearer ") {
		t.Fatalf("未写入 Authorization: %+v", entry)
	}
	// 不应再有 stdio 的 command/args，避免 Qoder 走侧车进程
	if _, hasCommand := entry["command"]; hasCommand {
		t.Fatalf("http 接入不应包含 command: %+v", entry)
	}
	if !qoderLinked() {
		t.Fatal("写入后应识别为已接入")
	}
}

// 移除接入只删自己的条目，其它服务器与设置保留
func TestUninstallQoderKeepsOthers(t *testing.T) {
	home := setupQoderHome(t)
	s := newService()
	path := filepath.Join(home, ".qoder", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"language":"Chinese","mcpServers":{"other":{"command":"foo"}}}`), 0o644); err != nil {
		t.Fatalf("写初始配置失败: %v", err)
	}
	issued, err := s.InstallClient("qoder", InstallOpts{TokenName: "qoder-test"})
	if err != nil {
		t.Fatalf("接入失败: %v", err)
	}
	if err := s.UninstallClient("qoder"); err != nil {
		t.Fatalf("移除失败: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读配置失败: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("配置被破坏: %v", err)
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if _, ok := servers[serverKey]; ok {
		t.Fatalf("t-nexus 未被移除: %+v", servers)
	}
	if _, ok := servers["other"]; !ok {
		t.Fatalf("其它服务器被误删: %+v", servers)
	}
	if root["language"] != "Chinese" {
		t.Fatalf("无关设置丢失: %+v", root)
	}
	// 专属 token 应一并撤销
	if _, ok := s.tokens.Get(issued.ID); ok {
		t.Fatal("移除接入后专属 Token 应被撤销")
	}
	if qoderLinked() {
		t.Fatal("移除后不应再识别为已接入")
	}
}

// 客户端列表应包含 Qoder，且规则方式为复制粘贴
func TestListClientsContainsQoder(t *testing.T) {
	setupQoderHome(t)
	s := newService()
	var found *ClientLink
	for i, c := range s.ListClientLinks() {
		if c.ID == "qoder" {
			found = &s.ListClientLinks()[i]
			if c.Name != "Qoder" {
				t.Fatalf("名称不对: %q", c.Name)
			}
			if c.GuidanceMode != "copy" {
				t.Fatalf("Qoder 规则方式应为 copy: %q", c.GuidanceMode)
			}
			// 界面展示 IDE 实际读取的 mcp.json，而不是 CLI 的 settings.json
			if !strings.HasSuffix(c.ConfigPath, filepath.Join(".qoder", "mcp.json")) {
				t.Fatalf("配置路径不对: %q", c.ConfigPath)
			}
		}
	}
	if found == nil {
		t.Fatal("客户端列表里没有 Qoder")
	}
	// 不支持写规则文件的客户端应被明确拒绝
	if _, err := s.WriteGuidance("qoder"); err == nil || !strings.Contains(err.Error(), "Qoder") {
		t.Fatalf("Qoder 写规则应提示复制粘贴: %v", err)
	}
	if s.GuidancePreview("qoder") == "" {
		t.Fatal("Qoder 规则预览不应为空")
	}
}

// 从旧的 stdio 接入切到 HTTP：旧 command/args/env 必须被替换掉，
// 否则 Qoder 仍会拉起侧车进程，继续出现「解锁了仍报锁定」。
func TestInstallQoderMigratesFromStdio(t *testing.T) {
	home := setupQoderHome(t)
	s := newService()
	path := filepath.Join(home, ".qoder", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	old := `{"mcpServers":{"t-nexus":{"command":"/old/T-Nexus","args":["--mcp-stdio"],"env":{"TNEXUS_TOKEN":"old"}}}}`
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatalf("写旧配置失败: %v", err)
	}
	if _, err := s.InstallClient("qoder", InstallOpts{TokenName: "qoder-migrate"}); err != nil {
		t.Fatalf("接入失败: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读配置失败: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("配置被破坏: %v", err)
	}
	servers, _ := root["mcpServers"].(map[string]any)
	entry, _ := servers[serverKey].(map[string]any)
	if entry == nil {
		t.Fatalf("未写入 t-nexus: %+v", servers)
	}
	if entry["type"] != "http" {
		t.Fatalf("应迁移为 http: %+v", entry)
	}
	for _, stale := range []string{"command", "args", "env"} {
		if _, has := entry[stale]; has {
			t.Fatalf("旧 stdio 字段 %q 未清理: %+v", stale, entry)
		}
	}
}

// QODER_CONFIG_DIR 覆盖时应该写到该目录，而不是 ~/.qoder
func TestQoderConfigDirOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	custom := filepath.Join(home, "custom-qoder")
	t.Setenv("QODER_CONFIG_DIR", custom)
	s := newService()
	if _, err := s.InstallClient("qoder", InstallOpts{TokenName: "qoder-test"}); err != nil {
		t.Fatalf("接入失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(custom, "settings.json")); err != nil {
		t.Fatalf("未写入 QODER_CONFIG_DIR: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".qoder", "settings.json")); err == nil {
		t.Fatal("不应同时写入默认目录")
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

// Qoder IDE 读的是 ~/.qoder/mcp.json，一键接入必须同时写它，
// 只写 CLI 的 settings.json 会导致 IDE 里根本没有 t-nexus。
func TestInstallQoderWritesIDEMCPJSON(t *testing.T) {
	home := setupQoderHome(t)
	s := newService()
	idePath := filepath.Join(home, ".qoder", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(idePath), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	// IDE 的 mcp.json 里可能已有用户自己加的服务器
	if err := os.WriteFile(idePath, []byte(`{"mcpServers":{"other":{"type":"http","url":"http://127.0.0.1:1/mcp"}}}`), 0o644); err != nil {
		t.Fatalf("写初始配置失败: %v", err)
	}
	if _, err := s.InstallClient("qoder", InstallOpts{TokenName: "qoder-ide"}); err != nil {
		t.Fatalf("接入失败: %v", err)
	}
	raw, err := os.ReadFile(idePath)
	if err != nil {
		t.Fatalf("读 IDE 配置失败: %v", err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("写入的不是合法 JSON: %v", err)
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if _, ok := servers["other"]; !ok {
		t.Fatalf("已有服务器被覆盖: %+v", servers)
	}
	entry, ok := servers[serverKey].(map[string]any)
	if !ok {
		t.Fatalf("IDE 配置未写入 t-nexus: %+v", root)
	}
	if entry["type"] != "http" || !strings.HasSuffix(asString(entry["url"]), "/mcp") {
		t.Fatalf("IDE 条目形制不对: %+v", entry)
	}
	headers, _ := entry["headers"].(map[string]any)
	if headers == nil || !strings.HasPrefix(asString(headers["Authorization"]), "Bearer ") {
		t.Fatalf("IDE 条目缺少 Authorization: %+v", entry)
	}
}

// 只写了 settings.json（旧版本行为）时应视为未接入，提示用户重新接入补齐 IDE 配置
func TestQoderLinkedRequiresIDEConfig(t *testing.T) {
	home := setupQoderHome(t)
	s := newService()
	settingsPath := filepath.Join(home, ".qoder", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(settingsPath, []byte(`{"mcpServers":{"t-nexus":{"type":"http","url":"http://127.0.0.1:18766/mcp"}}}`), 0o644); err != nil {
		t.Fatalf("写初始配置失败: %v", err)
	}
	if qoderLinked() {
		t.Fatal("只有 CLI 配置时不应识别为已接入")
	}
	if _, err := s.InstallClient("qoder", InstallOpts{TokenName: "qoder-fix"}); err != nil {
		t.Fatalf("接入失败: %v", err)
	}
	if !qoderLinked() {
		t.Fatal("补齐 IDE 配置后应识别为已接入")
	}
}

// 国内版目录存在时也要一并写入，覆盖 Qoder CN 全线产品
func TestInstallQoderCoversCNProduct(t *testing.T) {
	home := setupQoderHome(t)
	if err := os.MkdirAll(filepath.Join(home, ".qoder-cn"), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	// 让默认 ~/.qoder 也存在，验证两个产品族都被覆盖
	if err := os.MkdirAll(filepath.Join(home, ".qoder"), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	t.Setenv("QODER_CONFIG_DIR", "")
	s := newService()
	if _, err := s.InstallClient("qoder", InstallOpts{TokenName: "qoder-cn"}); err != nil {
		t.Fatalf("接入失败: %v", err)
	}
	for _, path := range []string{
		filepath.Join(home, ".qoder", "mcp.json"),
		filepath.Join(home, ".qoder", "settings.json"),
		filepath.Join(home, ".qoder-cn", "mcp.json"),
		filepath.Join(home, ".qoder-cn", "settings.json"),
	} {
		if !jsonHasMCPServer(path) {
			t.Fatalf("未写入 %s", path)
		}
	}
	if !qoderLinked() {
		t.Fatal("两套产品目录都写入后应识别为已接入")
	}
	// 移除接入应清理所有产品族
	if err := s.UninstallClient("qoder"); err != nil {
		t.Fatalf("移除失败: %v", err)
	}
	if qoderLinked() {
		t.Fatal("移除后不应再识别为已接入")
	}
}

// 启动补写：老版本只有 settings.json 时，要把同一条目补到 IDE 的 mcp.json
func TestMigrateQoderConfigsFillsIDE(t *testing.T) {
	home := setupQoderHome(t)
	root := filepath.Join(home, ".qoder")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	legacy := `{"mcpServers":{"t-nexus":{"type":"http","url":"http://127.0.0.1:18766/mcp","headers":{"Authorization":"Bearer tnx_old"}}}}`
	if err := os.WriteFile(filepath.Join(root, "settings.json"), []byte(legacy), 0o644); err != nil {
		t.Fatalf("写旧配置失败: %v", err)
	}
	s := newService()
	s.migrateQoderConfigs()
	if !jsonHasMCPServer(filepath.Join(root, "mcp.json")) {
		t.Fatal("未补写 IDE 的 mcp.json")
	}
	if !qoderLinked() {
		t.Fatal("补写后应识别为已接入")
	}
	// 迁移必须沿用原条目（同一个 token），不能新签发
	rootJSON, err := readJSONFile(filepath.Join(root, "mcp.json"))
	if err != nil {
		t.Fatalf("读配置失败: %v", err)
	}
	servers, _ := rootJSON["mcpServers"].(map[string]any)
	entry, _ := servers[serverKey].(map[string]any)
	headers, _ := entry["headers"].(map[string]any)
	if asString(headers["Authorization"]) != "Bearer tnx_old" {
		t.Fatalf("迁移应沿用原条目: %+v", entry)
	}
}
