package mcp

import (
	"fmt"
	"regexp"

	"TNexus/mcp/policy"
)

// MCP 的策略判定实现已移到 mcp/policy 子包：那一层是纯函数，不持有 Service、
// 不读写配置，可以脱离运行时单独测试。这里只保留包内沿用的名字做转发，
// 避免几十处调用点跟着改名、把一次结构调整摊成大面积改动。

const (
	PolicyDisabled  = policy.Disabled
	PolicyReadonly  = policy.Readonly
	PolicyApproval  = policy.Approval
	PolicyAllowlist = policy.Allowlist
	PolicyTrusted   = policy.Trusted
)

const (
	kindMeta     = policy.KindMeta
	kindReadonly = policy.KindReadonly
	kindMutating = policy.KindMutating
)

var toolKinds = policy.ToolKinds

func normalizePolicy(p string) string { return policy.Normalize(p) }

func lethalBlocked(cmd string) (bool, string) { return policy.LethalBlocked(cmd) }

func commandBlocked(cmd string) (bool, string) { return policy.CommandBlocked(cmd) }

// GateResult 档位判定结论
type GateResult = policy.GateResult

func policyDecide(policyName, kind, command string, allowlist []string) GateResult {
	return policy.Decide(policyName, kind, command, allowlist)
}

func commandAllowed(command string, allowlist []string) bool {
	return policy.CommandAllowed(command, allowlist)
}

func containsSudo(cmd string) bool { return policy.ContainsSudo(cmd) }

func pathBlocked(p string) bool { return policy.PathBlocked(p) }

func safePathChars(p string) bool { return policy.SafePathChars(p) }

func safeServiceName(name string) bool { return policy.SafeServiceName(name) }

// matchCustomDangerDetail 自定义危险规则来自本机设置，属于运行时配置，留在 mcp 包。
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
