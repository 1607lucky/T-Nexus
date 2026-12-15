// Package policy 存放 MCP 工具调用的纯策略判定：档位、黑白名单、风险分类。
//
// 这里的函数不持有 Service、不读写配置、不发通知，只做「输入 → 结论」的纯函数，
// 因此可以脱离 MCP 运行时单独测试。需要落审计、发通知的编排留在 mcp 包。
package policy

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const (
	Disabled  = "disabled"
	Readonly  = "readonly"
	Approval  = "approval"
	Allowlist = "allowlist"
	Trusted   = "trusted"
)

const (
	KindMeta     = "meta"
	KindReadonly = "readonly"
	KindMutating = "mutating"
)

// ToolKinds 工具名 → 操作类型。改动型工具一律要人工审批，元工具则完全不吃策略。
var ToolKinds = map[string]string{
	"nexus_ping":               KindMeta,
	"list_servers":             KindMeta,
	"evaluate_skills":          KindMeta,
	"get_skill":                KindMeta,
	"save_skill":               KindMutating,
	"delete_skill":             KindMutating,
	"list_installed_services":  KindMeta,
	"list_databases":           KindMeta,
	"system_info":              KindReadonly,
	"disk_usage":               KindReadonly,
	"port_check":               KindReadonly,
	"service_status":           KindReadonly,
	"tail_log":                 KindReadonly,
	"sftp_list":                KindReadonly,
	"sftp_read":                KindReadonly,
	"db_ping":                  KindReadonly,
	"db_schemas":               KindReadonly,
	"db_tables":                KindReadonly,
	"db_describe":              KindReadonly,
	"db_query":                 KindReadonly,
	"db_explain":               KindReadonly,
	"db_slow_queries":          KindReadonly,
	"db_index_advice":          KindReadonly,
	"ssh_exec":                 KindMutating,
	"ssh_exec_script":          KindMutating,
	"ssh_exec_multi":           KindMutating,
	"sftp_write":               KindMutating,
	"sftp_upload":              KindMutating,
	"save_credential":          KindMutating,
	"delete_installed_service": KindMutating,
	"import_servers":           KindMutating,
	"import_databases":         KindMutating,
	"write_from_vault":         KindMutating,
	"install_with_secret":      KindMutating,
	"db_exec":                  KindMutating,
	"demo_mutate":              KindMutating,
	"list_pipelines":           KindReadonly,
	"get_pipeline":             KindReadonly,
	"get_pipeline_run":         KindReadonly,
	"list_pipeline_runs":       KindReadonly,
	"save_pipeline":            KindMutating,
	"delete_pipeline":          KindMutating,
	"run_pipeline":             KindMutating,
	"cancel_pipeline_run":      KindMeta,
	"preflight_pipeline":       KindReadonly,
	"s3_presign":               KindReadonly,
}

// Normalize 归一档位；未知值按 trusted 处理（与历史行为一致）。
func Normalize(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case Disabled, Readonly, Approval, Allowlist, Trusted:
		return strings.ToLower(strings.TrimSpace(p))
	default:
		return Trusted
	}
}

// CommandRule 一条命令正则规则
type CommandRule struct {
	Re  *regexp.Regexp
	Why string
}

// lethalCommandRules 永久拦截（任何档位，含 trusted）
var lethalCommandRules = []CommandRule{
	{regexp.MustCompile(`(?i)rm\s+(-[a-zA-Z]*f[a-zA-Z]*|--force).*/(\s|$)`), "命中致命黑名单: rm -rf /"},
	{regexp.MustCompile(`(?i)rm\s+-[a-zA-Z]*r[a-zA-Z]*f[a-zA-Z]*\s+(/|/\*|/\s+\*)`), "命中致命黑名单: rm -rf /"},
	{regexp.MustCompile(`(?i)mkfs(\.\w+)?\s`), "命中致命黑名单: mkfs"},
	{regexp.MustCompile(`(?i)dd\s+.*\bof=/dev/`), "命中致命黑名单: dd of=/dev"},
	{regexp.MustCompile(`:\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}\s*;`), "命中致命黑名单: fork bomb"},
	{regexp.MustCompile(`(?i)\bDROP\s+(DATABASE|SCHEMA)\b`), "命中致命黑名单: DROP DATABASE"},
	{regexp.MustCompile(`(?i)\bFLUSHALL\b`), "命中致命黑名单: FLUSHALL"},
	{regexp.MustCompile(`(?i)docker\s+system\s+prune\s+-a\s+--volumes`), "命中致命黑名单: docker prune volumes"},
	{regexp.MustCompile(`(?i)\bkubeadm\s+reset\b`), "命中致命黑名单: kubeadm reset"},
	{regexp.MustCompile(`(?i)\bpg_resetwal\b`), "命中致命黑名单: pg_resetwal"},
}

// LethalBlocked 永久黑名单：命中即拒，不给审批机会。
func LethalBlocked(cmd string) (bool, string) {
	s := strings.TrimSpace(cmd)
	if s == "" {
		return false, ""
	}
	for _, r := range lethalCommandRules {
		if r.Re.MatchString(s) {
			return true, r.Why
		}
	}
	return false, ""
}

// dangerCommandRules → CommandBlocked（永久拦）
var dangerCommandRules = []CommandRule{
	{regexp.MustCompile(`(?i)rm\s+(-[a-zA-Z]*f[a-zA-Z]*|--force).*/\s*$`), "命中危险黑名单: rm -rf /"},
	{regexp.MustCompile(`(?i)rm\s+-[a-zA-Z]*r[a-zA-Z]*f[a-zA-Z]*\s+(/|/\*|/\s+\*)`), "命中危险黑名单: rm -rf /"},
	{regexp.MustCompile(`(?i)rm\s+-[a-zA-Z]*f[a-zA-Z]*r[a-zA-Z]*\s+(/|/\*)`), "命中危险黑名单: rm -rf /"},
	{regexp.MustCompile(`(?i)mkfs(\.\w+)?\s`), "命中危险黑名单: mkfs"},
	{regexp.MustCompile(`(?i)dd\s+.*\bof=/dev/`), "命中危险黑名单: dd of=/dev"},
	{regexp.MustCompile(`:\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}\s*;`), "命中危险黑名单: fork bomb"},
	{regexp.MustCompile(`(?i)\b(shutdown|poweroff|halt|init\s+0)\b`), "命中危险黑名单: 关机/断电"},
	{regexp.MustCompile(`(?i)\bmkfs\b`), "命中危险黑名单: mkfs"},
	{regexp.MustCompile(`(?i)>\s*/dev/sd[a-z]`), "命中危险黑名单: 覆写块设备"},
	{regexp.MustCompile(`(?i)chmod\s+(-R\s+)?777\s+/`), "命中危险黑名单: chmod 777 /"},
	{regexp.MustCompile(`(?i)chown\s+-R\s+[^\s]+\s+/(\s|$)`), "命中危险黑名单: chown -R … /"},
	{regexp.MustCompile(`(?i)\b(wipefs|sgdisk|parted)\b.*\s/dev/`), "命中危险黑名单: 分区/擦除磁盘"},
	{regexp.MustCompile(`(?i)curl\s+[^\n]*\|\s*(ba)?sh`), "命中危险黑名单: curl|sh 管道执行"},
	{regexp.MustCompile(`(?i)wget\s+[^\n]*\|\s*(ba)?sh`), "命中危险黑名单: wget|sh 管道执行"},
	{regexp.MustCompile(`(?i)\bDROP\s+(DATABASE|SCHEMA)\b`), "命中危险黑名单: DROP DATABASE/SCHEMA"},
	{regexp.MustCompile(`(?i)\bTRUNCATE\s+(TABLE\s+)?`), "命中危险黑名单: TRUNCATE"},
	{regexp.MustCompile(`(?i)\bFLUSHALL\b`), "命中危险黑名单: FLUSHALL"},
	{regexp.MustCompile(`(?i)\bFLUSHDB\b`), "命中危险黑名单: FLUSHDB"},
}

// CommandBlocked 危险命令黑名单：同样永久拦截。
func CommandBlocked(cmd string) (bool, string) {
	s := strings.TrimSpace(cmd)
	if s == "" {
		return false, ""
	}
	for _, rule := range dangerCommandRules {
		if rule.Re.MatchString(s) {
			return true, rule.Why
		}
	}
	return false, ""
}

// LethalCommandRules 永久拦截规则（只读展示用）
func LethalCommandRules() []CommandRule {
	return append([]CommandRule{}, lethalCommandRules...)
}

// DangerCommandRules 危险命令规则（只读展示用）
func DangerCommandRules() []CommandRule {
	return append([]CommandRule{}, dangerCommandRules...)
}

// GateResult 档位判定的结论
type GateResult struct {
	Allow        bool
	Decision     string
	Reason       string
	Prefix       string
	NeedsApprove bool
}

// Decide 按档位给出结论：放行、需审批，或直接拒绝。
func Decide(policyName, kind, command string, allowlist []string) GateResult {
	policyName = Normalize(policyName)
	if kind == KindMeta {
		return GateResult{Allow: true, Decision: "auto", Reason: "元工具自动放行"}
	}
	switch policyName {
	case Disabled:
		return GateResult{Decision: "denied", Prefix: "[denied]", Reason: "该服务器当前 AI 策略为 disabled"}
	case Readonly:
		if kind == KindMutating {
			return GateResult{Decision: "denied", Prefix: "[denied]", Reason: "readonly 档禁止改动型操作"}
		}
		return GateResult{Allow: true, Decision: "auto", Reason: "readonly 档只读工具自动放行"}
	case Approval:
		// approval 档所有非元工具（含只读）均需审批
		return GateResult{NeedsApprove: true, Prefix: "[approval]", Reason: "approval 档：该操作需人工审批"}
	case Allowlist:
		// 产品硬规则：改动型一律审批；白名单仅作用于只读/探测类
		if kind == KindMutating {
			return GateResult{NeedsApprove: true, Prefix: "[approval]", Reason: "改动型操作必须人工审批"}
		}
		if CommandAllowed(command, allowlist) {
			return GateResult{Allow: true, Decision: "auto", Reason: "allowlist 正则命中，自动放行"}
		}
		return GateResult{NeedsApprove: true, Prefix: "[approval]", Reason: "allowlist 未命中，升级审批"}
	default:
		// trusted：只读可 auto；改动型仍必须人工审批（含 armed 由上层再强制）
		if kind == KindMutating {
			return GateResult{NeedsApprove: true, Prefix: "[approval]", Reason: "改动型操作必须人工审批"}
		}
		return GateResult{Allow: true, Decision: "auto", Reason: "trusted 档只读工具自动放行"}
	}
}

// CommandAllowed allowlist 支持前缀与正则两种写法
func CommandAllowed(command string, allowlist []string) bool {
	cmd := strings.TrimSpace(command)
	if cmd == "" || len(allowlist) == 0 {
		return false
	}
	for _, a := range allowlist {
		a = strings.TrimSpace(a)
		if a == "" {
			continue
		}
		if strings.HasPrefix(cmd, a) {
			return true
		}
		if re, err := regexp.Compile(a); err == nil && re.MatchString(cmd) {
			return true
		}
	}
	return false
}

var reSudo = regexp.MustCompile(`(?:^|[;&|` + "`" + `(\s])sudo(?:\s|$)`)

// ContainsSudo 命令里是否出现 sudo（含管道/子shell 场景）
func ContainsSudo(cmd string) bool {
	return reSudo.MatchString(cmd)
}

// PathBlocked 敏感路径：密钥、凭据、系统账号文件等
func PathBlocked(p string) bool {
	n := strings.TrimSpace(p)
	if n == "" {
		return false
	}
	low := strings.ToLower(n)
	base := strings.ToLower(filepath.Base(n))
	for _, b := range []string{"/etc/shadow", "/etc/sudoers", "/etc/passwd"} {
		if low == b {
			return true
		}
	}
	if strings.Contains(low, "/etc/sudoers.d/") {
		return true
	}
	if strings.HasPrefix(low, "/boot/") || low == "/boot" {
		return true
	}
	if strings.Contains(low, "/.ssh/") || strings.HasSuffix(low, "/.ssh") {
		return true
	}
	for _, ext := range []string{".pem", ".key", ".env", ".p12", ".pfx"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	return false
}

// SafePathChars 只允许常见路径字符，避免拼进 shell 时被注入
func SafePathChars(p string) bool {
	if p == "" {
		return true
	}
	for _, r := range p {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		switch r {
		case '/', '.', '_', '-', '+', '~', ':':
			continue
		default:
			return false
		}
	}
	return true
}

var reServiceName = regexp.MustCompile(`^[A-Za-z0-9._\-@]+$`)

// SafeServiceName 服务名只允许字母数字与 . _ - @
func SafeServiceName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 128 {
		return false
	}
	return reServiceName.MatchString(name)
}
