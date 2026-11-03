package mcp

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"TNexus/data"
	"gopkg.in/yaml.v3"
)

// 错过补偿策略：应用停机、电脑休眠或系统时间跳变时，错过的触发点如何处理。
const (
	// CatchUpSkip 只提醒不补跑（默认）：错过的运行不会在恢复后堆积执行
	CatchUpSkip = "skip"
	// CatchUpOnce 只补跑最近一次错过的触发
	CatchUpOnce = "once"
	// CatchUpAll 依次补跑窗口内的错过触发，最多 maxCatchUpRuns 次
	CatchUpAll = "all"

	defaultCatchUpWindowMins = 24 * 60
	maxCatchUpWindowMins     = 7 * 24 * 60
	// all 策略一次最多补跑几次：长时间关机后不该一开应用就连续跑几十次
	maxCatchUpRuns = 5
	// 统计错过次数时的枚举上限，超出只报「至少 N 次」
	maxCatchUpCount = 100
	// 补跑时等待上一次运行结束的上限
	catchUpWaitTimeout = 2 * time.Hour
)

const pipelineScheduleStateFile = "pipeline_schedule_state.yaml"

// normalizeCatchUpMode 未知或空值一律按「不补跑」，避免旧配置升级后突然开始补跑
func normalizeCatchUpMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case CatchUpOnce:
		return CatchUpOnce
	case CatchUpAll:
		return CatchUpAll
	default:
		return CatchUpSkip
	}
}

// normalizeCatchUpWindowMins 补偿窗口：默认 24 小时，限制在 5 分钟到 7 天
func normalizeCatchUpWindowMins(mins int) int {
	if mins <= 0 {
		return defaultCatchUpWindowMins
	}
	if mins < 5 {
		return 5
	}
	if mins > maxCatchUpWindowMins {
		return maxCatchUpWindowMins
	}
	return mins
}

func catchUpWindowOf(sch *PipelineSchedule) time.Duration {
	mins := defaultCatchUpWindowMins
	if sch != nil {
		mins = normalizeCatchUpWindowMins(sch.CatchUpWindowMins)
	}
	return time.Duration(mins) * time.Minute
}

// formatCatchUpWindow 把窗口时长写成界面/通知里好读的形式
func formatCatchUpWindow(d time.Duration) string {
	if d >= 24*time.Hour && d%(24*time.Hour) == 0 {
		return fmt.Sprintf("%d 天", int(d/(24*time.Hour)))
	}
	if d >= time.Hour && d%time.Hour == 0 {
		return fmt.Sprintf("%d 小时", int(d/time.Hour))
	}
	return fmt.Sprintf("%d 分钟", int(d/time.Minute))
}

// ---------------------------------------------------------------------------
// 触发基准：记录每条流水线「截至何时已经处理过」，重启后据此算出错过窗口
// ---------------------------------------------------------------------------

// scheduleMark 一条流水线的调度基准与上次补偿说明
type scheduleMark struct {
	PipelineID string `yaml:"pipelineId"`
	// Cron / Timezone 基准对应的调度表达式；表达式变了就重置基准，
	// 避免用新表达式去补旧表达式错过的时间段
	Cron     string `yaml:"cron,omitempty"`
	Timezone string `yaml:"timezone,omitempty"`
	// LastFiredAt 最近一次已处理的触发时刻（RFC3339）。只前进不后退，
	// 防止系统时间回拨后把基准拉回去、重复补偿同一批触发
	LastFiredAt string `yaml:"lastFiredAt,omitempty"`
	// LastCatchUp 最近一次错过补偿的说明，供界面展示
	LastCatchUp string `yaml:"lastCatchUp,omitempty"`
}

type scheduleStateFile struct {
	Items []scheduleMark `yaml:"items"`
}

type scheduleState struct {
	mu    sync.Mutex
	marks map[string]scheduleMark
}

func loadScheduleState() *scheduleState {
	st := &scheduleState{marks: map[string]scheduleMark{}}
	root, err := homeDir()
	if err != nil {
		data.AppLogf("[pipeline] 解析配置目录失败，调度基准不可用: %v", err)
		return st
	}
	b, err := os.ReadFile(join(root, pipelineScheduleStateFile))
	if err != nil {
		return st
	}
	var f scheduleStateFile
	if yaml.Unmarshal(b, &f) != nil {
		return st
	}
	for _, m := range f.Items {
		if m.PipelineID != "" {
			st.marks[m.PipelineID] = m
		}
	}
	return st
}

func (st *scheduleState) saveLocked() {
	root, err := homeDir()
	if err != nil {
		data.AppLogf("[pipeline] 解析配置目录失败，调度基准未落盘: %v", err)
		return
	}
	list := make([]scheduleMark, 0, len(st.marks))
	for _, m := range st.marks {
		list = append(list, m)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].PipelineID < list[j].PipelineID })
	b, err := yaml.Marshal(scheduleStateFile{Items: list})
	if err != nil {
		data.AppLogf("[pipeline] 序列化调度基准失败: %v", err)
		return
	}
	if err := writeFileAtomic(join(root, pipelineScheduleStateFile), b, 0600); err != nil {
		data.AppLogf("[pipeline] 写入调度基准失败: %v", err)
	}
}

// last 返回最近一次已处理的触发时刻
func (st *scheduleState) last(id string) (time.Time, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	m, ok := st.marks[id]
	if !ok || m.LastFiredAt == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, m.LastFiredAt)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// mark 记录「截至 at 的触发点都已处理」；时间回拨时保留较新的记录
func (st *scheduleState) mark(id, cron, tz string, at time.Time) {
	if id == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	m := st.marks[id]
	if old, err := time.Parse(time.RFC3339, m.LastFiredAt); err == nil && old.After(at) {
		return
	}
	m.PipelineID = id
	m.Cron = cron
	m.Timezone = tz
	m.LastFiredAt = at.Format(time.RFC3339)
	st.marks[id] = m
	st.saveLocked()
}

// ensure 校验触发基准对应的 cron/时区。表达式或时区被改过时把基准重置到当前时刻，
// 否则保存一次调度就会用新表达式去补一段本不属于它的历史。
func (st *scheduleState) ensure(id, cron, tz string, at time.Time) {
	if id == "" || cron == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	m, ok := st.marks[id]
	if !ok || (m.Cron == cron && m.Timezone == tz) {
		return
	}
	m.PipelineID = id
	m.Cron = cron
	m.Timezone = tz
	m.LastFiredAt = at.Format(time.RFC3339)
	m.LastCatchUp = "定时表达式已变更，错过补偿从本次起重新计时"
	st.marks[id] = m
	st.saveLocked()
}

// setNote 只更新补偿说明，不推进触发基准
func (st *scheduleState) setNote(id, note string) {
	if id == "" {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	m := st.marks[id]
	if m.LastCatchUp == note {
		return
	}
	m.PipelineID = id
	m.LastCatchUp = note
	st.marks[id] = m
	st.saveLocked()
}

func (st *scheduleState) get(id string) scheduleMark {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.marks[id]
}

// prune 丢弃已删除或不再定时执行的流水线基准，避免状态文件无限增长
func (st *scheduleState) prune(keep map[string]bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	changed := false
	for id := range st.marks {
		if !keep[id] {
			delete(st.marks, id)
			changed = true
		}
	}
	if changed {
		st.saveLocked()
	}
}

// ---------------------------------------------------------------------------
// 错过计算与补偿计划
// ---------------------------------------------------------------------------

// cronTimesBetween 列出 (after, upto] 内的触发时刻（升序），最多 limit 个。
// 系统时间回拨（after >= upto）时返回空，不做任何补偿。
func cronTimesBetween(expr CronExpr, loc *time.Location, after, upto time.Time, limit int) []time.Time {
	if limit <= 0 {
		limit = maxCatchUpCount
	}
	if !upto.After(after) {
		return nil
	}
	out := make([]time.Time, 0, 4)
	cur := after
	for len(out) < limit {
		n, ok := expr.Next(cur, loc)
		if !ok || n.After(upto) {
			break
		}
		out = append(out, n)
		cur = n
	}
	return out
}

// catchUpTimes 计算 last 到 now 之间错过的触发时刻，只回看策略窗口内的部分。
// truncated 表示枚举到上限，真实错过次数可能更多。
func catchUpTimes(sch *PipelineSchedule, expr CronExpr, loc *time.Location, last, now time.Time) (times []time.Time, window time.Duration, truncated bool) {
	window = catchUpWindowOf(sch)
	start := now.Add(-window)
	if last.After(start) {
		start = last
	}
	times = cronTimesBetween(expr, loc, start, now, maxCatchUpCount)
	return times, window, len(times) >= maxCatchUpCount
}

// catchUpPlan 一次补偿的执行计划
type catchUpPlan struct {
	// Missed 窗口内错过的触发次数
	Missed    int
	Truncated bool
	// Last 最近一次错过的触发时刻
	Last time.Time
	// Run 按策略实际要补跑的时刻（升序）；skip 时为空
	Run    []time.Time
	Window time.Duration
}

// planFromTimes 用已知的错过时刻按策略裁剪：
// skip 只统计；once 只保留最近一次；all 保留最近 maxCatchUpRuns 次。
func planFromTimes(sch *PipelineSchedule, times []time.Time, window time.Duration, truncated bool) catchUpPlan {
	plan := catchUpPlan{Missed: len(times), Truncated: truncated, Window: window}
	if len(times) == 0 {
		return plan
	}
	plan.Last = times[len(times)-1]
	switch normalizeCatchUpMode(sch.CatchUp) {
	case CatchUpOnce:
		plan.Run = times[len(times)-1:]
	case CatchUpAll:
		if len(times) > maxCatchUpRuns {
			times = times[len(times)-maxCatchUpRuns:]
		}
		plan.Run = times
	}
	return plan
}

// planCatchUp 计算 last 到 now 之间错过的触发，并按策略裁剪
func planCatchUp(sch *PipelineSchedule, expr CronExpr, loc *time.Location, last, now time.Time) catchUpPlan {
	times, window, truncated := catchUpTimes(sch, expr, loc, last, now)
	return planFromTimes(sch, times, window, truncated)
}

func (p catchUpPlan) missedText() string {
	if p.Truncated {
		return fmt.Sprintf("至少 %d 次", p.Missed)
	}
	return fmt.Sprintf("%d 次", p.Missed)
}

// ---------------------------------------------------------------------------
// 调度器上的补偿入口
// ---------------------------------------------------------------------------

// catchUpOnStart 应用启动后处理停机期间错过的触发点。
// 第一次见到某条流水线时只建立基准，不补跑，避免刚开定时就立刻执行一次。
func (sc *pipelineScheduler) catchUpOnStart() {
	defer func() {
		if r := recover(); r != nil {
			data.LogPanic("pipeline-catchup", r)
		}
	}()
	now := time.Now()
	for _, e := range sc.snapshot() {
		last, ok := sc.svc.scheduleState.last(e.pipelineID)
		if !ok {
			sc.svc.scheduleState.mark(e.pipelineID, e.schedule.Cron, e.schedule.Timezone, now)
			continue
		}
		sc.handleMissed(e, last, now, "应用未运行期间")
	}
}

// handleMissed 按策略处理 last 到 now 之间错过的触发，并推进基准。
// 基准先推进再补跑：宁可漏补，也不在下次重启时把同一批触发重复执行。
func (sc *pipelineScheduler) handleMissed(e scheduleEntry, last, now time.Time, phase string) {
	plan := planCatchUp(&e.schedule, e.expr, e.loc, last, now)
	sc.svc.scheduleState.mark(e.pipelineID, e.schedule.Cron, e.schedule.Timezone, now)
	sc.applyCatchUp(e, plan, phase)
}

// applyCatchUp 按已算好的计划提醒或补跑；补跑放到后台，不阻塞调度循环
func (sc *pipelineScheduler) applyCatchUp(e scheduleEntry, plan catchUpPlan, phase string) {
	if plan.Missed == 0 {
		return
	}
	if len(plan.Run) == 0 {
		sc.svc.scheduleState.setNote(e.pipelineID, fmt.Sprintf(
			"%s错过 %s（最近一次 %s），按跳过策略未补跑",
			phase, plan.missedText(), plan.Last.Format("2006-01-02 15:04")))
		sc.svc.notify(NotifyLevelWarn, NotifyKindPipeline, "定时运行已错过："+e.name,
			fmt.Sprintf("%s错过 %s触发，最近一次 %s；当前策略为不补跑，可在定时设置里改为补跑",
				phase, plan.missedText(), plan.Last.Format("2006-01-02 15:04")),
			e.pipelineID, 0, "")
		return
	}
	sc.svc.scheduleState.setNote(e.pipelineID, fmt.Sprintf(
		"%s错过 %s，正在补跑最近 %d 次", phase, plan.missedText(), len(plan.Run)))
	sc.svc.notify(NotifyLevelInfo, NotifyKindPipeline, "开始补跑错过的定时："+e.name,
		fmt.Sprintf("%s错过 %s触发，按策略补跑最近 %d 次（回看 %s）",
			phase, plan.missedText(), len(plan.Run), formatCatchUpWindow(plan.Window)),
		e.pipelineID, 0, "")
	go sc.runCatchUp(e, plan.Run, phase)
}

// runCatchUp 依次补跑错过的触发时刻。同一流水线不允许并发，
// 所以每次都等上一次运行结束再启下一次；等待超时或启动失败就停止后续补跑。
func (sc *pipelineScheduler) runCatchUp(e scheduleEntry, times []time.Time, phase string) {
	for i, at := range times {
		if err := sc.startCatchUpRun(e); err != nil {
			title := "补跑未启动：" + e.name
			note := fmt.Sprintf("补跑失败：原定 %s，%s", at.Format("2006-01-02 15:04"), err.Error())
			if errors.Is(err, errCatchUpBusy) {
				title = "补跑已中止：" + e.name
				note = fmt.Sprintf("补跑中止：上一次运行未在 %s 内结束，剩 %d 次未补",
					formatCatchUpWindow(catchUpWaitTimeout), len(times)-i)
			}
			sc.svc.scheduleState.setNote(e.pipelineID, note)
			sc.svc.notify(NotifyLevelWarn, NotifyKindPipeline, title, note, e.pipelineID, 0, "")
			return
		}
		sc.svc.scheduleState.setNote(e.pipelineID, fmt.Sprintf(
			"%s补跑 %d/%d：原定 %s", phase, i+1, len(times), at.Format("2006-01-02 15:04")))
	}
}

var errCatchUpBusy = errors.New("等待流水线空闲超时")

// startCatchUpRun 等流水线空闲后启动补跑；若恰好被其他运行抢先，等对方结束再试
func (sc *pipelineScheduler) startCatchUpRun(e scheduleEntry) error {
	deadline := time.Now().Add(catchUpWaitTimeout)
	for {
		if !sc.waitIdle(e.pipelineID, time.Until(deadline)) {
			return errCatchUpBusy
		}
		err := sc.runOnce(e, "catchup")
		if err == nil {
			return nil
		}
		// 同一流水线不允许并发：被抢先时等对方结束再试
		if !strings.Contains(err.Error(), "已有运行中的实例") {
			return err
		}
		if time.Now().After(deadline) {
			return errCatchUpBusy
		}
	}
}

// waitIdle 等待某条流水线当前运行结束；返回 false 表示超时或被调度器停止
func (sc *pipelineScheduler) waitIdle(pipelineID string, timeout time.Duration) bool {
	if !sc.svc.hasActivePipelineRun(pipelineID) {
		return true
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-sc.stop:
			return false
		case <-time.After(2 * time.Second):
		}
		if !sc.svc.hasActivePipelineRun(pipelineID) {
			return true
		}
	}
	return false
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

// PipelineScheduleState 调度运行状态（只读）：上次处理到的触发时刻与上次补偿说明
type PipelineScheduleState struct {
	PipelineID  string `json:"pipelineId"`
	LastFiredAt string `json:"lastFiredAt,omitempty"`
	LastCatchUp string `json:"lastCatchUp,omitempty"`
}

// PipelineScheduleState 供界面展示定时是否按时处理、有没有错过补偿
func (s *Service) PipelineScheduleState(id string) PipelineScheduleState {
	id = strings.TrimSpace(id)
	m := s.scheduleState.get(id)
	return PipelineScheduleState{PipelineID: id, LastFiredAt: m.LastFiredAt, LastCatchUp: m.LastCatchUp}
}
