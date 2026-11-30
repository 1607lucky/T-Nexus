package pipeline

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// SchedulerHost 调度器依赖的运行时能力（由 mcp.Service 实现）
type SchedulerHost interface {
	ListForSchedule() []Pipeline
	ScheduleState() *ScheduleState
	PipelineByID(id string) (Pipeline, error)
	StartScheduledRun(p Pipeline, trigger string) error
	HasActiveRun(pipelineID string) bool
	NotifyPipeline(level, title, body, pipelineID string) // level: info|warn
	LogPanic(tag string, r any)
}

// ScheduleEntry 一条调度项
type ScheduleEntry struct {
	PipelineID string
	Name       string
	Expr       CronExpr
	Loc        *time.Location
	Next       time.Time
	Schedule   Schedule
}

// Scheduler 单 goroutine 轮询最近的下次运行时刻
type Scheduler struct {
	Host SchedulerHost
	Mu   sync.Mutex
	List []ScheduleEntry
	Stop chan struct{}
	Once sync.Once
}

// NewScheduler 新建
func NewScheduler(host SchedulerHost) *Scheduler {
	return &Scheduler{Host: host, Stop: make(chan struct{})}
}

// Close 停止
func (sc *Scheduler) Close() {
	sc.Once.Do(func() { close(sc.Stop) })
}

// Reload 重载调度表
func (sc *Scheduler) Reload() {
	now := time.Now()
	entries := make([]ScheduleEntry, 0, 8)
	for _, p := range sc.Host.ListForSchedule() {
		if p.Schedule == nil || !p.Schedule.Enabled || strings.TrimSpace(p.Schedule.Cron) == "" {
			continue
		}
		expr, err := ParseCron(p.Schedule.Cron)
		if err != nil {
			continue
		}
		loc := time.Local
		if p.Schedule.Timezone != "" {
			if l, e := time.LoadLocation(p.Schedule.Timezone); e == nil {
				loc = l
			}
		}
		next, ok := expr.Next(now, loc)
		if !ok {
			continue
		}
		sc.Host.ScheduleState().Ensure(p.ID, p.Schedule.Cron, p.Schedule.Timezone, now)
		entries = append(entries, ScheduleEntry{
			PipelineID: p.ID, Name: p.Name, Expr: expr, Loc: loc, Next: next,
			Schedule: *p.Schedule,
		})
	}
	sc.Mu.Lock()
	sc.List = entries
	sc.Mu.Unlock()
	keep := make(map[string]bool, len(entries))
	for _, e := range entries {
		keep[e.PipelineID] = true
	}
	sc.Host.ScheduleState().Prune(keep)
}

// Snapshot 复制当前调度表
func (sc *Scheduler) Snapshot() []ScheduleEntry {
	sc.Mu.Lock()
	defer sc.Mu.Unlock()
	out := make([]ScheduleEntry, len(sc.List))
	copy(out, sc.List)
	return out
}

// Loop 主循环
func (sc *Scheduler) Loop() {
	for {
		sc.Mu.Lock()
		var next time.Time
		for _, e := range sc.List {
			if next.IsZero() || e.Next.Before(next) {
				next = e.Next
			}
		}
		sc.Mu.Unlock()

		if next.IsZero() {
			select {
			case <-sc.Stop:
				return
			case <-time.After(time.Minute):
				continue
			}
		}
		wait := time.Until(next)
		if wait < 0 {
			wait = 0
		}
		timer := time.NewTimer(wait)
		select {
		case <-sc.Stop:
			timer.Stop()
			return
		case <-timer.C:
			sc.FireSafe()
		}
	}
}

// FireSafe 隔离 panic
func (sc *Scheduler) FireSafe() {
	defer func() {
		if r := recover(); r != nil {
			sc.Host.LogPanic("pipeline-scheduler", r)
		}
	}()
	sc.Fire()
}

// Fire 触发所有到期条目
func (sc *Scheduler) Fire() {
	now := time.Now()
	sc.Mu.Lock()
	var due []ScheduleEntry
	for i := range sc.List {
		if sc.List[i].Next.After(now) {
			continue
		}
		due = append(due, sc.List[i])
		if n, ok := sc.List[i].Expr.Next(now, sc.List[i].Loc); ok {
			sc.List[i].Next = n
		} else {
			sc.List[i].Next = time.Time{}
		}
	}
	sc.Mu.Unlock()

	for _, e := range due {
		sc.HandleDue(e, now)
	}
}

// HandleDue 处理一次到期
func (sc *Scheduler) HandleDue(e ScheduleEntry, now time.Time) {
	st := sc.Host.ScheduleState()
	last, ok := st.Last(e.PipelineID)
	if !ok || !now.After(last) {
		st.Mark(e.PipelineID, e.Schedule.Cron, e.Schedule.Timezone, now)
		sc.Run(e, "schedule")
		return
	}
	times := CronTimesBetween(e.Expr, e.Loc, last, now, MaxCatchUpCount)
	st.Mark(e.PipelineID, e.Schedule.Cron, e.Schedule.Timezone, now)
	if len(times) <= 1 {
		sc.Run(e, "schedule")
		return
	}
	sc.Run(e, "schedule")
	missed := times[:len(times)-1]
	sch := e.Schedule
	plan := PlanFromTimes(&sch, missed, CatchUpWindowOf(&sch), len(times) >= MaxCatchUpCount)
	sc.ApplyCatchUp(e, plan, "系统休眠或卡顿期间")
}

// Run 触发一次调度
func (sc *Scheduler) Run(e ScheduleEntry, trigger string) {
	err := sc.RunOnce(e, trigger)
	if err == nil {
		return
	}
	title := "定时运行未启动：" + e.Name
	if strings.HasPrefix(err.Error(), "[notfound]") {
		title = "定时任务已失效：" + e.Name
	}
	if trigger == "catchup" {
		title = "补跑未启动：" + e.Name
	}
	sc.Host.NotifyPipeline("warn", title, err.Error(), e.PipelineID)
}

// RunOnce 直接启动一次运行
func (sc *Scheduler) RunOnce(e ScheduleEntry, trigger string) error {
	p, err := sc.Host.PipelineByID(e.PipelineID)
	if err != nil {
		return fmt.Errorf("[notfound] 流水线不存在，已停止调度")
	}
	if !p.Enabled {
		return fmt.Errorf("流水线已停用")
	}
	if p.Tampered {
		return fmt.Errorf("流水线定义在平台外被修改，请先在界面确认后再恢复调度")
	}
	return sc.Host.StartScheduledRun(p, trigger)
}
