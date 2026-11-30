package policy

// PipelineRemoteDenied MCP 触发的流水线远程任务是否被 AI 策略禁止。
// 返回 why 非空表示应拒绝。
func PipelineRemoteDenied(policyName, alias string) (why string) {
	switch Normalize(policyName) {
	case Disabled:
		return "服务器 " + alias + " 的 AI 策略为 disabled，流水线拒绝执行"
	case Readonly:
		return "服务器 " + alias + " 的 AI 策略为 readonly，禁止流水线执行远程命令"
	default:
		return ""
	}
}
