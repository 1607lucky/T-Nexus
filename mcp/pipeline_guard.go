package mcp

import (
	"fmt"
	"os"
	"strings"
	"time"

	"TNexus/mcp/pipeline"
)

// recordPipelineGuard 平台保存/删除流水线后同步基线
func (s *Service) recordPipelineGuard(p Pipeline, removed bool) {
	if err := pipeline.RecordGuard(p, removed); err != nil {
		fmt.Fprintf(os.Stderr, "写入流水线完整性基线失败: %v\n", err)
	}
}

// applyPipelineGuards 给读出的流水线打上完整性状态
func (s *Service) applyPipelineGuards(list []Pipeline) []Pipeline {
	if len(list) == 0 {
		return list
	}
	data, exists := pipeline.ReadGuards()
	if !exists {
		pipeline.GuardRecordMu.Lock()
		if _, again := pipeline.ReadGuards(); again {
			pipeline.GuardRecordMu.Unlock()
			return s.applyPipelineGuards(list)
		}
		boot := pipelineGuardsData{Version: 1, Pipelines: map[string]pipelineGuardEntry{}}
		now := time.Now().Format(time.RFC3339)
		for _, p := range list {
			if strings.TrimSpace(p.ID) == "" {
				continue
			}
			boot.Pipelines[p.ID] = pipelineGuardEntry{
				Hash: pipelineFingerprint(p), AllowAIRun: p.AllowAIRun, ConfirmedAt: now,
			}
		}
		err := pipeline.WriteGuards(boot)
		pipeline.GuardRecordMu.Unlock()
		if err != nil {
			fmt.Fprintf(os.Stderr, "建立流水线完整性基线失败: %v\n", err)
			return list
		}
		s.audit.Append(AuditEntry{
			Source: "system", Caller: "pipeline-guard", Tool: "pipeline_guard",
			Result:   fmt.Sprintf("已为 %d 条流水线建立完整性基线；此后平台外的改动手改会被标记，需要人工确认", len(boot.Pipelines)),
			Decision: "auto", Reason: "guard-bootstrap",
		})
		return list
	}
	out := make([]Pipeline, 0, len(list))
	for _, p := range list {
		id := strings.TrimSpace(p.ID)
		entry, ok := data.Pipelines[id]
		yamlAllow := p.AllowAIRun
		switch {
		case id == "":
			p.Tampered = true
			p.AllowAIRun = false
		case !ok:
			p.Tampered = true
			p.AllowAIRun = false
			s.warnPipelineTampered(p, "基线里没有这条流水线的记录")
		case entry.Hash != pipelineFingerprint(p):
			p.Tampered = true
			p.AllowAIRun = false
			s.warnPipelineTampered(p, "定义与平台最后保存的内容不一致")
		default:
			p.AllowAIRun = entry.AllowAIRun && yamlAllow
		}
		out = append(out, p)
	}
	return out
}

func (s *Service) warnPipelineTampered(p Pipeline, why string) {
	if !pipeline.ShouldWarnTamper(p.ID, pipelineFingerprint(p)) {
		return
	}
	s.audit.Append(AuditEntry{
		Source: "system", Caller: "pipeline-guard", Tool: "pipeline_guard",
		Server: "", Params: clip(fmt.Sprintf("pipeline=%s name=%s", p.ID, p.Name), 500),
		Result:   fmt.Sprintf("流水线「%s」%s，已暂停 AI 运行授权；请在流水线页面确认改动", p.Name, why),
		Decision: "blocked", Reason: "pipeline-tampered",
	})
}

// ConfirmPipelineModification 人工确认平台外改动：把当前内容写回基线。
func (s *Service) ConfirmPipelineModification(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return wrapErr("[notfound]", "流水线 id 为空")
	}
	var target Pipeline
	found := false
	for _, p := range s.listPipelineRecords() {
		if p.ID == id {
			target = p
			found = true
			break
		}
	}
	if !found {
		return wrapErr("[notfound]", "流水线不存在: "+id)
	}
	pipeline.GuardRecordMu.Lock()
	data, _ := pipeline.ReadGuards()
	data.Pipelines[id] = pipelineGuardEntry{
		Hash:        pipelineFingerprint(target),
		AllowAIRun:  false,
		ConfirmedAt: time.Now().Format(time.RFC3339),
	}
	err := pipeline.WriteGuards(data)
	pipeline.GuardRecordMu.Unlock()
	if err != nil {
		return fmt.Errorf("写入流水线完整性基线失败: %w", err)
	}
	pipeline.ClearWarnPrefix(id)
	s.audit.Append(AuditEntry{
		Source: "ui", Caller: "pipeline-guard", Tool: "pipeline_guard", Server: "",
		Params:   clip("pipeline="+id, 200),
		Result:   fmt.Sprintf("人工确认流水线「%s」的平台外改动，已更新完整性基线；AI 运行授权仍为关闭", target.Name),
		Decision: "approved", Reason: "pipeline-confirmed",
	})
	s.emitPipelineChanged(id)
	return nil
}

func pipelineTamperError(p Pipeline) error {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = p.ID
	}
	return wrapErr("[denied]", "流水线「"+name+"」的定义在平台外被修改，已暂停运行；请先在流水线页面确认改动")
}
