package pipeline

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// CatchUpOnStart 应用启动后处理停机期间错过的触发点。
// 第一次见到某条流水线时只建立基准，不补跑。
func (sc *Scheduler) CatchUpOnStart() {
	defer func() {
		if r := recover(); r != nil {
			sc.Host.LogPanic("pipeline-catchup", r)
		}
	}()
	now := time.Now()
	st := sc.Host.ScheduleState()
	for _, e := range sc.Snapshot() {
		last, ok := st.Last(e.PipelineID)
		if !ok {
			st.Mark(e.PipelineID, e.Schedule.Cron, e.Schedule.Timezone, now)
			continue
		}
		sc.HandleMissed(e, last, now, "应用未运行期间")
	}
}

// HandleMissed 按策略处理 last 到 now 之间错过的触发，并推进基准。
func (sc *Scheduler) HandleMissed(e ScheduleEntry, last, now time.Time, phase string) {
	sch := e.Schedule
	plan := PlanCatchUp(&sch, e.Expr, e.Loc, last, now)
	sc.Host.ScheduleState().Mark(e.PipelineID, e.Schedule.Cron, e.Schedule.Timezone, now)
	sc.ApplyCatchUp(e, plan, phase)
}

// ApplyCatchUp 按已算好的计划提醒或补跑
func (sc *Scheduler) ApplyCatchUp(e ScheduleEntry, plan CatchUpPlan, phase string) {
	if plan.Missed == 0 {
		return
	}
	st := sc.Host.ScheduleState()
	if len(plan.Run) == 0 {
		st.SetNote(e.PipelineID, fmt.Sprintf(
			"%s错过 %s（最近一次 %s），按跳过策略未补跑",
			phase, plan.MissedText(), plan.Last.Format("2006-01-02 15:04")))
		sc.Host.NotifyPipeline("warn", "定时运行已错过："+e.Name,
			fmt.Sprintf("%s错过 %s触发，最近一次 %s；当前策略为不补跑，可在定时设置里改为补跑",
				phase, plan.MissedText(), plan.Last.Format("2006-01-02 15:04")),
			e.PipelineID)
		return
	}
	st.SetNote(e.PipelineID, fmt.Sprintf(
		"%s错过 %s，正在补跑最近 %d 次", phase, plan.MissedText(), len(plan.Run)))
	sc.Host.NotifyPipeline("info", "开始补跑错过的定时："+e.Name,
		fmt.Sprintf("%s错过 %s触发，按策略补跑最近 %d 次（回看 %s）",
			phase, plan.MissedText(), len(plan.Run), FormatCatchUpWindow(plan.Window)),
		e.PipelineID)
	go sc.RunCatchUp(e, plan.Run, phase)
}

// RunCatchUp 依次补跑；同一流水线串行，失败则中止后续
func (sc *Scheduler) RunCatchUp(e ScheduleEntry, times []time.Time, phase string) {
	defer func() {
		if r := recover(); r != nil {
			sc.Host.LogPanic("pipeline-catchup-run", r)
		}
	}()
	for i, at := range times {
		if err := sc.StartCatchUpRun(e); err != nil {
			title := "补跑未启动：" + e.Name
			note := fmt.Sprintf("补跑失败：原定 %s，%s", at.Format("2006-01-02 15:04"), err.Error())
			if errors.Is(err, ErrCatchUpBusy) {
				title = "补跑已中止：" + e.Name
				note = fmt.Sprintf("补跑中止：上一次运行未在 %s 内结束，剩 %d 次未补",
					FormatCatchUpWindow(CatchUpWaitTimeout), len(times)-i)
			}
			sc.Host.ScheduleState().SetNote(e.PipelineID, note)
			sc.Host.NotifyPipeline("warn", title, note, e.PipelineID)
			return
		}
		sc.Host.ScheduleState().SetNote(e.PipelineID, fmt.Sprintf(
			"%s补跑 %d/%d：原定 %s", phase, i+1, len(times), at.Format("2006-01-02 15:04")))
	}
}

// ErrCatchUpBusy 等待空闲超时
var ErrCatchUpBusy = errors.New("等待流水线空闲超时")

// StartCatchUpRun 等空闲后启动补跑
func (sc *Scheduler) StartCatchUpRun(e ScheduleEntry) error {
	deadline := time.Now().Add(CatchUpWaitTimeout)
	for {
		if !sc.WaitIdle(e.PipelineID, time.Until(deadline)) {
			return ErrCatchUpBusy
		}
		err := sc.RunOnce(e, "catchup")
		if err == nil {
			return nil
		}
		if !strings.Contains(err.Error(), "已有运行中的实例") {
			return err
		}
		if time.Now().After(deadline) {
			return ErrCatchUpBusy
		}
	}
}

// WaitIdle 等待某条流水线当前运行结束
func (sc *Scheduler) WaitIdle(pipelineID string, timeout time.Duration) bool {
	if !sc.Host.HasActiveRun(pipelineID) {
		return true
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-sc.Stop:
			return false
		case <-time.After(2 * time.Second):
		}
		if !sc.Host.HasActiveRun(pipelineID) {
			return true
		}
	}
	return false
}
