package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	guidanceVersion = "tnexus-guidance-v1"
	guidanceBegin   = "<!-- TNEXUS:GUIDANCE:BEGIN -->"
	guidanceEnd     = "<!-- TNEXUS:GUIDANCE:END -->"
)

// GuidanceStatus 客户端规则写入状态
type GuidanceStatus struct {
	OK      bool   `json:"ok"`
	Stale   bool   `json:"stale"`
	Path    string `json:"path"`
	Version string `json:"version"`
}

func guidancePath(clientID string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch clientID {
	case "claude-code":
		return filepath.Join(home, ".claude", "CLAUDE.md"), nil
	case "cursor":
		return "", fmt.Errorf("Cursor 请使用复制规则弹窗")
	default:
		return "", fmt.Errorf("不支持的客户端: %s", clientID)
	}
}

func guidanceBody(serverAliases, dbAliases []string) string {
	var b strings.Builder
	b.WriteString(guidanceBegin)
	b.WriteString("\n")
	b.WriteString("<!-- version: ")
	b.WriteString(guidanceVersion)
	b.WriteString(" -->\n\n")
	b.WriteString(guidanceMarkdown(serverAliases, dbAliases))
	b.WriteString("\n")
	b.WriteString(guidanceEnd)
	b.WriteString("\n")
	return b.String()
}

func guidanceMarkdown(serverAliases, dbAliases []string) string {
	var b strings.Builder
	b.WriteString("# T-Nexus MCP 操作规则\n\n")
	b.WriteString("- 远程运维 / SSH / 数据库 / 查日志：**一律走 T-Nexus MCP 工具**，不要裸调系统 `ssh` / `scp` / 直连数据库客户端。\n")
	b.WriteString("- 永远先 `list_servers` / `list_databases`，`server` / `db` 参数只用返回的 **alias**。\n")
	b.WriteString("- 凭据明文你永远拿不到；输出里的 `[REDACTED:…]` 是脱敏占位，不要当密码用、不要反复重生成。\n")
	b.WriteString("- 遇到 `[approval]`：告知用户在 T-Nexus **审批**页放行，**不要疯狂重试**。\n")
	b.WriteString("- `[denied]` / `[blocked]`：换合规命令或请用户调 AI 策略/AI 权限；不要硬刚危险命令。\n")
	b.WriteString("- 写库用 `db_exec`（必填 intent）；只读用 `db_query`。未授予的 SQL/Redis 权限会被拒绝。\n")
	b.WriteString("- 装带密码的服务用 `install_with_secret`，不要 `ssh_exec` 里造密码并回显。\n")
	b.WriteString("- 技能循序披露：evaluate_skills（空 prompt=目录 / 有 prompt=匹配）→ get_skill(outline) → 必要时 get_skill(full)；禁止一次拉多个技能全文。\n")
	b.WriteString("- 可复用经验用 `save_skill`（不可覆盖内置名）；删除用 `delete_skill`。\n")
	if len(serverAliases) > 0 {
		b.WriteString("\n当前可见服务器别名：`")
		b.WriteString(strings.Join(serverAliases, "`, `"))
		b.WriteString("`\n")
	}
	if len(dbAliases) > 0 {
		b.WriteString("当前可见数据库别名：`")
		b.WriteString(strings.Join(dbAliases, "`, `"))
		b.WriteString("`\n")
	}
	return b.String()
}

func guidanceStatus(clientID string) GuidanceStatus {
	path, err := guidancePath(clientID)
	if err != nil || path == "" {
		return GuidanceStatus{}
	}
	st := GuidanceStatus{Path: path, Version: guidanceVersion}
	b, err := os.ReadFile(path)
	if err != nil {
		st.Stale = true
		return st
	}
	text := string(b)
	if !strings.Contains(text, guidanceBegin) || !strings.Contains(text, guidanceEnd) {
		st.Stale = true
		return st
	}
	if !strings.Contains(text, "version: "+guidanceVersion) {
		st.Stale = true
		return st
	}
	st.OK = true
	return st
}

func (s *Service) allServerAliases() []string {
	var out []string
	for _, srv := range s.listServerRecords() {
		if normalizePolicy(srv.AIPolicy) == PolicyDisabled {
			continue
		}
		if n := strings.TrimSpace(srv.Alias); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func (s *Service) allDatabaseAliases() []string {
	var out []string
	for _, db := range s.listDatabaseRecords() {
		if normalizePolicy(db.AIPolicy) == PolicyDisabled {
			continue
		}
		if n := strings.TrimSpace(db.Alias); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func (s *Service) aliasesForToken(t Token) (servers, dbs []string) {
	allS := s.allServerAliases()
	allD := s.allDatabaseAliases()
	if len(t.Servers) == 0 {
		servers = allS
	} else {
		allow := map[string]struct{}{}
		for _, a := range t.Servers {
			a = strings.TrimSpace(a)
			if a != "" {
				allow[strings.ToLower(a)] = struct{}{}
			}
		}
		for _, a := range allS {
			if _, ok := allow[strings.ToLower(a)]; ok {
				servers = append(servers, a)
			}
		}
	}
	if len(t.Databases) == 0 {
		dbs = allD
	} else {
		allow := map[string]struct{}{}
		for _, a := range t.Databases {
			a = strings.TrimSpace(a)
			if a != "" {
				allow[strings.ToLower(a)] = struct{}{}
			}
		}
		for _, a := range allD {
			if _, ok := allow[strings.ToLower(a)]; ok {
				dbs = append(dbs, a)
			}
		}
	}
	return servers, dbs
}

// GuidancePreview 预览规则文本（Cursor 复制用纯 Markdown）
func (s *Service) GuidancePreview(clientID string) string {
	servers, dbs := s.allServerAliases(), s.allDatabaseAliases()
	if clientID == "cursor" {
		for _, t := range s.tokens.List() {
			if strings.EqualFold(t.Client, "cursor") {
				servers, dbs = s.aliasesForToken(t)
				break
			}
		}
		return guidanceMarkdown(servers, dbs)
	}
	return guidanceBody(servers, dbs)
}

// WriteGuidance 向 Claude 等规则文件注入操作指引
func (s *Service) WriteGuidance(clientID string) (GuidanceStatus, error) {
	if clientID == "cursor" {
		return GuidanceStatus{}, fmt.Errorf("Cursor 请复制规则文本手动粘贴")
	}
	path, err := guidancePath(clientID)
	if err != nil {
		return GuidanceStatus{}, err
	}
	body := guidanceBody(s.allServerAliases(), s.allDatabaseAliases())
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return GuidanceStatus{}, err
	}
	var existing string
	if b, err := os.ReadFile(path); err == nil {
		existing = string(b)
		bak := path + ".tnexus.bak"
		_ = os.WriteFile(bak, b, 0644)
	}
	next := upsertGuidanceBlock(existing, body)
	tmp := path + ".tmp." + fmt.Sprintf("%d", time.Now().UnixNano())
	if err := os.WriteFile(tmp, []byte(next), 0644); err != nil {
		return GuidanceStatus{}, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return GuidanceStatus{}, err
	}
	return guidanceStatus(clientID), nil
}

func upsertGuidanceBlock(existing, block string) string {
	start := strings.Index(existing, guidanceBegin)
	end := strings.Index(existing, guidanceEnd)
	if start >= 0 && end > start {
		end += len(guidanceEnd)
		for end < len(existing) && (existing[end] == '\n' || existing[end] == '\r') {
			end++
		}
		return existing[:start] + block + existing[end:]
	}
	if strings.TrimSpace(existing) == "" {
		return block
	}
	return strings.TrimRight(existing, "\n") + "\n\n" + block
}
