package app

import (
	"context"
	"fmt"
	"strings"

	"TNexus/mcp"
)

// ListPipelines 列出全部流水线
func (a *App) ListPipelines() []mcp.Pipeline {
	if a.mcpSvc == nil {
		return []mcp.Pipeline{}
	}
	return a.mcpSvc.ListPipelines()
}

// GetPipeline 读取单条流水线
func (a *App) GetPipeline(id string) (mcp.Pipeline, error) {
	if a.mcpSvc == nil {
		return mcp.Pipeline{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.PipelineByID(id)
}

// GetPipelineYAML 导出流水线 YAML
func (a *App) GetPipelineYAML(id string) (string, error) {
	if a.mcpSvc == nil {
		return "", fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.PipelineYAML(id)
}

// SavePipeline 保存流水线（UI 编辑）
func (a *App) SavePipeline(in mcp.Pipeline) (mcp.Pipeline, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.Pipeline{}, err
	}
	if a.mcpSvc == nil {
		return mcp.Pipeline{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.SavePipeline(in)
}

// SavePipelineYAML 用 YAML 文本保存流水线（id 为空则新建）
func (a *App) SavePipelineYAML(text, id string) (mcp.Pipeline, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.Pipeline{}, err
	}
	if a.mcpSvc == nil {
		return mcp.Pipeline{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.SavePipelineYAML(text, id)
}

// DeletePipeline 删除流水线
func (a *App) DeletePipeline(id string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.DeletePipeline(id)
}

// ConfirmPipelineModification 人工确认流水线的平台外改动（重置完整性基线，不恢复 AI 运行授权）
func (a *App) ConfirmPipelineModification(id string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.ConfirmPipelineModification(id)
}

// ListPipelineGates 当前等待人工确认的流水线卡点
func (a *App) ListPipelineGates() []mcp.PipelineGateInfo {
	if a.mcpSvc == nil {
		return []mcp.PipelineGateInfo{}
	}
	return a.mcpSvc.ListPipelineGates()
}

// ResolvePipelineGate 对人工卡点点「继续」或「拒绝」
func (a *App) ResolvePipelineGate(runID string, allow bool, reason string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.ResolvePipelineGate(runID, allow, reason)
}

// RunPipeline 运行流水线（异步，返回运行快照）
func (a *App) RunPipeline(id string) (mcp.PipelineRun, error) {
	return a.runPipeline(id, nil)
}

// RunPipelineWithVars 用本次运行的临时变量覆盖运行流水线（不写回定义）
func (a *App) RunPipelineWithVars(id string, vars map[string]string) (mcp.PipelineRun, error) {
	return a.runPipeline(id, vars)
}

func (a *App) runPipeline(id string, vars map[string]string) (mcp.PipelineRun, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.PipelineRun{}, err
	}
	if a.mcpSvc == nil {
		return mcp.PipelineRun{}, fmt.Errorf("MCP 服务未初始化")
	}
	p, err := a.mcpSvc.PipelineByID(strings.TrimSpace(id))
	if err != nil {
		return mcp.PipelineRun{}, err
	}
	return a.mcpSvc.StartPipelineRunWithVars(context.Background(), p, "UI", "ui", vars)
}

// GetPipelineRun 读取运行详情
func (a *App) GetPipelineRun(runID string) (mcp.PipelineRun, error) {
	if a.mcpSvc == nil {
		return mcp.PipelineRun{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.GetPipelineRun(runID)
}

// ListPipelineRuns 运行历史摘要
func (a *App) ListPipelineRuns(pipelineID string, limit int) []mcp.PipelineRunSummary {
	if a.mcpSvc == nil {
		return []mcp.PipelineRunSummary{}
	}
	return a.mcpSvc.ListPipelineRuns(strings.TrimSpace(pipelineID), limit)
}

// CancelPipelineRun 取消运行
func (a *App) CancelPipelineRun(runID string) error {
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.CancelPipelineRun(runID)
}

// PreflightPipeline 运行前检查；deep=true 时额外拨测 SSH 端口与 S3 Bucket
func (a *App) PreflightPipeline(id string, deep bool) (mcp.PipelinePreflight, error) {
	if a.mcpSvc == nil {
		return mcp.PipelinePreflight{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.PreflightPipeline(context.Background(), id, deep)
}

// PreviewPipelineAudit 用审计记录里的参数还原流水线可视化预览（审计详情用）
func (a *App) PreviewPipelineAudit(tool, paramsJSON string) *mcp.PipelineApprovalPreview {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.PreviewPipelineAudit(tool, paramsJSON)
}

// PreviewAuditEntry 还原审计详情预览（命令/SQL/脚本/路径/流水线画布），按需调用
func (a *App) PreviewAuditEntry(tool, server, paramsJSON string) *mcp.AuditPreview {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.PreviewAuditEntry(tool, server, paramsJSON)
}
