package mcp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"TNexus/data"
)

// PipelineSchedule 流水线定时调度。只允许人在界面配置：
// MCP 的 save_pipeline 不接受该字段，且 AI 一旦改过定义，调度会被关掉等人重新确认。
type PipelineSchedule struct {
	Enabled  bool   `yaml:"enabled" json:"enabled"`
	Cron     string `yaml:"cron,omitempty" json:"cron"`
	Timezone string `yaml:"timezone,omitempty" json:"timezone"`
	// CatchUp 错过补偿策略：skip 只提醒不补跑（默认）/ once 补最近一次 / all 依次补窗口内的几次
	CatchUp string `yaml:"catchUp,omitempty" json:"catchUp,omitempty"`
	// CatchUpWindowMins 只补偿最近多少分钟内错过的触发点，默认 24 小时（上限 7 天）
	CatchUpWindowMins int `yaml:"catchUpWindowMins,omitempty" json:"catchUpWindowMins,omitempty"`
}

// CronExpr 五段式表达式（分 时 日 月 周），支持 * / a-b / */n / a-b/n / 逗号列表。
type CronExpr struct {
	minute uint64 // bit 0-59
	hour   uint64 // bit 0-23
	dom    uint64 // bit 1-31
	month  uint64 // bit 1-12
	dow    uint64 // bit 0-6（0=周日）
	// starred 记录该字段是否为 *，用于日/周的标准 OR 语义
	domStar bool
	dowStar bool
	text    string
}

func (c CronExpr) String() string { return c.text }

func parseCron(expr string) (CronExpr, error) {
	expr = strings.TrimSpace(expr)
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return CronExpr{}, fmt.Errorf("需要 5 段（分 时 日 月 周），当前 %d 段", len(fields))
	}
	out := CronExpr{text: expr}
	var err error
	if out.minute, _, err = parseCronField(fields[0], 0, 59); err != nil {
		return CronExpr{}, fmt.Errorf("分钟: %w", err)
	}
	if out.hour, _, err = parseCronField(fields[1], 0, 23); err != nil {
		return CronExpr{}, fmt.Errorf("小时: %w", err)
	}
	if out.dom, out.domStar, err = parseCronField(fields[2], 1, 31); err != nil {
		return CronExpr{}, fmt.Errorf("日: %w", err)
	}
	if out.month, _, err = parseCronField(fields[3], 1, 12); err != nil {
		return CronExpr{}, fmt.Errorf("月: %w", err)
	}
	// 周字段允许 0-7（7 也是周日），解析后再把 7 归并到 0
	if out.dow, out.dowStar, err = parseCronField(fields[4], 0, 7); err != nil {
		return CronExpr{}, fmt.Errorf("星期: %w", err)
	}
	if out.dow&(1<<7) != 0 {
		out.dow |= 1 << 0
		out.dow &^= 1 << 7
	}
	return out, nil
}

// parseCronField 解析单个字段；返回位图与是否为 *。
func parseCronField(field string, lo, hi int) (uint64, bool, error) {
	field = strings.TrimSpace(field)
	if field == "" {
		return 0, false, fmt.Errorf("字段为空")
	}
	star := field == "*"
	var bits uint64
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		step := 1
		if i := strings.Index(part, "/"); i >= 0 {
			n, err := strconv.Atoi(part[i+1:])
			if err != nil || n <= 0 {
				return 0, false, fmt.Errorf("步长非法: %s", part)
			}
			step = n
			part = part[:i]
		}
		var start, end int
		switch {
		case part == "*":
			start, end = lo, hi
		case strings.Contains(part, "-"):
			segs := strings.SplitN(part, "-", 2)
			a, e1 := strconv.Atoi(segs[0])
			b, e2 := strconv.Atoi(segs[1])
			if e1 != nil || e2 != nil {
				return 0, false, fmt.Errorf("范围非法: %s", part)
			}
			start, end = a, b
		default:
			v, err := strconv.Atoi(part)
			if err != nil {
				return 0, false, fmt.Errorf("取值非法: %s", part)
			}
			start, end = v, v
		}
		if start < lo || end > hi || start > end {
			return 0, false, fmt.Errorf("超出范围 %d-%d: %s", lo, hi, part)
		}
		for v := start; v <= end; v += step {
			bits |= 1 << uint(v)
		}
	}
	if bits == 0 {
		return 0, false, fmt.Errorf("未匹配任何取值: %s", field)
	}
	return bits, star, nil
}

// Next 返回 after 之后的第一个匹配时刻（本地时区或指定时区）。
func (c CronExpr) Next(after time.Time, loc *time.Location) (time.Time, bool) {
	if loc == nil {
		loc = time.Local
	}
	cur := after.In(loc).Truncate(time.Minute).Add(time.Minute)
	limit := cur.AddDate(5, 0, 0)
	for cur.Before(limit) {
		if c.month&(1<<uint(int(cur.Month()))) == 0 {
			cur = time.Date(cur.Year(), cur.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, 1, 0)
			continue
		}
		if !c.dayMatches(cur) {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day(), 0, 0, 0, 0, loc).AddDate(0, 0, 1)
			continue
		}
		if c.hour&(1<<uint(cur.Hour())) == 0 {
			cur = time.Date(cur.Year(), cur.Month(), cur.Day(), cur.Hour(), 0, 0, 0, loc).Add(time.Hour)
			continue
		}
		if c.minute&(1<<uint(cur.Minute())) == 0 {
			cur = cur.Add(time.Minute)
			continue
		}
		return cur, true
	}
	return time.Time{}, false
}

// dayMatches 日与周同时受限时按标准 cron 取 OR，只有一个受限则按该字段。
func (c CronExpr) dayMatches(t time.Time) bool {
	domOK := c.dom&(1<<uint(t.Day())) != 0
	dowOK := c.dow&(1<<uint(int(t.Weekday()))) != 0
	switch {
	case c.domStar && c.dowStar:
		return true
	case c.domStar:
		return dowOK
	case c.dowStar:
		return domOK
	default:
		return domOK || dowOK
	}
}

type scheduleEntry struct {
	pipelineID string
	name       string
	expr       CronExpr
	loc        *time.Location
	next       time.Time
	schedule   PipelineSchedule
}

// pipelineScheduler 单 goroutine 轮询最近的下次运行时刻
type pipelineScheduler struct {
	svc  *Service
	mu   sync.Mutex
	list []scheduleEntry
	stop chan struct{}
	once sync.Once
}

func newPipelineScheduler(svc *Service) *pipelineScheduler {
	return &pipelineScheduler{svc: svc, stop: make(chan struct{})}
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

	sc.reload()
	if !s.goBackground("pipeline-scheduler", sc.loop) {
		// 生命周期已关闭（Stop 并发执行中），刚建的调度器不能留着挂起
		s.schedMu.Lock()
		if s.scheduler == sc {
			s.scheduler = nil
		}
		s.schedMu.Unlock()
		return
	}
	// 停机/休眠期间错过的触发点放到后台补，不拖慢启动
	s.goBackground("pipeline-catchup", sc.catchUpOnStart)
}

func (s *Service) stopPipelineScheduler() {
	s.schedMu.Lock()
	sc := s.scheduler
	s.scheduler = nil
	s.schedMu.Unlock()
	if sc != nil {
		sc.once.Do(func() { close(sc.stop) })
	}
}

// RefreshPipelineSchedules 流水线保存/删除/确认后重载调度表
func (s *Service) RefreshPipelineSchedules() {
	s.schedMu.Lock()
	sc := s.scheduler
	s.schedMu.Unlock()
	if sc != nil {
		sc.reload()
	}
}

func (sc *pipelineScheduler) reload() {
	now := time.Now()
	entries := make([]scheduleEntry, 0, 8)
	for _, p := range sc.svc.applyPipelineGuards(sc.svc.listPipelineRecords()) {
		if p.Schedule == nil || !p.Schedule.Enabled || strings.TrimSpace(p.Schedule.Cron) == "" {
			continue
		}
		expr, err := parseCron(p.Schedule.Cron)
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
		// 表达式/时区改过时重置触发基准，别用新表达式补旧历史
		sc.svc.scheduleState.ensure(p.ID, p.Schedule.Cron, p.Schedule.Timezone, now)
		entries = append(entries, scheduleEntry{
			pipelineID: p.ID, name: p.Name, expr: expr, loc: loc, next: next,
			schedule: *p.Schedule,
		})
	}
	sc.mu.Lock()
	sc.list = entries
	sc.mu.Unlock()
	// 已删除或不再定时的流水线，丢弃其触发基准
	keep := make(map[string]bool, len(entries))
	for _, e := range entries {
		keep[e.pipelineID] = true
	}
	sc.svc.scheduleState.prune(keep)
}

// snapshot 复制当前调度表，供补偿逻辑在锁外遍历
func (sc *pipelineScheduler) snapshot() []scheduleEntry {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	out := make([]scheduleEntry, len(sc.list))
	copy(out, sc.list)
	return out
}

func (sc *pipelineScheduler) loop() {
	for {
		sc.mu.Lock()
		var next time.Time
		for _, e := range sc.list {
			if next.IsZero() || e.next.Before(next) {
				next = e.next
			}
		}
		sc.mu.Unlock()

		if next.IsZero() {
			select {
			case <-sc.stop:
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
		case <-sc.stop:
			timer.Stop()
			return
		case <-timer.C:
			sc.fireSafe()
		}
	}
}

// fireSafe 隔离单次调度触发的 panic，避免整个定时器 goroutine 因此退出。
func (sc *pipelineScheduler) fireSafe() {
	defer func() {
		if r := recover(); r != nil {
			data.LogPanic("pipeline-scheduler", r)
		}
	}()
	sc.fire()
}

// fire 触发所有到期条目，并把各自的 next 推进到下一时刻
func (sc *pipelineScheduler) fire() {
	now := time.Now()
	sc.mu.Lock()
	var due []scheduleEntry
	for i := range sc.list {
		if sc.list[i].next.After(now) {
			continue
		}
		due = append(due, sc.list[i])
		if n, ok := sc.list[i].expr.Next(now, sc.list[i].loc); ok {
			sc.list[i].next = n
		} else {
			sc.list[i].next = time.Time{}
		}
	}
	sc.mu.Unlock()

	for _, e := range due {
		sc.handleDue(e, now)
	}
}

// handleDue 处理一次到期。若距上次处理已跨过多个周期（电脑休眠、定时器被长时间
// 阻塞），最后一个周期按正常定时执行，多出来的部分按补偿策略处理。
func (sc *pipelineScheduler) handleDue(e scheduleEntry, now time.Time) {
	last, ok := sc.svc.scheduleState.last(e.pipelineID)
	if !ok || !now.After(last) {
		sc.svc.scheduleState.mark(e.pipelineID, e.schedule.Cron, e.schedule.Timezone, now)
		sc.run(e, "schedule")
		return
	}
	times := cronTimesBetween(e.expr, e.loc, last, now, maxCatchUpCount)
	// 无论补不补，基准都要先推进到 now：补跑是异步的，回头会重复补同一批触发
	sc.svc.scheduleState.mark(e.pipelineID, e.schedule.Cron, e.schedule.Timezone, now)
	if len(times) <= 1 {
		sc.run(e, "schedule")
		return
	}
	// 先启当前这次正常定时，再让补跑排队：补跑会等当前运行结束，不会互相抢
	sc.run(e, "schedule")
	// 最后一次算正常定时，中间多出来的部分才是错过
	missed := times[:len(times)-1]
	plan := planFromTimes(&e.schedule, missed, catchUpWindowOf(&e.schedule), len(times) >= maxCatchUpCount)
	sc.applyCatchUp(e, plan, "系统休眠或卡顿期间")
}

// run 触发一次调度；定义被外部改过、已停用或已有运行实例时跳过并通知。
func (sc *pipelineScheduler) run(e scheduleEntry, trigger string) {
	err := sc.runOnce(e, trigger)
	if err == nil {
		return
	}
	title := "定时运行未启动：" + e.name
	if strings.HasPrefix(err.Error(), "[notfound]") {
		title = "定时任务已失效：" + e.name
	}
	if trigger == "catchup" {
		title = "补跑未启动：" + e.name
	}
	sc.svc.notify(NotifyLevelWarn, NotifyKindPipeline, title, err.Error(), e.pipelineID, 0, "")
}

// runOnce 直接用最新定义启动一次运行，不弹通知（由调用方决定怎么上报）
func (sc *pipelineScheduler) runOnce(e scheduleEntry, trigger string) error {
	svc := sc.svc
	p, err := svc.PipelineByID(e.pipelineID)
	if err != nil {
		return wrapErr("[notfound]", "流水线不存在，已停止调度")
	}
	if !p.Enabled {
		return fmt.Errorf("流水线已停用")
	}
	if p.Tampered {
		return fmt.Errorf("流水线定义在平台外被修改，请先在界面确认后再恢复调度")
	}
	_, err = svc.StartPipelineRunWithVars(context.Background(), p, "schedule", trigger, nil)
	return err
}

// ---------------------------------------------------------------------------
// 人侧接口：调度只能由界面设置，MCP 侧没有任何工具能改它
// ---------------------------------------------------------------------------

// SchedulePreview 校验结果 + 接下来几次触发时刻，供界面保存前给人看
type SchedulePreview struct {
	Valid bool     `json:"valid"`
	Error string   `json:"error,omitempty"`
	Next  []string `json:"next"`
}

// PreviewPipelineSchedule 校验 cron 并列出接下来 count 次触发时刻（本地或指定时区）。
// 不依赖 Service，界面边输入边校验也能用。
func PreviewPipelineSchedule(cron, timezone string, count int) SchedulePreview {
	cron = strings.TrimSpace(cron)
	if cron == "" {
		return SchedulePreview{Error: "cron 表达式为空"}
	}
	loc := time.Local
	if tz := strings.TrimSpace(timezone); tz != "" {
		l, err := time.LoadLocation(tz)
		if err != nil {
			return SchedulePreview{Error: "时区无效: " + tz}
		}
		loc = l
	}
	expr, err := parseCron(cron)
	if err != nil {
		return SchedulePreview{Error: err.Error()}
	}
	if count <= 0 {
		count = 8
	}
	if count > 20 {
		count = 20
	}
	next := make([]string, 0, count)
	cur := time.Now()
	for i := 0; i < count; i++ {
		t, ok := expr.Next(cur, loc)
		if !ok {
			if i == 0 {
				return SchedulePreview{Error: "表达式在 5 年内没有可执行时刻"}
			}
			break
		}
		next = append(next, t.Format(time.RFC3339))
		cur = t
	}
	return SchedulePreview{Valid: true, Next: next}
}

// SetPipelineSchedule 开关或修改定时调度。只给界面用：
// MCP 的任何工具都没有这个能力，避免 AI 自己排一个无人盯守的执行时间。
// catchUp 是停机/休眠错过后是否补跑，catchUpWindowMins 是回看窗口（0 用默认 24 小时）。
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
