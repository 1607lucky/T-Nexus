package mcp

import (
	"context"
	"strings"

	"TNexus/data"
	"TNexus/mcp/pipeline"
)

type (
	pipelineScheduler = pipeline.Scheduler
	scheduleEntry     = pipeline.ScheduleEntry
)

func newPipelineScheduler(svc *Service) *pipelineScheduler {
	return pipeline.NewScheduler(svc)
}

// Service 实现 pipeline.SchedulerHost
func (s *Service) ListForSchedule() []Pipeline {
	return s.applyPipelineGuards(s.listPipelineRecords())
}

func (s *Service) ScheduleState() *scheduleState {
	if s.scheduleState == nil {
		s.scheduleState = loadScheduleState()
	}
	return s.scheduleState
}

func (s *Service) StartScheduledRun(p Pipeline, trigger string) error {
	_, err := s.StartPipelineRunWithVars(context.Background(), p, "schedule", trigger, nil)
	return err
}

func (s *Service) HasActiveRun(pipelineID string) bool {
	return s.hasActivePipelineRun(pipelineID)
}

func (s *Service) NotifyPipeline(level, title, body, pipelineID string) {
	lvl := NotifyLevelWarn
	if level == "info" {
		lvl = NotifyLevelInfo
	}
	s.notify(lvl, NotifyKindPipeline, title, body, pipelineID, 0, "")
}

func (s *Service) LogPanic(tag string, r any) {
	data.LogPanic(tag, r)
}

// startPipelineScheduler 启动（或重启）定时调度。Stop 之后由 StartHTTP 再次调起。
func (s *Service) startPipelineScheduler() {
	s.schedMu.Lock()
	if s.scheduler != nil {
		s.schedMu.Unlock()
		return
	}
	sc := newPipelineScheduler(s)
	s.scheduler = sc
	s.schedMu.Unlock()

	sc.Reload()
	if !s.goBackground("pipeline-scheduler", sc.Loop) {
		s.schedMu.Lock()
		if s.scheduler == sc {
			s.scheduler = nil
		}
		s.schedMu.Unlock()
		return
	}
	s.goBackground("pipeline-catchup", sc.CatchUpOnStart)
}

func (s *Service) stopPipelineScheduler() {
	s.schedMu.Lock()
	sc := s.scheduler
	s.scheduler = nil
	s.schedMu.Unlock()
	if sc != nil {
		sc.Close()
	}
}

// RefreshPipelineSchedules 流水线保存/删除/确认后重载调度表
func (s *Service) RefreshPipelineSchedules() {
	s.schedMu.Lock()
	sc := s.scheduler
	s.schedMu.Unlock()
	if sc != nil {
		sc.Reload()
	}
}

// SetPipelineSchedule 开关或修改定时调度。只给界面用。
func (s *Service) SetPipelineSchedule(id string, enabled bool, cron, timezone, catchUp string, catchUpWindowMins int) (Pipeline, error) {
	p, err := s.PipelineByID(id)
	if err != nil {
		return Pipeline{}, err
	}
	if p.Tampered {
		return Pipeline{}, pipelineTamperError(p)
	}
	cron = strings.TrimSpace(cron)
	timezone = strings.TrimSpace(timezone)
	if enabled {
		if cron == "" {
			return Pipeline{}, wrapErr("[denied]", "开启定时调度必须填写 cron 表达式")
		}
		if pv := PreviewPipelineSchedule(cron, timezone, 1); !pv.Valid {
			return Pipeline{}, wrapErr("[denied]", "cron 表达式无效: "+pv.Error)
		}
	}
	p.Schedule = &PipelineSchedule{
		Enabled:           enabled,
		Cron:              cron,
		Timezone:          timezone,
		CatchUp:           normalizeCatchUpMode(catchUp),
		CatchUpWindowMins: normalizeCatchUpWindowMins(catchUpWindowMins),
	}
	return s.SavePipeline(p)
}
