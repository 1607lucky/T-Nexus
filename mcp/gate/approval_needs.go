package gate

import (
	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"
)

// ApplyMutatingIntent 改动型工具必须填 intent，并强制进入审批。
// 返回非空 Verdict 表示应立即拒绝；否则就地改写 needs。
func ApplyMutatingIntent(needs *Needs, kind, intent string) *Verdict {
	if kind != policy.KindMutating {
		return nil
	}
	if intent == "" {
		why := "改动型操作必须填写 intent（给人审批看）"
		return &Verdict{Done: true, Reason: why, Err: storekit.WrapErr("[denied]", why)}
	}
	needs.Need = true
	needs.Why = JoinWhy(needs.Why, "改动型操作必须人工审批")
	return nil
}

// ApplyDBApprovalHints 数据库风险动作的审批动因（KEYS 过宽、写命令、无 WHERE）
func ApplyDBApprovalHints(needs *Needs, engine, tool, preview string) {
	if engine == "redis" {
		if policy.KeysTooBroad(preview) {
			needs.Need = true
			needs.Why = JoinWhy(needs.Why, "KEYS 模式过宽（如 *），强制人工审批")
		}
		if tool == "db_exec" {
			needs.Need = true
			needs.Why = JoinWhy(needs.Why, "Redis 写命令需按策略审批")
		}
		return
	}
	if tool == "db_exec" && policy.MutatingSQLMissingWhere(preview) {
		needs.Need = true
		needs.Why = JoinWhy(needs.Why, "UPDATE/DELETE 无 WHERE，强制人工审批")
	}
}
