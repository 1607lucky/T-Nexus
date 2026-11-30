package gate

import (
	"TNexus/mcp/policy"
	"TNexus/mcp/security"
)

// AssessRisk 是否高危：决定审批记忆能否命中，以及界面上的告警等级。
// pipeRisky 仅流水线工具有意义（展开后含 sudo/删库等）。
func AssessRisk(dbTool bool, engine, tool, preview string, pipeRisky bool) bool {
	if dbTool {
		if engine == "redis" {
			return tool == "db_exec" || policy.KeysTooBroad(preview)
		}
		return policy.MutatingSQLMissingWhere(preview) || tool == "db_exec"
	}
	isDanger := policy.ContainsSudo(preview)
	if hit, _ := security.SevereNeedsApproval(preview); hit {
		isDanger = true
	}
	if IsPipelineTool(tool) {
		isDanger = pipeRisky
	}
	return isDanger
}
