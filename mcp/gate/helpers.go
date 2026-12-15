package gate

import "strings"

// Verdict 策略闸门的单个判定结果。
// Done 为 false 表示「这一关没结论，交给下一关」，而不是「放行」。
type Verdict struct {
	Done       bool
	ViaApprove bool
	Reason     string
	Err        error
}

// Needs 累积「为什么需要人工审批」
type Needs struct {
	Need bool
	Why  string
}

// IsPipelineTool 流水线管理/运行工具：预览不做主机命令黑名单匹配
func IsPipelineTool(tool string) bool {
	switch tool {
	case "list_pipelines", "get_pipeline", "save_pipeline", "delete_pipeline",
		"run_pipeline", "get_pipeline_run", "list_pipeline_runs", "cancel_pipeline_run", "preflight_pipeline":
		return true
	default:
		return false
	}
}

// IsImportTool 资源导入工具（服务器/数据库批量登记）：预览不做主机命令黑名单匹配，且不走限时审批记忆
func IsImportTool(tool string) bool {
	switch tool {
	case "import_servers", "import_databases":
		return true
	default:
		return false
	}
}

// IsDBTool 数据库类工具
func IsDBTool(tool string) bool {
	switch tool {
	case "db_ping", "db_schemas", "db_tables", "db_describe", "db_query", "db_explain", "db_slow_queries", "db_index_advice", "db_exec":
		return true
	default:
		return false
	}
}

// ClassifyDecision 从错误文案归类审计 decision
func ClassifyDecision(msg string) string {
	switch {
	case strings.Contains(msg, "[blocked]"):
		return "blocked"
	case strings.Contains(msg, "[cancelled]"):
		return "cancelled"
	case strings.Contains(msg, "[timeout]"):
		return "timeout"
	case strings.Contains(msg, "[denied]"), strings.Contains(msg, "[approval]"), strings.Contains(msg, "[notfound]"):
		return "denied"
	default:
		return "error"
	}
}

// JoinWhy 拼接审批原因
func JoinWhy(a, b string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" {
		return b
	}
	if b == "" || strings.Contains(a, b) {
		return a
	}
	return a + "；" + b
}
