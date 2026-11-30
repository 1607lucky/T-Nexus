package gate

import (
	"TNexus/mcp/policy"
	"TNexus/mcp/storekit"
)

// MetaAllow 元工具不吃策略，直接放行
func MetaAllow(kind string) *Verdict {
	if kind != policy.KindMeta {
		return nil
	}
	return &Verdict{Done: true, Reason: "元工具自动放行", ViaApprove: false}
}

// VaultLockedDeny 凭据库锁定时拒绝非元工具
func VaultLockedDeny(locked bool) *Verdict {
	if !locked {
		return nil
	}
	why := "凭据库已锁定，请先在 T-Nexus 解锁"
	return &Verdict{Done: true, Reason: why, Err: storekit.WrapErr("[denied]", why)}
}

// MultiSSHTopLevel ssh_exec_multi 顶层只拦致命/危险黑名单，其余分机独立过策略。
// 非该工具返回 nil；命中黑名单返回 blocked Verdict；否则 Done 放行。
func MultiSSHTopLevel(tool, preview string) *Verdict {
	if tool != "ssh_exec_multi" {
		return nil
	}
	if v := EvaluateHostHardBlocks(preview); v.Done {
		return &v
	}
	return &Verdict{Done: true, Reason: "分机独立过策略", ViaApprove: false}
}
