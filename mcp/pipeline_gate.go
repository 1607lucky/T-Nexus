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
	ExpiresAt  time.Time
	ch         chan gateDecision
}

type gateDecision struct {
	allow  bool
	reason string
}

// PipelineGateInfo 界面展示用的待确认卡点
type PipelineGateInfo struct {
	RunID         string `json:"runId"`
	PipelineID    string `json:"pipelineId"`
	PipelineName  string `json:"pipelineName,omitempty"`
	Stage         int    `json:"stage"`
	Task          int    `json:"task"`
	StageName     string `json:"stageName"`
	TaskName      string `json:"taskName"`
	Message       string `json:"message"`
	ExpiresAt     string `json:"expiresAt"`
	RemainingSecs int    `json:"remainingSecs"`
}

func (s *Service) ensurePipelineGates() {
	s.pipelineGateMu.Lock()
	defer s.pipelineGateMu.Unlock()
	if s.pipelineGates == nil {
		s.pipelineGates = map[string]*pipelineGateWait{}
	}
}

// waitPipelineGate 阻塞等待人工确认；超时或取消视为失败
func (s *Service) waitPipelineGate(ctx context.Context, runID string, si, ti int, stageName, taskName, message string, timeoutSecs int, p Pipeline) (bool, string, error) {
	s.ensurePipelineGates()
	if timeoutSecs <= 0 {
		timeoutSecs = 1800
	}
	expires := time.Now().Add(time.Duration(timeoutSecs) * time.Second)
	w := &pipelineGateWait{
		RunID:      runID,
		PipelineID: p.ID,
		Stage:      si,
		Task:       ti,
		StageName:  stageName,
		TaskName:   taskName,
		Message:    message,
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
			r.Stages[si].Tasks[ti].Output = "等待人工确认：" + message
			r.Stages[si].Status = RunStatusWaiting
			r.CurrentStage = stageName
		}
	})
	s.notify(NotifyLevelWarn, NotifyKindPipeline,
		"流水线等待人工确认："+p.Name,
		fmt.Sprintf("阶段「%s」任务「%s」：%s", stageName, taskName, message),
		runID, 0, "")
	if s.emit != nil {
		s.emit("pipeline:gate", s.gateInfoOf(w, p.Name))
	}

	timer := time.NewTimer(time.Until(expires))
	defer timer.Stop()
	defer s.clearPipelineGate(runID)

	select {
	case <-ctx.Done():
		return false, "", fmt.Errorf("[cancelled] 已取消")
	case <-timer.C:
		return false, "人工卡点超时未确认", nil
	case d := <-w.ch:
		if !d.allow {
			why := "人工拒绝继续"
			if strings.TrimSpace(d.reason) != "" {
				why = why + ": " + strings.TrimSpace(d.reason)
			}
			return false, why, nil
		}
		// 放行后恢复 running，让后续阶段继续
		s.updateRun(runID, func(r *PipelineRun) {
			if r.Status == RunStatusWaiting {
				r.Status = RunStatusRunning
			}
		})
		return true, d.reason, nil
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
	return PipelineGateInfo{
		RunID:         w.RunID,
		PipelineID:    w.PipelineID,
		PipelineName:  pipelineName,
		Stage:         w.Stage,
		Task:          w.Task,
		StageName:     w.StageName,
		TaskName:      w.TaskName,
		Message:       w.Message,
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

// ResolvePipelineGate 人对卡点点「继续」或「拒绝」
func (s *Service) ResolvePipelineGate(runID string, allow bool, reason string) error {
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
	s.pipelineGateMu.Unlock()
	select {
	case w.ch <- gateDecision{allow: allow, reason: strings.TrimSpace(reason)}:
		return nil
	default:
		return wrapErr("[denied]", "卡点已处理或已超时")
	}
}
