package guidance

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	Version = "tnexus-guidance-v2"
	Begin   = "<!-- TNEXUS:GUIDANCE:BEGIN -->"
	End     = "<!-- TNEXUS:GUIDANCE:END -->"
)

// Mu 串行化规则文件读写
var Mu sync.Mutex

// AutoRefresh 控制是否在配置变更后自动同步规则（测试可关）
var AutoRefresh = true

// Status 客户端规则写入状态
type Status struct {
	OK      bool   `json:"ok"`
	Stale   bool   `json:"stale"`
	Path    string `json:"path"`
	Version string `json:"version"`
}

// PathFor 返回客户端规则文件路径
func PathFor(clientID string) (string, error) {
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

// SupportsFile 该客户端是否支持由本机直接写规则文件
func SupportsFile(clientID string) bool {
	switch clientID {
	case "claude-code":
		return true
	default:
		return false
	}
}

// Body 带标记的完整规则区块
func Body() string {
	var b strings.Builder
	b.WriteString(Begin)
	b.WriteString("\n")
	b.WriteString("<!-- version: ")
	b.WriteString(Version)
	b.WriteString(" -->\n\n")
	b.WriteString(Markdown())
	b.WriteString("\n")
	b.WriteString(End)
	b.WriteString("\n")
	return b.String()
}

// Markdown 规则正文（不含资源清单）
func Markdown() string {
	var b strings.Builder
	b.WriteString("# T-Nexus MCP 操作规则\n\n")
	b.WriteString("## 通用\n\n")
	b.WriteString("- 远程运维 / SSH / 数据库 / 查日志：**一律走 T-Nexus MCP 工具**，不要裸调系统 `ssh` / `scp` / 直连数据库客户端。\n")
	b.WriteString("- 开始前先 `nexus_ping` 确认连通。\n")
	b.WriteString("- **资源一律现场查，不要凭记忆或猜测**：服务器用 `list_servers`、数据库用 `list_databases`、流水线用 `list_pipelines`；`server` / `db` 等参数只用这些工具返回的 **alias**。\n")
	b.WriteString("- **导入服务器与数据库**：需要把服务器或数据库录入 T-Nexus 时，用 `import_servers` / `import_databases`（支持单条与批量、支持 `password_from_vault` 引用凭据库，必填 `intent` 并经人工审批）。新建默认 `approval` 且不授予 `sudo` / 数据库写权限；策略档位与细粒度权限只能由人在 T-Nexus 界面调整。\n")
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

// ExtractBlock 取出标记包围的规则区块
func ExtractBlock(text string) (string, bool) {
	start := strings.Index(text, Begin)
	if start < 0 {
		return "", false
	}
	end := strings.Index(text[start:], End)
	if end < 0 {
		return "", false
	}
	end = start + end + len(End)
	return text[start:end], true
}

// Normalize 归一化空白后比较
func Normalize(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// CheckStatus 判断已写入规则是否仍然准确
func CheckStatus(clientID string) Status {
	path, err := PathFor(clientID)
	if err != nil || path == "" {
		return Status{}
	}
	st := Status{Path: path, Version: Version}
	b, err := os.ReadFile(path)
	if err != nil {
		st.Stale = true
		return st
	}
	actual, ok := ExtractBlock(string(b))
	if !ok {
		st.Stale = true
		return st
	}
	if Normalize(actual) != Normalize(Body()) {
		st.Stale = true
		return st
	}
	st.OK = true
	return st
}

// UpsertBlock 替换或追加规则区块
func UpsertBlock(existing, block string) string {
	start := strings.Index(existing, Begin)
	end := strings.Index(existing, End)
	if start >= 0 && end > start {
		end += len(End)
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

// WriteFile 写入规则文件（调用方持锁）
func WriteFile(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	var existing string
	if b, err := os.ReadFile(path); err == nil {
		existing = string(b)
		_ = os.WriteFile(path+".tnexus.bak", b, 0644)
	}
	next := UpsertBlock(existing, body)
	tmp := path + ".tmp." + fmt.Sprintf("%d", time.Now().UnixNano())
	if err := os.WriteFile(tmp, []byte(next), 0644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
