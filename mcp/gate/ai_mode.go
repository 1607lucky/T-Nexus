package gate

import (
	"strings"
	"time"

	"TNexus/mcp/settings"
)

// EvaluateGlobalAI 根据全局 AI 模式判定是否允许非元工具调用。
// envMode 非空时覆盖 settings 中的模式（如 TNEXUS_AI_MODE）。
func EvaluateGlobalAI(st settings.Settings, envMode string, now time.Time) (ok bool, decision, reason string) {
	mode := strings.ToLower(strings.TrimSpace(st.AIMode))
	if mode == "" {
		mode = settings.AIModeNormal
	}
	if env := strings.ToLower(strings.TrimSpace(envMode)); env != "" {
		mode = env
	}
	if st.EmergencyStop || mode == settings.AIModeEmergency {
		return false, "denied", "全局紧急停止：拒绝所有非元工具 AI 调用"
	}
	if mode == settings.AIModeArmed {
		if st.ArmedUntil == "" {
			return true, "auto", "全局限时放行（未设到期时间）"
		}
		until, err := time.Parse(time.RFC3339, st.ArmedUntil)
		if err != nil || now.After(until) {
			return false, "denied", "全局限时放行已过期"
		}
		return true, "auto", "全局限时放行至 " + until.Format("2006-01-02 15:04:05")
	}
	return true, "", ""
}

// ArmedBypassActive 全局限时放行是否生效（紧急停止下永不生效）
func ArmedBypassActive(st settings.Settings, now time.Time) bool {
	if st.EmergencyStop || strings.ToLower(st.AIMode) != settings.AIModeArmed {
		return false
	}
	if t, ok := st.ArmedUntilTime(); ok {
		return now.Before(t)
	}
	return st.ArmedUntil == ""
}

// ApprovalTimeout 将秒数夹到 [30, 3600]，默认 300
func ApprovalTimeout(sec int) time.Duration {
	if sec <= 0 {
		sec = 300
	}
	if sec < 30 {
		sec = 30
	}
	if sec > 3600 {
		sec = 3600
	}
	return time.Duration(sec) * time.Second
}
