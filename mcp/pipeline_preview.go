package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type approvedPipelineRun struct {
	fingerprint string
	at          time.Time
}

// rememberApprovedRun 记录审批通过时的流水线指纹
func (s *Service) rememberApprovedRun(id, fingerprint string) {
	if id == "" || fingerprint == "" {
		return
	}
	s.pipelineApprovalMu.Lock()
	defer s.pipelineApprovalMu.Unlock()
	if s.approvedRuns == nil {
		s.approvedRuns = map[string]approvedPipelineRun{}
	}
	// 顺手清理 10 分钟前的记录，避免长期占用
	for k, v := range s.approvedRuns {
		if time.Since(v.at) > 10*time.Minute {
			delete(s.approvedRuns, k)
		}
	}
	s.approvedRuns[id] = approvedPipelineRun{fingerprint: fingerprint, at: time.Now()}
}

// consumeApprovedRun 取出并删除审批记录；返回是否存在
func (s *Service) consumeApprovedRun(id string) (string, bool) {
	s.pipelineApprovalMu.Lock()
	defer s.pipelineApprovalMu.Unlock()
	v, ok := s.approvedRuns[id]
	if !ok {
		return "", false
	}
	delete(s.approvedRuns, id)
	return v.fingerprint, true
}

// pipelineApprovalPreview 按工具与入参构建可视化预览；非流水线工具返回 nil
func (s *Service) pipelineApprovalPreview(tool string, params any) *PipelineApprovalPreview {
	switch tool {
	case "save_pipeline":
		a, ok := params.(SavePipelineArgs)
		if !ok {
			return nil
		}
		next, err := s.pipelineFromSaveArgs(a)
		if err != nil {
			return &PipelineApprovalPreview{
				Action:   PipelinePreviewCreate,
				Pipeline: Pipeline{Stages: []PipelineStage{}},
				Marks:    []PipelineMark{},
				Changes:  []string{},
				Error:    err.Error(),
			}
		}
		out := &PipelineApprovalPreview{
			Action:  PipelinePreviewCreate,
			Marks:   []PipelineMark{},
			Changes: []string{},
		}
		// 按真实保存路径先规范化一次：审批人看到的就是最终会落盘的默认值；
		// 结构不合法（缺名称/缺任务/命中黑名单）直接给出错误，不浪费一次审批
		newPipeline := strings.TrimSpace(next.ID) == ""
		norm, nerr := normalizePipeline(&next)
		if nerr != nil {
			out.Pipeline = maskPipeline(next)
			out.Error = strings.TrimPrefix(nerr.Error(), "[denied] ")
			if strings.Contains(nerr.Error(), "[blocked]") {
				out.Blocked = strings.TrimPrefix(nerr.Error(), "[blocked] ")
			}
			return out
		}
		if newPipeline {
			norm.ID = ""
		}
		out.Pipeline = maskPipeline(norm)
		// 目标服务器不存在时保存必然失败，提前让审批人看到
		if verr := s.validatePipelineServers(norm); verr != nil {
			out.Error = strings.TrimPrefix(verr.Error(), "[denied] ")
			return out
		}
		out.Warnings, out.Blocked = pipelineScriptRisks(norm.Stages, norm.Variables)
		if !newPipeline {
			cur, cerr := s.PipelineByID(norm.ID)
			if cerr == nil {
				out.Action = PipelinePreviewUpdate
				out.Current = &cur
				out.Marks, out.OldMarks, out.Changes = diffPipelines(cur, norm)
				return out
			}
			// id 不存在：按新建处理，避免审批面板展示空对比
			out.Changes = append(out.Changes, "未找到流水线 "+norm.ID+"，将按新建保存")
			out.Pipeline.ID = ""
		}
		out.Marks, _, out.Changes = diffPipelines(Pipeline{}, norm)
		out.OldMarks = nil
		return out
	case "delete_pipeline":
		a, ok := params.(DeletePipelineArgs)
		if !ok {
			return nil
		}
		cur, err := s.PipelineByID(a.ID)
		if err != nil {
			return nil
		}
		marks := make([]PipelineMark, 0, len(cur.Stages))
		for i := range cur.Stages {
			marks = append(marks, PipelineMark{Stage: i, Task: -1, Kind: PipelineMarkRemoved, Note: "整个阶段将被删除"})
		}
		return &PipelineApprovalPreview{
			Action:   PipelinePreviewDelete,
			Pipeline: cur,
			Marks:    marks,
			Changes:  []string{"删除后不可恢复，历史运行记录会保留"},
		}
	case "run_pipeline":
		a, ok := params.(RunPipelineArgs)
		if !ok {
			return nil
		}
		cur, err := s.PipelineByID(a.ID)
		if err != nil {
			return nil
		}
		if cur.Tampered {
			return &PipelineApprovalPreview{
				Action:   PipelinePreviewRun,
				Pipeline: cur,
				Marks:    []PipelineMark{},
				Changes:  []string{},
				Error:    "该流水线的定义在平台外被修改过，已暂停运行；请先在流水线页面确认改动",
			}
		}
		if !cur.Enabled {
			return &PipelineApprovalPreview{
				Action:   PipelinePreviewRun,
				Pipeline: cur,
				Marks:    []PipelineMark{},
				Changes:  []string{},
				Error:    "流水线已停用，运行会被拒绝；请先在流水线列表启用",
			}
		}
		if !cur.AllowAIRun {
			return &PipelineApprovalPreview{
				Action:   PipelinePreviewRun,
				Pipeline: cur,
				Marks:    []PipelineMark{},
				Changes:  []string{},
				Error:    "该流水线未开启「允许 AI 运行」，MCP 无法运行；请人在界面运行或先在配置里开启",
			}
		}
		warnings, blocked := pipelineScriptRisks(cur.Stages, cur.Variables)
		return &PipelineApprovalPreview{
			Action:      PipelinePreviewRun,
			Pipeline:    cur,
			Marks:       []PipelineMark{},
			Changes:     []string{},
			Warnings:    warnings,
			Blocked:     blocked,
			Fingerprint: pipelineFingerprint(cur),
		}
	default:
		return nil
	}
}

// PreviewPipelineAudit 用审计记录里的参数还原可视化预览（审计详情用）。
// 审计参数已脱敏：save_pipeline 只能还原结构，脚本内容以占位说明代替；
// run/delete 只记录了 pipeline_id，按当前定义渲染并明确提示。
func (s *Service) PreviewPipelineAudit(tool, paramsJSON string) *PipelineApprovalPreview {
	tool = strings.TrimSpace(tool)
	paramsJSON = strings.TrimSpace(paramsJSON)
	switch tool {
	case "save_pipeline":
		var a SavePipelineArgs
		if paramsJSON == "" || json.Unmarshal([]byte(paramsJSON), &a) != nil {
			return nil
		}
		out := &PipelineApprovalPreview{
			Action:  PipelinePreviewCreate,
			Marks:   []PipelineMark{},
			Changes: []string{},
			Note:    "按审计参数还原结构；脚本内容未写入审计，任务详情里只能看到占位说明",
		}
		if a.ID != nil && strings.TrimSpace(*a.ID) != "" {
			out.Action = PipelinePreviewUpdate
		}
		next, err := s.pipelineFromSaveArgs(a)
		if err != nil {
			out.Pipeline = Pipeline{Stages: []PipelineStage{}}
			out.Error = err.Error()
			return out
		}
		norm, nerr := normalizePipeline(&next)
		if nerr != nil {
			out.Pipeline = maskPipeline(next)
			out.Error = strings.TrimPrefix(nerr.Error(), "[denied] ")
			return out
		}
		// 审计里没有真实 id，避免把当前同名流水线与这次记录混在一起
		norm.ID = ""
		out.Pipeline = maskPipeline(withAuditScriptPlaceholder(norm))
		return out
	case "run_pipeline", "delete_pipeline":
		id := ""
		action := PipelinePreviewRun
		if tool == "run_pipeline" {
			var a RunPipelineArgs
			if paramsJSON == "" || json.Unmarshal([]byte(paramsJSON), &a) != nil {
				return nil
			}
			id = a.ID
		} else {
			var a DeletePipelineArgs
			if paramsJSON == "" || json.Unmarshal([]byte(paramsJSON), &a) != nil {
				return nil
			}
			id = a.ID
			action = PipelinePreviewDelete
		}
		cur, err := s.PipelineByID(id)
		if err != nil {
			return &PipelineApprovalPreview{
				Action:   action,
				Pipeline: Pipeline{Stages: []PipelineStage{}},
				Marks:    []PipelineMark{},
				Changes:  []string{"流水线已不存在，审计参数里只有 id，无法还原结构"},
			}
		}
		out := &PipelineApprovalPreview{
			Action:   action,
			Pipeline: cur,
			Marks:    []PipelineMark{},
			Changes:  []string{},
			Note:     "按当前定义渲染；审计只记录了 pipeline_id，实际执行时可能是当时的版本",
		}
		if action == PipelinePreviewDelete {
			marks := make([]PipelineMark, 0, len(cur.Stages))
			for i := range cur.Stages {
				marks = append(marks, PipelineMark{Stage: i, Task: -1, Kind: PipelineMarkRemoved, Note: "整个阶段将被删除"})
			}
			out.Marks = marks
			return out
		}
		out.Warnings, out.Blocked = pipelineScriptRisks(cur.Stages, cur.Variables)
		out.Fingerprint = pipelineFingerprint(cur)
		return out
	default:
		return nil
	}
}

// auditScriptPlaceholder 审计未保存脚本明文时的占位说明
const auditScriptPlaceholder = "（脚本内容未写入审计，仅保留结构与配置）"

// pipelineFieldSet 记录本次提交明确带了哪些流水线级字段。
// 更新时只有「没带」的字段才回退到现值，避免只提交 stages 的局部更新把名称/变量清空。
type pipelineFieldSet struct {
	Name          bool
	Description   bool
	Enabled       bool
	Variables     bool
	VariableNotes bool
}

// parseSavePipelineArgs 把 MCP 入参转换为待保存流水线（不做校验），供保存与审批预览共用。
// 「是否允许 AI 运行」不接受 MCP 传值：结构化字段已移除，yaml 里的同名字段也在此丢弃。
func parseSavePipelineArgs(a SavePipelineArgs) (Pipeline, pipelineFieldSet, error) {
	id := ""
	if a.ID != nil {
		id = strings.TrimSpace(*a.ID)
	}
	set := pipelineFieldSet{
		Name:          strings.TrimSpace(a.Name) != "",
		Description:   a.Description != nil,
		Enabled:       a.Enabled != nil,
		Variables:     a.Variables != nil,
		VariableNotes: a.VariableNotes != nil,
	}
	var p Pipeline
	if a.YAML != nil && strings.TrimSpace(*a.YAML) != "" {
		var doc pipelineDoc
		if err := yaml.Unmarshal([]byte(*a.YAML), &doc); err != nil {
			return Pipeline{}, set, fmt.Errorf("YAML 解析失败: %w", err)
		}
		// yaml 里写了哪些流水线级字段，只有写了的才覆盖现值
		var keys map[string]any
		if yaml.Unmarshal([]byte(*a.YAML), &keys) == nil {
			_, set.Name = keys["name"]
			_, set.Description = keys["description"]
			_, set.Enabled = keys["enabled"]
			_, set.Variables = keys["variables"]
			_, set.VariableNotes = keys["variableNotes"]
			set.Name = set.Name && strings.TrimSpace(doc.Name) != ""
			set.Variables = set.Variables && doc.Variables != nil
		}
		// AI 提交的 yaml 不能夹带「允许 AI 运行」，先清掉再转换
		doc.AllowAIRun = nil
		p = doc.ToPipeline()
		p.ID = id
	} else {
		stages := make([]PipelineStage, 0, len(a.Stages))
		for _, st := range a.Stages {
			tasks := make([]PipelineTask, 0, len(st.Tasks))
			for _, t := range st.Tasks {
				tasks = append(tasks, PipelineTask{
					Name:           t.Name,
					Type:           normalizePipelineTaskType(t.Type),
					Server:         t.Server,
					S3:             t.S3,
					Script:         t.Script,
					WorkDir:        t.WorkDir,
					TimeoutSecs:    t.TimeoutSecs,
					Retry:          t.Retry,
					ContinueOnFail: t.ContinueOnFail,
					LocalPath:      t.LocalPath,
					RemotePath:     t.RemotePath,
					WaitSecs:       t.WaitSecs,
					Message:        t.Message,
					PromptVars:     t.PromptVars,
					OutputVar:      t.OutputVar,
					URL:            t.URL,
					Method:         t.Method,
					ExpectStatus:   t.ExpectStatus,
					IntervalSecs:   t.IntervalSecs,
					Env:            t.Env,
					EnvNotes:       t.EnvNotes,
				})
			}
			stage := PipelineStage{Name: st.Name, Tasks: tasks}
			if st.Mode != nil {
				stage.Mode = *st.Mode
			}
			if st.MaxParallel != nil {
				stage.MaxParallel = *st.MaxParallel
			}
			if st.IgnoreFailure != nil {
				stage.IgnoreFailure = *st.IgnoreFailure
			}
			stages = append(stages, stage)
		}
		enabled := true
		if a.Enabled != nil {
			enabled = *a.Enabled
		}
		desc := ""
		if a.Description != nil {
			desc = *a.Description
		}
		p = Pipeline{
			ID:            id,
			Name:          a.Name,
			Description:   desc,
			Enabled:       enabled,
			Variables:     a.Variables,
			VariableNotes: a.VariableNotes,
			Stages:        stages,
		}
	}
	// name/description/enabled 显式传入时覆盖 YAML 中的值
	if strings.TrimSpace(a.Name) != "" {
		p.Name = strings.TrimSpace(a.Name)
		set.Name = true
	}
	if a.Description != nil {
		p.Description = strings.TrimSpace(*a.Description)
		set.Description = true
	}
	if a.Enabled != nil {
		p.Enabled = *a.Enabled
		set.Enabled = true
	}
	// 「是否允许 AI 运行」只能由人在界面设置，MCP 入口一律不采纳
	p.AllowAIRun = false
	return p, set, nil
}

// pipelineFromSaveArgs 解析 MCP 提交的流水线定义。
// 「允许 AI 运行」只能由人在界面开启：MCP 的保存（新建或更新）落盘前一律置为关闭，
// 因此一条流水线被 AI 改过之后，之前人工打开的授权会自动失效，需要人重新确认。
// 更新时未提交的流水线级字段（名称/说明/启用/变量）沿用现值，支持只改 stages 的局部提交。
func (s *Service) pipelineFromSaveArgs(a SavePipelineArgs) (Pipeline, error) {
	p, set, err := parseSavePipelineArgs(a)
	if err != nil {
		return Pipeline{}, err
	}
	p.AllowAIRun = false
	// AI 不能配置定时调度：save_pipeline 不接受 schedule 字段。
	// 若这条流水线原本是人开的定时，AI 改过定义就自动停用（cron 表达式保留，人可一键重开）——
	// 否则把危险脚本改进去，就能借已有的定时在无人盯守时触发。
	p.Schedule = nil
	if id := strings.TrimSpace(p.ID); id != "" {
		if cur, cerr := s.PipelineByID(id); cerr == nil {
			if !set.Name {
				p.Name = cur.Name
			}
			if !set.Description {
				p.Description = cur.Description
			}
			if !set.Enabled {
				p.Enabled = cur.Enabled
			}
			if !set.Variables {
				p.Variables = cur.Variables
			}
			if !set.VariableNotes {
				p.VariableNotes = cur.VariableNotes
			}
			if cur.Schedule != nil {
				sc := *cur.Schedule
				sc.Enabled = false
				p.Schedule = &sc
			}
		}
	}
	return p, nil
}
