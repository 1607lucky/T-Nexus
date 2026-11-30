package mcp

import (
	"strings"
	"time"

	"TNexus/mcp/pipeline"
)

const (
	CatchUpSkip              = pipeline.CatchUpSkip
	CatchUpOnce              = pipeline.CatchUpOnce
	CatchUpAll               = pipeline.CatchUpAll
	defaultCatchUpWindowMins = pipeline.DefaultCatchUpWindowMins
	maxCatchUpWindowMins     = pipeline.MaxCatchUpWindowMins
	maxCatchUpRuns           = pipeline.MaxCatchUpRuns
	maxCatchUpCount          = pipeline.MaxCatchUpCount
	catchUpWaitTimeout       = pipeline.CatchUpWaitTimeout
)

func normalizeCatchUpMode(mode string) string { return pipeline.NormalizeCatchUpMode(mode) }
func normalizeCatchUpWindowMins(mins int) int {
	return pipeline.NormalizeCatchUpWindowMins(mins)
}
func catchUpWindowOf(sch *PipelineSchedule) time.Duration { return pipeline.CatchUpWindowOf(sch) }
func formatCatchUpWindow(d time.Duration) string          { return pipeline.FormatCatchUpWindow(d) }
func cronTimesBetween(expr CronExpr, loc *time.Location, after, upto time.Time, limit int) []time.Time {
	return pipeline.CronTimesBetween(expr, loc, after, upto, limit)
}
func catchUpTimes(sch *PipelineSchedule, expr CronExpr, loc *time.Location, last, now time.Time) ([]time.Time, time.Duration, bool) {
	return pipeline.CatchUpTimes(sch, expr, loc, last, now)
}

type catchUpPlan = pipeline.CatchUpPlan

func planFromTimes(sch *PipelineSchedule, times []time.Time, window time.Duration, truncated bool) catchUpPlan {
	return pipeline.PlanFromTimes(sch, times, window, truncated)
}
func planCatchUp(sch *PipelineSchedule, expr CronExpr, loc *time.Location, last, now time.Time) catchUpPlan {
	return pipeline.PlanCatchUp(sch, expr, loc, last, now)
}

// hasActivePipelineRun 判断某条流水线当前是否有运行中的实例
func (s *Service) hasActivePipelineRun(pipelineID string) bool {
	s.ensurePipelineRunMaps()
	s.pipelineRunMu.Lock()
	defer s.pipelineRunMu.Unlock()
	for _, r := range s.pipelineRuns {
		if r.PipelineID == pipelineID && (r.Status == RunStatusRunning || r.Status == RunStatusPending) {
			return true
		}
	}
	return false
}

// PipelineScheduleState 调度运行状态（只读）
type PipelineScheduleState struct {
	PipelineID  string `json:"pipelineId"`
	LastFiredAt string `json:"lastFiredAt,omitempty"`
	LastCatchUp string `json:"lastCatchUp,omitempty"`
}

// PipelineScheduleState 供界面展示定时是否按时处理、有没有错过补偿
func (s *Service) PipelineScheduleState(id string) PipelineScheduleState {
	id = strings.TrimSpace(id)
	m := s.ScheduleState().Get(id)
	return PipelineScheduleState{PipelineID: id, LastFiredAt: m.LastFiredAt, LastCatchUp: m.LastCatchUp}
}
