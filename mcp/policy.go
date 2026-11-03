package mcp

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const (
	PolicyDisabled  = "disabled"
	PolicyReadonly  = "readonly"
	PolicyApproval  = "approval"
	PolicyAllowlist = "allowlist"
	PolicyTrusted   = "trusted"
)

const (
	kindMeta     = "meta"
	kindReadonly = "readonly"
	kindMutating = "mutating"
)

var toolKinds = map[string]string{
	"nexus_ping":               kindMeta,
	"list_servers":             kindMeta,
	"evaluate_skills":          kindMeta,
	"get_skill":                kindMeta,
	"save_skill":               kindMutating,
	"delete_skill":             kindMutating,
	"list_installed_services":  kindMeta,
	"list_databases":           kindMeta,
	"system_info":              kindReadonly,
	"disk_usage":               kindReadonly,
	"port_check":               kindReadonly,
	"service_status":           kindReadonly,
	"tail_log":                 kindReadonly,
	"sftp_list":                kindReadonly,
	"sftp_read":                kindReadonly,
	"db_ping":                  kindReadonly,
	"db_schemas":               kindReadonly,
	"db_tables":                kindReadonly,
	"db_describe":              kindReadonly,
	"db_query":                 kindReadonly,
	"db_explain":               kindReadonly,
	"db_slow_queries":          kindReadonly,
	"db_index_advice":          kindReadonly,
	"ssh_exec":                 kindMutating,
	"ssh_exec_script":          kindMutating,
	"ssh_exec_multi":           kindMutating,
	"sftp_write":               kindMutating,
	"sftp_upload":              kindMutating,
	"save_credential":          kindMutating,
	"delete_installed_service": kindMutating,
	"write_from_vault":         kindMutating,
	"install_with_secret":      kindMutating,
	"db_exec":                  kindMutating,
	"demo_mutate":              kindMutating,
	"list_pipelines":           kindReadonly,
	"get_pipeline":             kindReadonly,
	"get_pipeline_run":         kindReadonly,
	"list_pipeline_runs":       kindReadonly,
	"save_pipeline":            kindMutating,
	"delete_pipeline":          kindMutating,
	"run_pipeline":             kindMutating,
	"cancel_pipeline_run":      kindMeta,
	"preflight_pipeline":       kindReadonly,
	"s3_presign":               kindReadonly,
}

func normalizePolicy(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case PolicyDisabled, PolicyReadonly, PolicyApproval, PolicyAllowlist, PolicyTrusted:
		return strings.ToLower(strings.TrimSpace(p))
	default:
		return PolicyTrusted
	}
}

// lethalCommandRules 永久拦截（任何档位，含 trusted）
var lethalCommandRules = []struct {
	re  *regexp.Regexp
	why string
}{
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

func lethalBlocked(cmd string) (bool, string) {
	s := strings.TrimSpace(cmd)
	if s == "" {
		return false, ""
	}
	for _, r := range lethalCommandRules {
		if r.re.MatchString(s) {
			return true, r.why
		}
	}
	return false, ""
}

// dangerCommandRules → commandBlocked（永久拦，）
var dangerCommandRules = []struct {
	re  *regexp.Regexp
	why string
}{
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

func commandBlocked(cmd string) (bool, string) {
	s := strings.TrimSpace(cmd)
	if s == "" {
		return false, ""
	}
	for _, rule := range dangerCommandRules {
		if rule.re.MatchString(s) {
			return true, rule.why
		}
	}
	return false, ""
}

type GateResult struct {
	Allow        bool
	Decision     string
	Reason       string
	Prefix       string
	NeedsApprove bool
}

func policyDecide(policy, kind, command string, allowlist []string) GateResult {
	policy = normalizePolicy(policy)
	if kind == kindMeta {
		return GateResult{Allow: true, Decision: "auto", Reason: "元工具自动放行"}
	}
	switch policy {
	case PolicyDisabled:
		return GateResult{Decision: "denied", Prefix: "[denied]", Reason: "该服务器当前 AI 策略为 disabled"}
	case PolicyReadonly:
		if kind == kindMutating {
			return GateResult{Decision: "denied", Prefix: "[denied]", Reason: "readonly 档禁止改动型操作"}
		}
		return GateResult{Allow: true, Decision: "auto", Reason: "readonly 档只读工具自动放行"}
	case PolicyApproval:
		// approval 档所有非元工具（含只读）均需审批
		return GateResult{NeedsApprove: true, Prefix: "[approval]", Reason: "approval 档：该操作需人工审批"}
	case PolicyAllowlist:
		// 产品硬规则：改动型一律审批；白名单仅作用于只读/探测类
		if kind == kindMutating {
			return GateResult{NeedsApprove: true, Prefix: "[approval]", Reason: "改动型操作必须人工审批"}
		}
		if commandAllowed(command, allowlist) {
			return GateResult{Allow: true, Decision: "auto", Reason: "allowlist 正则命中，自动放行"}
		}
		return GateResult{NeedsApprove: true, Prefix: "[approval]", Reason: "allowlist 未命中，升级审批"}
	default:
		// trusted：只读可 auto；改动型仍必须人工审批（含 armed 由 gate 再强制）
		if kind == kindMutating {
			return GateResult{NeedsApprove: true, Prefix: "[approval]", Reason: "改动型操作必须人工审批"}
		}
		return GateResult{Allow: true, Decision: "auto", Reason: "trusted 档只读工具自动放行"}
	}
}

func commandAllowed(command string, allowlist []string) bool {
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

func containsSudo(cmd string) bool {
	re := regexp.MustCompile(`(?:^|[;&|` + "`" + `(\s])sudo(?:\s|$)`)
	return re.MatchString(cmd)
}

func pathBlocked(p string) bool {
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

func safePathChars(p string) bool {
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

func safeServiceName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 128 {
		return false
	}
	re := regexp.MustCompile(`^[A-Za-z0-9._\-@]+$`)
	return re.MatchString(name)
}

func matchCustomDangerDetail(cmd string) string {
	st := loadSettings()
	for _, p := range st.CustomDangerPatterns {
		re, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		if re.MatchString(cmd) {
			return fmt.Sprintf("命中自定义危险规则（需审批）: %s", p)
		}
	}
	return ""
}
