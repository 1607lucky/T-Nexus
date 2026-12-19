package app

import (
	"context"
	"fmt"
	"strings"

	"TNexus/mcp"
)

// ListPipelines 列出全部流水线
func (pl *PipelineAPI) ListPipelines() []mcp.Pipeline {
	if pl.app.mcpSvc == nil {
		return []mcp.Pipeline{}
	}
	return pl.app.mcpSvc.ListPipelines()
}

// GetPipeline 读取单条流水线
func (pl *PipelineAPI) GetPipeline(id string) (mcp.Pipeline, error) {
	if pl.app.mcpSvc == nil {
		return mcp.Pipeline{}, fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.PipelineByID(id)
}

// GetPipelineYAML 导出流水线 YAML
func (pl *PipelineAPI) GetPipelineYAML(id string) (string, error) {
	if pl.app.mcpSvc == nil {
		return "", fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.PipelineYAML(id)
}

// SavePipeline 保存流水线（UI 编辑）
func (pl *PipelineAPI) SavePipeline(in mcp.Pipeline) (mcp.Pipeline, error) {
	if err := pl.app.requireUnlocked(); err != nil {
		return mcp.Pipeline{}, err
	}
	if pl.app.mcpSvc == nil {
		return mcp.Pipeline{}, fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.SavePipeline(in)
}

// SavePipelineYAML 用 YAML 文本保存流水线（id 为空则新建）
func (pl *PipelineAPI) SavePipelineYAML(text, id string) (mcp.Pipeline, error) {
	if err := pl.app.requireUnlocked(); err != nil {
		return mcp.Pipeline{}, err
	}
	if pl.app.mcpSvc == nil {
		return mcp.Pipeline{}, fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.SavePipelineYAML(text, id)
}

// DeletePipeline 删除流水线
func (pl *PipelineAPI) DeletePipeline(id string) error {
	if err := pl.app.requireUnlocked(); err != nil {
		return err
	}
	if pl.app.mcpSvc == nil {
		return nil
	}
	return pl.app.mcpSvc.DeletePipeline(id)
}

// ConfirmPipelineModification 人工确认流水线的平台外改动（重置完整性基线，不恢复 AI 运行授权）
func (pl *PipelineAPI) ConfirmPipelineModification(id string) error {
	if err := pl.app.requireUnlocked(); err != nil {
		return err
	}
	if pl.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.ConfirmPipelineModification(id)
}

// ListPipelineGates 当前等待人工确认的流水线卡点
func (pl *PipelineAPI) ListPipelineGates() []mcp.PipelineGateInfo {
	if pl.app.mcpSvc == nil {
		return []mcp.PipelineGateInfo{}
	}
	return pl.app.mcpSvc.ListPipelineGates()
}

// ResolvePipelineGate 对人工卡点点「继续」或「拒绝」；vars 为卡点可编辑变量（仅继续时生效）
func (pl *PipelineAPI) ResolvePipelineGate(runID string, allow bool, reason string, vars map[string]string) error {
	if err := pl.app.requireUnlocked(); err != nil {
		return err
	}
	if pl.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.ResolvePipelineGate(runID, allow, reason, vars)
}

// RunPipeline 运行流水线（异步，返回运行快照）
func (pl *PipelineAPI) RunPipeline(id string) (mcp.PipelineRun, error) {
	return pl.app.runPipeline(id, nil)
}

// RunPipelineWithVars 用本次运行的临时变量覆盖运行流水线（不写回定义）
func (pl *PipelineAPI) RunPipelineWithVars(id string, vars map[string]string) (mcp.PipelineRun, error) {
	return pl.app.runPipeline(id, vars)
}

// ResumePipelineRun 从失败/取消运行的第一个未通过阶段续跑
func (pl *PipelineAPI) ResumePipelineRun(runID string) (mcp.PipelineRun, error) {
	if err := pl.app.requireUnlocked(); err != nil {
		return mcp.PipelineRun{}, err
	}
	if pl.app.mcpSvc == nil {
		return mcp.PipelineRun{}, fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.ResumePipelineRun(context.Background(), strings.TrimSpace(runID), "UI")
}

func (pl *PipelineAPI) runPipeline(id string, vars map[string]string) (mcp.PipelineRun, error) {
	if err := pl.app.requireUnlocked(); err != nil {
		return mcp.PipelineRun{}, err
	}
	if pl.app.mcpSvc == nil {
		return mcp.PipelineRun{}, fmt.Errorf("MCP 服务未初始化")
	}
	p, err := pl.app.mcpSvc.PipelineByID(strings.TrimSpace(id))
	if err != nil {
		return mcp.PipelineRun{}, err
	}
	return pl.app.mcpSvc.StartPipelineRunWithVars(context.Background(), p, "UI", "ui", vars)
}

// GetPipelineRun 读取运行详情
func (pl *PipelineAPI) GetPipelineRun(runID string) (mcp.PipelineRun, error) {
	if pl.app.mcpSvc == nil {
		return mcp.PipelineRun{}, fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.GetPipelineRun(runID)
}

// ListPipelineRuns 运行历史摘要
func (pl *PipelineAPI) ListPipelineRuns(pipelineID string, limit int) []mcp.PipelineRunSummary {
	if pl.app.mcpSvc == nil {
		return []mcp.PipelineRunSummary{}
	}
	return pl.app.mcpSvc.ListPipelineRuns(strings.TrimSpace(pipelineID), limit)
}

// CancelPipelineRun 取消运行
func (pl *PipelineAPI) CancelPipelineRun(runID string) error {
	if pl.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.CancelPipelineRun(runID)
}

// PreflightPipeline 运行前检查；deep=true 时额外拨测 SSH 端口与 S3 Bucket
func (pl *PipelineAPI) PreflightPipeline(id string, deep bool) (mcp.PipelinePreflight, error) {
	if pl.app.mcpSvc == nil {
		return mcp.PipelinePreflight{}, fmt.Errorf("MCP 服务未初始化")
	}
	return pl.app.mcpSvc.PreflightPipeline(context.Background(), id, deep)
}

// PreviewPipelineAudit 用审计记录里的参数还原流水线可视化预览（审计详情用）
func (pl *PipelineAPI) PreviewPipelineAudit(tool, paramsJSON string) *mcp.PipelineApprovalPreview {
	if pl.app.mcpSvc == nil {
		return nil
	}
	return pl.app.mcpSvc.PreviewPipelineAudit(tool, paramsJSON)
}

// PreviewAuditEntry 还原审计详情预览（命令/SQL/脚本/路径/流水线画布），按需调用
func (pl *PipelineAPI) PreviewAuditEntry(tool, server, paramsJSON string) *mcp.AuditPreview {
	if pl.app.mcpSvc == nil {
		return nil
	}
	return pl.app.mcpSvc.PreviewAuditEntry(tool, server, paramsJSON)
}
