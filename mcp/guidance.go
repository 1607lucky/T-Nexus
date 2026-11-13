package mcp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	guidanceVersion = "tnexus-guidance-v2"
	guidanceBegin   = "<!-- TNEXUS:GUIDANCE:BEGIN -->"
	guidanceEnd     = "<!-- TNEXUS:GUIDANCE:END -->"
)

// guidanceMu 串行化规则文件读写：自动同步与手动写规则可能同时触发
var guidanceMu sync.Mutex

// guidanceAutoRefresh 控制是否在配置变更后自动同步规则。
// 测试里默认关闭，避免用例改写真实用户的 ~/.claude/CLAUDE.md。
var guidanceAutoRefresh = true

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

func guidanceBody() string {
	var b strings.Builder
	b.WriteString(guidanceBegin)
	b.WriteString("\n")
	b.WriteString("<!-- version: ")
	b.WriteString(guidanceVersion)
	b.WriteString(" -->\n\n")
	b.WriteString(guidanceMarkdown())
	b.WriteString("\n")
	b.WriteString(guidanceEnd)
	b.WriteString("\n")
	return b.String()
}

// guidanceMarkdown 规则正文只写「怎么用」，不写「有哪些」。
// 服务器/数据库/S3/流水线清单属于实时数据：它们受 token 授权范围限制、
// 随时增删改，写进规则文件既会立刻过期，也会把资源拓扑泄漏到客户端配置文件里。
// 所以这里一律要求 AI 用工具现查。
func guidanceMarkdown() string {
	var b strings.Builder
	b.WriteString("# T-Nexus MCP 操作规则\n\n")
	b.WriteString("## 通用\n\n")
	b.WriteString("- 远程运维 / SSH / 数据库 / 查日志：**一律走 T-Nexus MCP 工具**，不要裸调系统 `ssh` / `scp` / 直连数据库客户端。\n")
	b.WriteString("- 开始前先 `nexus_ping` 确认连通。\n")
	b.WriteString("- **资源一律现场查，不要凭记忆或猜测**：服务器用 `list_servers`、数据库用 `list_databases`、流水线用 `list_pipelines`；`server` / `db` 等参数只用这些工具返回的 **alias**。\n")
	b.WriteString("- 只有当前 token 被授权的资源才会出现在列表里；列表为空说明没有权限，不要尝试猜别名绕过。\n")
	b.WriteString("- 看清 `os` 与数据库引擎再选命令：Windows 用 PowerShell/cmd，SQL 方言按 `db_schemas` / `db_describe` 给出的信息来。\n")
	b.WriteString("- 凭据明文你永远拿不到；输出里的 `[REDACTED:…]` 是脱敏占位，不要当密码用、不要反复重生成。\n")
	b.WriteString("\n## 错误与审批\n\n")
	b.WriteString("- `[approval]`：告知用户在 T-Nexus **审批**页放行，**不要疯狂重试**；超过审批时限会失效，需要重新发起。\n")
	b.WriteString("- `[denied]` / `[blocked]`：换合规命令，或请用户在 T-Nexus 调整 AI 策略 / AI 权限；不要硬刚危险命令。\n")
	b.WriteString("- `[timeout]` / `[notfound]` / `[cancelled]`：按字面含义处理，不要当成网络抖动反复重试。\n")
	b.WriteString("\n## 写操作\n\n")
	b.WriteString("- 写库用 `db_exec`（必填 intent）；只读用 `db_query`，执行计划用 `db_explain`，慢查询用 `db_slow_queries`，索引建议用 `db_index_advice`。未授予的 SQL / Redis 权限会被拒绝。\n")
	b.WriteString("- 装带密码的服务用 `install_with_secret`，不要 `ssh_exec` 里造密码并回显；写凭据文件用 `write_from_vault`，写普通文件用 `sftp_write` / `sftp_upload`。\n")
	b.WriteString("\n## 流水线\n\n")
	b.WriteString("- `list_pipelines` → `get_pipeline` → `run_pipeline`（需 intent；人已开启「允许 AI 运行」则免审批，否则不可运行）→ `get_pipeline_run` / `list_pipeline_runs` 看状态与日志。\n")
	b.WriteString("- `save_pipeline` 新建或更新，`delete_pipeline` 删除（仍须审批）；`cancel_pipeline_run` 取消运行。\n")
	b.WriteString("- 「是否允许 AI 运行」**只有人能在界面开启**：开启后 `run_pipeline` 免审批、也不受服务器安全档位影响；`save_pipeline` / `delete_pipeline` 仍须审批。`save_pipeline` 不接受该参数、也不采纳 yaml 里的 `allowAIRun`；保存成功即关闭该授权（AI 改过就要人工重新确认），新建一律关闭。被拒时请用户去流水线配置开启，不要改写 yaml 反复重试。\n")
	b.WriteString("\n## 技能\n\n")
	b.WriteString("- 循序披露：`evaluate_skills`（空 prompt = 短目录 / 有 prompt = 匹配摘要）→ `get_skill(outline)` → 必要时 `get_skill(full)`；禁止一次拉多个技能全文。\n")
	b.WriteString("- 可复用经验用 `save_skill`（不可覆盖内置名）；删除用 `delete_skill`。\n")
	return b.String()
}

// extractGuidanceBlock 取出文件里由标记包围的规则区块；没有标记返回 false
func extractGuidanceBlock(text string) (string, bool) {
	start := strings.Index(text, guidanceBegin)
	if start < 0 {
		return "", false
	}
	end := strings.Index(text[start:], guidanceEnd)
	if end < 0 {
		return "", false
	}
	end = start + end + len(guidanceEnd)
	return text[start:end], true
}

// normalizeGuidance 归一化空白后比较：只关心内容差异，
// 行尾空格、换行风格、块首尾空行都不应该算「规则过时」
func normalizeGuidance(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// guidanceStatus 判断已写入的规则是否仍然准确。
// 规则正文是固定文本，不含资源清单，所以过时只可能来自：区块缺失、正文被改动、
// 或应用升级后规则模板变了。这里直接比对内容，比只看版本号更可靠。
func (s *Service) guidanceStatus(clientID string) GuidanceStatus {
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
	actual, ok := extractGuidanceBlock(string(b))
	if !ok {
		st.Stale = true
		return st
	}
	expected := guidanceBody()
	if normalizeGuidance(actual) != normalizeGuidance(expected) {
		st.Stale = true
		return st
	}
	st.OK = true
	return st
}

// refreshGuidance 把已接入客户端的规则同步到最新内容。
// 正文不含资源清单，唯一会过时的原因是应用升级后模板发生变化，
// 所以只在启动时调用；仅在内容不一致时重写，避免无谓改动用户的 CLAUDE.md。
func (s *Service) refreshGuidance() {
	if s == nil || !guidanceAutoRefresh {
		return
	}
	for _, id := range []string{"claude-code"} {
		if !claudeLinked() {
			continue
		}
		if !s.guidanceStatus(id).Stale {
			continue
		}
		_, _ = s.WriteGuidance(id)
	}
}

// GuidancePreview 预览规则文本（复制粘贴用纯 Markdown）
// 规则里不含任何资源清单，因此不同 token / 不同客户端拿到的都是同一份正文
func (s *Service) GuidancePreview(clientID string) string {
	if supportsGuidanceFile(clientID) {
		return guidanceBody()
	}
	return guidanceMarkdown()
}

// supportsGuidanceFile 该客户端是否支持由 T-Nexus 直接写规则文件
func supportsGuidanceFile(clientID string) bool {
	switch clientID {
	case "claude-code":
		return true
	default:
		return false
	}
}

// WriteGuidance 向 Claude 等规则文件注入操作指引
func (s *Service) WriteGuidance(clientID string) (GuidanceStatus, error) {
	if !supportsGuidanceFile(clientID) {
		link := s.clientLinkOf(clientID)
		if link.ID != clientID {
			return GuidanceStatus{}, fmt.Errorf("不支持的客户端: %s", clientID)
		}
		return GuidanceStatus{}, fmt.Errorf("%s 请复制规则文本手动粘贴", link.Name)
	}
	path, err := guidancePath(clientID)
	if err != nil {
		return GuidanceStatus{}, err
	}
	guidanceMu.Lock()
	defer guidanceMu.Unlock()
	body := guidanceBody()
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
	return s.guidanceStatus(clientID), nil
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
