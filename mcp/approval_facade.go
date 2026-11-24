package mcp

import "TNexus/mcp/approve"

type (
	ApprovalItem        = approve.Item
	ApprovalRequest     = approve.Request
	ApprovalHub         = approve.Hub
	ApprovalForwarder   = approve.Forwarder
	ApprovalBatchResult = approve.BatchResult
	approvalDecision    = approve.Decision
	approvalMemory      = approve.Memory
)

func newApprovalHub() *ApprovalHub {
	h := approve.NewHub()
	h.SetToolDesc(toolDescription)
	return h
}

func newApprovalMemory() *approvalMemory { return approve.NewMemory() }

func memoryKey(tool, server, preview string) string {
	return approve.MemoryKey(tool, server, preview)
}

func intentFromParams(params any) string { return approve.IntentFromParams(params) }

func intentFromJSON(paramsJSON string) string { return approve.IntentFromJSON(paramsJSON) }

// ResolveApprovalBatch 逐条处理审批，不在第一个错误处中断
func (s *Service) ResolveApprovalBatch(ids []string, allow bool, reason string) ApprovalBatchResult {
	return approve.ResolveBatch(s.approvals, ids, allow, reason)
}

// approvalPipeline 从 Item.Pipeline（any）还原流水线预览
func approvalPipeline(item ApprovalItem) *PipelineApprovalPreview {
	if item.Pipeline == nil {
		return nil
	}
	if p, ok := item.Pipeline.(*PipelineApprovalPreview); ok {
		return p
	}
	return nil
}
