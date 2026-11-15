package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// pipelineGateWait 一次运行中正在等人确认的卡点
type pipelineGateWait struct {
	RunID      string
	PipelineID string
	Stage      int
	Task       int
	StageName  string
	TaskName   string
	Message    string
	PromptVars []PipelineGateVar
	ExpiresAt  time.Time
	ch         chan gateDecision
}

type gateDecision struct {
	allow  bool
	reason string
	vars   map[string]string
}

// PipelineGateVar 卡点可编辑变量
type PipelineGateVar struct {
	Key      string `json:"key"`
	Label    string `json:"label,omitempty"`
	Value    string `json:"value"`
	Required bool   `json:"required"`
}

// PipelineGateInfo 界面展示用的待确认卡点
type PipelineGateInfo struct {
	RunID         string            `json:"runId"`
	PipelineID    string            `json:"pipelineId"`
	PipelineName  string            `json:"pipelineName,omitempty"`
	Stage         int               `json:"stage"`
	Task          int               `json:"task"`
	StageName     string            `json:"stageName"`
	TaskName      string            `json:"taskName"`
	Message       string            `json:"message"`
	PromptVars    []PipelineGateVar `json:"promptVars,omitempty"`
	ExpiresAt     string            `json:"expiresAt"`
	RemainingSecs int               `json:"remainingSecs"`
}

func (s *Service) ensurePipelineGates() {
	s.pipelineGateMu.Lock()
	defer s.pipelineGateMu.Unlock()
	if s.pipelineGates == nil {
		s.pipelineGates = map[string]*pipelineGateWait{}
	}
}

// waitPipelineGate 阻塞等待人工确认；超时或取消视为失败。
// 返回的 vars 仅在 allow=true 时有效，且只包含 PromptVars 声明的键。
func (s *Service) waitPipelineGate(ctx context.Context, runID string, si, ti int, stageName, taskName, message string, timeoutSecs int, p *Pipeline, promptKeys []string) (bool, string, map[string]string, error) {
	s.ensurePipelineGates()
	if timeoutSecs <= 0 {
		timeoutSecs = 1800
	}
	if p == nil {
		return false, "", nil, fmt.Errorf("[denied] 流水线为空")
	}
	msg := strings.TrimSpace(expandPipelineVars(message, p.Variables, nil))
	if msg == "" {
		msg = "请人工确认后继续"
	}
	promptVars := buildGatePromptVars(p, promptKeys)
	expires := time.Now().Add(time.Duration(timeoutSecs) * time.Second)
	w := &pipelineGateWait{
		RunID:      runID,
		PipelineID: p.ID,
		Stage:      si,
		Task:       ti,
		StageName:  stageName,
		TaskName:   taskName,
		Message:    msg,
		PromptVars: promptVars,
		ExpiresAt:  expires,
		ch:         make(chan gateDecision, 1),
	}
	s.pipelineGateMu.Lock()
	// 同一运行同时只允许一个卡点（串行阶段自然满足；并行阶段若多个 approve 会互相覆盖——规范化时建议单独阶段）
	if old, ok := s.pipelineGates[runID]; ok {
		closeGateChan(old.ch)
	}
	s.pipelineGates[runID] = w
	s.pipelineGateMu.Unlock()

	s.updateRun(runID, func(r *PipelineRun) {
		r.Status = RunStatusWaiting
		r.Error = ""
		if si < len(r.Stages) && ti < len(r.Stages[si].Tasks) {
			r.Stages[si].Tasks[ti].Status = RunStatusWaiting
			r.Stages[si].Tasks[ti].Output = "等待人工确认：" + msg
			r.Stages[si].Status = RunStatusWaiting
			r.CurrentStage = stageName
		}
	})
	s.notify(NotifyLevelWarn, NotifyKindPipeline,
		"流水线等待人工确认："+p.Name,
		fmt.Sprintf("阶段「%s」任务「%s」：%s", stageName, taskName, msg),
		runID, 0, "")
	info := s.gateInfoOf(w, p.Name)
	if s.emit != nil {
		s.emit("pipeline:gate", info)
	}
	s.notifyWebPipelineGate(info)

	timer := time.NewTimer(time.Until(expires))
	defer timer.Stop()
	defer s.clearPipelineGate(runID)

	select {
	case <-ctx.Done():
		return false, "", nil, fmt.Errorf("[cancelled] 已取消")
	case <-timer.C:
		return false, "人工卡点超时未确认", nil, nil
	case d := <-w.ch:
		if !d.allow {
			why := "人工拒绝继续"
			if strings.TrimSpace(d.reason) != "" {
				why = why + ": " + strings.TrimSpace(d.reason)
			}
			return false, why, nil, nil
		}
		allowed := filterGateVars(promptKeys, d.vars)
		// 放行后恢复 running，让后续阶段继续
		s.updateRun(runID, func(r *PipelineRun) {
			if r.Status == RunStatusWaiting {
				r.Status = RunStatusRunning
			}
		})
		return true, d.reason, allowed, nil
	}
}

func buildGatePromptVars(p *Pipeline, keys []string) []PipelineGateVar {
	keys = normalizePromptVars(keys)
	if len(keys) == 0 || p == nil {
		return nil
	}
	out := make([]PipelineGateVar, 0, len(keys))
	for _, key := range keys {
		label := key
		if note := strings.TrimSpace(p.VariableNotes[key]); note != "" {
			label = note
		}
		val := ""
		if p.Variables != nil {
			val = p.Variables[key]
		}
		out = append(out, PipelineGateVar{
			Key:      key,
			Label:    label,
			Value:    val,
			Required: gateVarRequired(key),
		})
	}
	return out
}

func gateVarRequired(key string) bool {
	// 版本类字段默认必填，避免空版本继续打包
	switch strings.ToUpper(strings.TrimSpace(key)) {
	case "APP_VERSION", "VERSION", "RELEASE_VERSION":
		return true
	default:
		return false
	}
}

func filterGateVars(keys []string, in map[string]string) map[string]string {
	keys = normalizePromptVars(keys)
	if len(keys) == 0 {
		return nil
	}
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		if in == nil {
			out[key] = ""
			continue
		}
		out[key] = strings.TrimSpace(in[key])
	}
	return out
}

func applyGateVars(p *Pipeline, vars map[string]string) {
	if p == nil || len(vars) == 0 {
		return
	}
	if p.Variables == nil {
		p.Variables = map[string]string{}
	}
	for k, v := range vars {
		p.Variables[k] = v
	}
}

func closeGateChan(ch chan gateDecision) {
	select {
	case ch <- gateDecision{allow: false, reason: "被新的卡点替换"}:
	default:
	}
}

func (s *Service) clearPipelineGate(runID string) {
	s.pipelineGateMu.Lock()
	delete(s.pipelineGates, runID)
	s.pipelineGateMu.Unlock()
}

func (s *Service) gateInfoOf(w *pipelineGateWait, pipelineName string) PipelineGateInfo {
	rem := int(time.Until(w.ExpiresAt).Seconds())
	if rem < 0 {
		rem = 0
	}
	vars := w.PromptVars
	if vars == nil {
		vars = []PipelineGateVar{}
	}
	return PipelineGateInfo{
		RunID:         w.RunID,
		PipelineID:    w.PipelineID,
		PipelineName:  pipelineName,
		Stage:         w.Stage,
		Task:          w.Task,
		StageName:     w.StageName,
		TaskName:      w.TaskName,
		Message:       w.Message,
		PromptVars:    vars,
		ExpiresAt:     w.ExpiresAt.Format(time.RFC3339),
		RemainingSecs: rem,
	}
}

// ListPipelineGates 当前等待人工确认的卡点（界面轮询/铃铛）
func (s *Service) ListPipelineGates() []PipelineGateInfo {
	s.ensurePipelineGates()
	s.pipelineGateMu.Lock()
	waits := make([]*pipelineGateWait, 0, len(s.pipelineGates))
	for _, w := range s.pipelineGates {
		waits = append(waits, w)
	}
	s.pipelineGateMu.Unlock()
	out := make([]PipelineGateInfo, 0, len(waits))
	for _, w := range waits {
		name := ""
		if p, err := s.PipelineByID(w.PipelineID); err == nil {
			name = p.Name
		}
		out = append(out, s.gateInfoOf(w, name))
	}
	return out
}

// ResolvePipelineGate 人对卡点点「继续」或「拒绝」；vars 仅在继续时生效。
func (s *Service) ResolvePipelineGate(runID string, allow bool, reason string, vars map[string]string) error {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return wrapErr("[notfound]", "run_id 为空")
	}
	s.ensurePipelineGates()
	s.pipelineGateMu.Lock()
	w, ok := s.pipelineGates[runID]
	if !ok {
		s.pipelineGateMu.Unlock()
		return wrapErr("[notfound]", "没有等待确认的卡点: "+runID)
	}
	for _, pv := range w.PromptVars {
		if allow && pv.Required && strings.TrimSpace(vars[pv.Key]) == "" {
			s.pipelineGateMu.Unlock()
			label := pv.Label
			if label == "" {
				label = pv.Key
			}
			return wrapErr("[denied]", "请填写「"+label+"」后再继续")
		}
	}
	s.pipelineGateMu.Unlock()
	select {
	case w.ch <- gateDecision{allow: allow, reason: strings.TrimSpace(reason), vars: vars}:
		return nil
	default:
		return wrapErr("[denied]", "卡点已处理或已超时")
	}
}
