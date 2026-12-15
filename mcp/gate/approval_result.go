package gate

import (
	"fmt"
	"strings"

	"TNexus/mcp/storekit"
)

// Rememberable 是否允许限时审批记忆命中（非高危、非流水线、非资源导入）
func Rememberable(rememberMins int, isDanger bool, tool string) bool {
	return rememberMins > 0 && !isDanger && !IsPipelineTool(tool) && !IsImportTool(tool)
}

// PendingNotifyTitle 审批积压通知标题
func PendingNotifyTitle(pending int) string {
	if pending >= 3 {
		return fmt.Sprintf("审批积压 %d 条", pending)
	}
	return "AI 正在等待审批"
}

// MemoryHitVerdict 限时记忆命中
func MemoryHitVerdict(approveWhy string) Verdict {
	return Verdict{Done: true, Reason: "限时审批记忆命中（" + approveWhy + "）"}
}

// WithRememberNote 在审批原因上追加「批准后 N 分钟免问」
func WithRememberNote(approveWhy string, mins int) string {
	return JoinWhy(approveWhy, fmt.Sprintf("批准后 %d 分钟内同类操作免问", mins))
}

// MapApprovalError 把审批 Hub 错误映射为闸门结论
func MapApprovalError(approveWhy string, aerr error) Verdict {
	if aerr == nil {
		return Verdict{}
	}
	msg := aerr.Error()
	if strings.Contains(msg, "超时") {
		return Verdict{Done: true, Reason: "denied_by_timeout", Err: storekit.WrapErr("[denied]", "审批超时，已自动拒绝")}
	}
	if strings.Contains(msg, "取消") {
		return Verdict{Done: true, Reason: approveWhy, Err: storekit.WrapErr("[cancelled]", strings.TrimPrefix(msg, "[approval] "))}
	}
	return Verdict{Done: true, Reason: approveWhy, Err: aerr}
}

// RejectVerdict 用户拒绝
func RejectVerdict(rejectReason string) Verdict {
	why := "用户拒绝了该操作"
	if rejectReason != "" {
		why = why + ": " + rejectReason
	}
	return Verdict{Done: true, Reason: why, Err: storekit.WrapErr("[denied]", why)}
}

// ApprovedVerdict 人工已批准
func ApprovedVerdict(approveWhy string) Verdict {
	return Verdict{Done: true, ViaApprove: true, Reason: approveWhy + " → 人工已批准"}
}
