package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"TNexus/mcp/clients"
)

const serverKey = clients.ServerKey

// ClientLink 单个 AI 客户端的接入状态
type ClientLink = clients.Link

// InstallOpts 一键接入参数
type InstallOpts = clients.InstallOpts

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

func homeJoin(parts ...string) (string, error) { return clients.HomeJoin(parts...) }
func claudeJSONPath() (string, error)          { return clients.ClaudeJSONPath() }
func pathExists(p string) bool                 { return clients.PathExists(p) }
func dirExists(p string) bool                  { return clients.DirExists(p) }
func mustUserHome() string                     { return clients.MustUserHome() }
func cursorLinked() bool                       { return clients.CursorLinked() }
func claudeLinked() bool                       { return clients.ClaudeLinked() }

func (s *Service) ListClientLinks() []ClientLink {
	return []ClientLink{
		s.clientLinkOf("cursor"),
		s.clientLinkOf("claude-code"),
		s.clientLinkOf("qoder"),
		s.clientLinkOf("windsurf"),
		s.clientLinkOf("gemini-cli"),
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
			GuidanceMode: "copy",
		}
	case "windsurf":
		p, _ := clients.WindsurfMCPPath()
		dir, _ := homeJoin(".codeium", "windsurf")
		return ClientLink{
			ID: "windsurf", Name: "Windsurf", Desc: "AI 编辑器 · mcp_config.json · Streamable HTTP",
			Config: "http", ConfigPath: p, Linked: clients.WindsurfLinked(),
			Installed:    pathExists(p) || dirExists(dir),
			GuidanceOK:   false,
			GuidancePath: "",
			GuidanceMode: "copy",
		}
	case "gemini-cli":
		p, _ := clients.GeminiSettingsPath()
		dir, _ := homeJoin(".gemini")
		return ClientLink{
			ID: "gemini-cli", Name: "Gemini CLI", Desc: "命令行助手 · ~/.gemini/settings.json · stdio",
			Config: "stdio", ConfigPath: p, Linked: clients.GeminiLinked(),
			Installed:    pathExists(p) || dirExists(dir),
			GuidanceOK:   false,
			GuidancePath: "",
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

// InstallClient 一键接入：签发 Token 并写入客户端配置
func (s *Service) InstallClient(id string, opts InstallOpts) (IssuedToken, error) {
	name := strings.TrimSpace(opts.TokenName)
	if name == "" {
		name = s.clientLinkOf(id).Name + " on " + time.Now().Format("Jan 2")
	}
	clientID := id
	switch id {
	case "claude-code", "cursor", "qoder", "windsurf", "gemini-cli":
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
	case "windsurf":
		ierr = s.installWindsurf(issued.Plaintext)
	case "gemini-cli":
		ierr = s.installGeminiCLI(issued.Plaintext)
	}
	if ierr != nil {
		_, _ = s.tokens.Revoke(issued.ID)
		return IssuedToken{}, ierr
	}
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
	case "windsurf":
		return s.uninstallWindsurf()
	case "gemini-cli":
		return s.uninstallGeminiCLI()
	default:
		return fmt.Errorf("未知客户端: %s", id)
	}
}

func (s *Service) installCursorPlain(plain string) error {
	path, err := cursorMCPPath()
	if err != nil {
		return err
	}
	return clients.UpsertServer(path, s.httpEntry(plain))
}

func (s *Service) uninstallCursor() error {
	path, err := cursorMCPPath()
	if err != nil {
		return err
	}
	_ = s.tokens.RevokeByClient("cursor")
	return clients.RemoveServer(path)
}

func (s *Service) installClaude(plain string) error {
	path, err := claudeJSONPath()
	if err != nil {
		return err
	}
	return clients.UpsertServer(path, s.stdioEntry(plain))
}

func (s *Service) uninstallClaude() error {
	path, err := claudeJSONPath()
	if err != nil {
		return err
	}
	_ = s.tokens.RevokeByClient("claude-code")
	_ = s.tokens.RevokeByClient("claude")
	return clients.RemoveServer(path)
}

func (s *Service) installWindsurf(plain string) error {
	path, err := clients.WindsurfMCPPath()
	if err != nil {
		return err
	}
	return clients.UpsertServer(path, s.httpEntry(plain))
}

func (s *Service) uninstallWindsurf() error {
	path, err := clients.WindsurfMCPPath()
	if err != nil {
		return err
	}
	_ = s.tokens.RevokeByClient("windsurf")
	return clients.RemoveServer(path)
}

func (s *Service) installGeminiCLI(plain string) error {
	path, err := clients.GeminiSettingsPath()
	if err != nil {
		return err
	}
	return clients.UpsertServer(path, s.stdioEntry(plain))
}

func (s *Service) uninstallGeminiCLI() error {
	path, err := clients.GeminiSettingsPath()
	if err != nil {
		return err
	}
	_ = s.tokens.RevokeByClient("gemini-cli")
	return clients.RemoveServer(path)
}
