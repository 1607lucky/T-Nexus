package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const serverKey = "t-nexus"

// ClientLink 单个 AI 客户端的接入状态
type ClientLink struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Desc         string `json:"desc"`
	Config       string `json:"config"`
	Linked       bool   `json:"linked"`
	ConfigPath   string `json:"configPath"`
	Installed    bool   `json:"installed"`
	GuidanceOK   bool   `json:"guidanceOk"`
	GuidancePath string `json:"guidancePath"`
	// GuidanceMode 规则接入方式：file = 直接写入规则文件，copy = 复制文本由用户粘贴。
	// 交给后端决定，前端不再按客户端 id 硬编码。
	GuidanceMode string `json:"guidanceMode"`
}

// InstallOpts 一键接入参数
type InstallOpts struct {
	TokenName string   `json:"tokenName"`
	Servers   []string `json:"servers"`
	CIDRs     []string `json:"cidrs"`
}

func (s *Service) stdioEntry(plain string) map[string]any {
	exe, _ := os.Executable()
	env := map[string]any{}
	if strings.TrimSpace(plain) != "" {
		env["TNEXUS_TOKEN"] = plain
	}
	if s.settings.HTTPPort > 0 {
		env["TNEXUS_RPC_PORT"] = fmt.Sprintf("%d", s.settings.HTTPPort)
	}
	entry := map[string]any{
		"command": exe,
		"args":    []string{"--mcp-stdio"},
	}
	if len(env) > 0 {
		entry["env"] = env
	}
	return entry
}

func homeJoin(parts ...string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{home}, parts...)...), nil
}

func claudeJSONPath() (string, error) { return homeJoin(".claude.json") }

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func (s *Service) ListClientLinks() []ClientLink {
	return []ClientLink{
		s.clientLinkOf("cursor"),
		s.clientLinkOf("claude-code"),
		s.clientLinkOf("qoder"),
	}
}

func (s *Service) clientLinkOf(id string) ClientLink {
	switch id {
	case "claude-code":
		p, _ := claudeJSONPath()
		st := s.guidanceStatus("claude-code")
		return ClientLink{
			ID: "claude-code", Name: "Claude Code", Desc: "Anthropic CLI · ~/.claude.json · stdio",
			Config: "stdio", ConfigPath: p, Linked: claudeLinked(),
			Installed:    pathExists(p) || dirExists(filepath.Join(mustUserHome(), ".claude")),
			GuidanceOK:   st.OK,
			GuidancePath: st.Path,
			GuidanceMode: "file",
		}
	case "qoder":
		return ClientLink{
			ID: "qoder", Name: "Qoder", Desc: "Qoder IDE / CLI · ~/.qoder/mcp.json · Streamable HTTP",
			Config: "http", ConfigPath: qoderPrimaryConfigPath(), Linked: qoderLinked(),
			Installed:    qoderInstalled(),
			GuidanceOK:   false,
			GuidancePath: "",
			// Qoder 的规则入口与 Cursor 一样需要用户自己粘贴，不强写它的配置文件
			GuidanceMode: "copy",
		}
	default:
		p, _ := cursorMCPPath()
		cursorDir, _ := homeJoin(".cursor")
		return ClientLink{
			ID: "cursor", Name: "Cursor", Desc: "AI 编辑器 · mcp.json · Streamable HTTP",
			Config: "http", ConfigPath: p, Linked: cursorLinked(),
			Installed:    pathExists(p) || dirExists(cursorDir),
			GuidanceOK:   false,
			GuidancePath: "",
			GuidanceMode: "copy",
		}
	}
}

func mustUserHome() string {
	h, _ := os.UserHomeDir()
	return h
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func cursorLinked() bool {
	path, err := cursorMCPPath()
	if err != nil {
		return false
	}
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

func claudeLinked() bool {
	path, err := claudeJSONPath()
	if err != nil {
		return false
	}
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

// InstallClient 一键接入：签发 Token 并写入客户端配置
func (s *Service) InstallClient(id string, opts InstallOpts) (IssuedToken, error) {
	name := strings.TrimSpace(opts.TokenName)
	if name == "" {
		name = s.clientLinkOf(id).Name + " on " + time.Now().Format("Jan 2")
	}
	clientID := id
	switch id {
	case "claude-code", "cursor", "qoder":
	default:
		return IssuedToken{}, fmt.Errorf("未知客户端: %s", id)
	}
	issued, err := s.IssueToken(IssueOpts{
		Name: name, Client: clientID, Servers: opts.Servers, CIDRs: opts.CIDRs,
	})
	if err != nil {
		return IssuedToken{}, err
	}
	var ierr error
	switch id {
	case "claude-code":
		ierr = s.installClaude(issued.Plaintext)
	case "cursor":
		ierr = s.installCursorPlain(issued.Plaintext)
	case "qoder":
		ierr = s.installQoder(issued.Plaintext)
	}
	if ierr != nil {
		_, _ = s.tokens.Revoke(issued.ID)
		return IssuedToken{}, ierr
	}
	// Claude Code：接入后自动写入操作规则（Cursor 需手动复制）
	if id == "claude-code" {
		_, _ = s.WriteGuidance(id)
	}
	return issued, nil
}

func (s *Service) UninstallClient(id string) error {
	switch id {
	case "claude-code":
		return s.uninstallClaude()
	case "cursor":
		return s.uninstallCursor()
	case "qoder":
		return s.uninstallQoder()
	default:
		return fmt.Errorf("未知客户端: %s", id)
	}
}

func (s *Service) installCursorPlain(plain string) error {
	path, err := cursorMCPPath()
	if err != nil {
		return err
	}
	root, err := readJSONFile(path)
	if err != nil {
		return err
	}
	servers := mcpServersMap(root)
	servers[serverKey] = s.httpEntry(plain)
	return writeJSONFile(path, root)
}

func (s *Service) uninstallCursor() error {
	path, err := cursorMCPPath()
	if err != nil {
		return err
	}
	root, err := readJSONFile(path)
	if err != nil {
		return err
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers != nil {
		delete(servers, serverKey)
	}
	_ = s.tokens.RevokeByClient("cursor")
	return writeJSONFile(path, root)
}

func (s *Service) installClaude(plain string) error {
	path, err := claudeJSONPath()
	if err != nil {
		return err
	}
	root, err := readJSONFile(path)
	if err != nil {
		return err
	}
	servers := mcpServersMap(root)
	servers[serverKey] = s.stdioEntry(plain)
	return writeJSONFile(path, root)
}

func (s *Service) uninstallClaude() error {
	path, err := claudeJSONPath()
	if err != nil {
		return err
	}
	root, err := readJSONFile(path)
	if err != nil {
		return err
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers != nil {
		delete(servers, serverKey)
	}
	_ = s.tokens.RevokeByClient("claude-code")
	_ = s.tokens.RevokeByClient("claude")
	return writeJSONFile(path, root)
}
