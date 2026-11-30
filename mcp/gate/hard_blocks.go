package gate

import (
	"strings"

	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"
)

// EvaluateHostHardBlocks 主机命令/路径永久黑名单（流水线工具请勿调用）
func EvaluateHostHardBlocks(preview string) Verdict {
	if hit, why := policy.LethalBlocked(preview); hit {
		return Verdict{Done: true, Reason: why, Err: storekit.WrapErr("[blocked]", why)}
	}
	if hit, why := policy.CommandBlocked(preview); hit {
		return Verdict{Done: true, Reason: why, Err: storekit.WrapErr("[blocked]", why)}
	}
	if policy.PathBlocked(preview) {
		why := "命中敏感路径黑名单: " + strings.TrimSpace(preview)
		return Verdict{Done: true, Reason: why, Err: storekit.WrapErr("[blocked]", why)}
	}
	return Verdict{}
}

// IsBlockedVerdict 是否为永久拦截类结论（需发 blocked 通知）
func IsBlockedVerdict(v Verdict) bool {
	return v.Done && v.Err != nil && strings.Contains(v.Err.Error(), "[blocked]")
}
