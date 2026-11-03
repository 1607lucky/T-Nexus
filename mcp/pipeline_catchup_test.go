package mcp

import (
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// 错过时刻枚举与补偿计划
// ---------------------------------------------------------------------------

func TestCronTimesBetween(t *testing.T) {
	expr, err := parseCron("0 3 * * *")
	if err != nil {
		t.Fatalf("解析 cron 失败: %v", err)
	}
	upto := time.Date(2026, 3, 10, 4, 0, 0, 0, time.UTC)
	from := upto.Add(-72 * time.Hour)
	got := cronTimesBetween(expr, time.UTC, from, upto, 10)
	if len(got) != 3 {
		t.Fatalf("72 小时内应有 3 次触发，实际 %d: %v", len(got), got)
	}
	if want := "2026-03-10T03:00:00Z"; got[2].Format(time.RFC3339) != want {
		t.Errorf("最后一次触发 = %s，期望 %s", got[2].Format(time.RFC3339), want)
	}
	// 系统时间回拨：区间反向时不做任何补偿
	if got := cronTimesBetween(expr, time.UTC, upto, from, 10); len(got) != 0 {
		t.Errorf("时间回拨应返回空，实际 %v", got)
	}
	// 枚举上限生效
	if got := cronTimesBetween(expr, time.UTC, from, upto, 2); len(got) != 2 {
		t.Errorf("limit=2 应只返回 2 个，实际 %d", len(got))
	}
}

func TestPlanFromTimesStrategies(t *testing.T) {
	base := time.Date(2026, 3, 10, 3, 0, 0, 0, time.UTC)
	times := []time.Time{base, base.Add(time.Hour), base.Add(2 * time.Hour)}

	skip := planFromTimes(&PipelineSchedule{CatchUp: CatchUpSkip}, times, 24*time.Hour, false)
	if skip.Missed != 3 || len(skip.Run) != 0 {
		t.Fatalf("skip 应只统计不补跑: %+v", skip)
	}
	if !skip.Last.Equal(times[2]) {
		t.Fatalf("最近一次错过 = %s，期望 %s", skip.Last, times[2])
	}

	once := planFromTimes(&PipelineSchedule{CatchUp: CatchUpOnce}, times, 24*time.Hour, false)
	if len(once.Run) != 1 || !once.Run[0].Equal(times[2]) {
		t.Fatalf("once 应只补最近一次: %+v", once.Run)
	}

	many := make([]time.Time, 8)
	for i := range many {
		many[i] = base.Add(time.Duration(i) * time.Hour)
	}
	all := planFromTimes(&PipelineSchedule{CatchUp: CatchUpAll}, many, 24*time.Hour, false)
	if len(all.Run) != maxCatchUpRuns {
		t.Fatalf("all 最多补 %d 次，实际 %d", maxCatchUpRuns, len(all.Run))
	}
	if !all.Run[len(all.Run)-1].Equal(many[7]) {
		t.Fatalf("all 应优先补最近的触发: %v", all.Run)
	}
	if all.Missed != 8 {
		t.Fatalf("错过总数应保持 8，实际 %d", all.Missed)
	}
}

// 基准只前进不后退；定时表达式变化时重置，避免用新表达式补旧历史
func TestScheduleStateMonotonicAndEnsure(t *testing.T) {
	s, _ := newGuardTestService(t)
	now := time.Now().Truncate(time.Second)
	s.scheduleState.mark("p1", "0 3 * * *", "UTC", now)
	s.scheduleState.mark("p1", "0 3 * * *", "UTC", now.Add(-time.Hour))
	last, ok := s.scheduleState.last("p1")
	if !ok || !last.Equal(now) {
		t.Fatalf("时间回拨不应把基准拉回: %v", last)
	}

	s.scheduleState.ensure("p1", "0 4 * * *", "UTC", now.Add(time.Minute))
	last, _ = s.scheduleState.last("p1")
	if !last.Equal(now.Add(time.Minute)) {
		t.Fatalf("cron 变更后基准应重置到当前时刻，实际 %v", last)
	}
	if note := s.scheduleState.get("p1").LastCatchUp; !strings.Contains(note, "重新计时") {
		t.Fatalf("cron 变更后应留下说明，实际 %q", note)
	}
	// 表达式没变时 ensure 不动基准
	s.scheduleState.ensure("p1", "0 4 * * *", "UTC", now.Add(2*time.Minute))
	if last, _ := s.scheduleState.last("p1"); !last.Equal(now.Add(time.Minute)) {
		t.Fatalf("表达式未变不应重置基准，实际 %v", last)
	}
}

// 未知策略按不补跑处理，旧配置升级后不会突然开始补执行
func TestNormalizeCatchUp(t *testing.T) {
	if got := normalizeCatchUpMode(""); got != CatchUpSkip {
		t.Errorf("空策略应为 skip，实际 %q", got)
	}
	if got := normalizeCatchUpMode("ONCE"); got != CatchUpOnce {
		t.Errorf("大小写不敏感，实际 %q", got)
	}
	if got := normalizeCatchUpWindowMins(0); got != defaultCatchUpWindowMins {
		t.Errorf("0 应回落到默认窗口，实际 %d", got)
	}
	if got := normalizeCatchUpWindowMins(1 << 20); got != maxCatchUpWindowMins {
		t.Errorf("超大窗口应被截断，实际 %d", got)
	}
	if got := formatCatchUpWindow(48 * time.Hour); got != "2 天" {
		t.Errorf("窗口文案 = %q", got)
	}
}

// ---------------------------------------------------------------------------
// 调度器上的补偿行为
// ---------------------------------------------------------------------------

func saveWaitPipeline(t *testing.T, s *Service) Pipeline {
	t.Helper()
	p, err := s.SavePipeline(Pipeline{
		Name:    "补偿测试流水线",
		Enabled: true,
		Stages: []PipelineStage{{
			Name:  "等待",
			Tasks: []PipelineTask{{Name: "wait", Type: PipelineTaskWait, WaitSecs: 1}},
		}},
	})
	if err != nil {
		t.Fatalf("保存测试流水线失败: %v", err)
	}
	return p
}

func waitRunTrigger(t *testing.T, s *Service, pipelineID, trigger string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, r := range s.ListPipelineRuns(pipelineID, 20) {
			if r.Trigger == trigger {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s 内没有出现 %s 触发的运行记录", timeout, trigger)
}

// 启动补偿：停机 26 小时、策略补最近一次，恢复后应补跑一次
func TestSchedulerCatchUpOnStartOnce(t *testing.T) {
	s, _ := newGuardTestService(t)
	p := saveWaitPipeline(t, s)
	if _, err := s.SetPipelineSchedule(p.ID, true, "0 3 * * *", "UTC", CatchUpOnce, 1440); err != nil {
		t.Fatalf("设置定时失败: %v", err)
	}

	sc := newPipelineScheduler(s)
	sc.reload()
	// 上次处理停在 26 小时前：24 小时窗口内至少有一次 03:00
	s.scheduleState.mark(p.ID, "0 3 * * *", "UTC", time.Now().UTC().Add(-26*time.Hour))

	sc.catchUpOnStart()
	waitRunTrigger(t, s, p.ID, "catchup", 8*time.Second)

	if note := s.scheduleState.get(p.ID).LastCatchUp; !strings.Contains(note, "补跑") {
		t.Fatalf("补偿说明应记录补跑，实际 %q", note)
	}
}

// 启动补偿：策略为不补跑时只通知，不启动运行
func TestSchedulerCatchUpOnStartSkip(t *testing.T) {
	s, _ := newGuardTestService(t)
	p := saveWaitPipeline(t, s)
	if _, err := s.SetPipelineSchedule(p.ID, true, "0 3 * * *", "UTC", CatchUpSkip, 1440); err != nil {
		t.Fatalf("设置定时失败: %v", err)
	}

	sc := newPipelineScheduler(s)
	sc.reload()
	s.scheduleState.mark(p.ID, "0 3 * * *", "UTC", time.Now().UTC().Add(-26*time.Hour))

	sc.catchUpOnStart()
	time.Sleep(300 * time.Millisecond)

	if runs := s.ListPipelineRuns(p.ID, 10); len(runs) != 0 {
		t.Fatalf("skip 策略不应启动运行，实际 %d 条", len(runs))
	}
	found := false
	for _, n := range s.ListNotifications(20) {
		if strings.Contains(n.Title, "错过") {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("skip 策略应留下「定时运行已错过」通知")
	}
}

// 休眠/卡顿：定时器一次跨越多个周期时，多出来的部分按策略补，当前这次仍算正常定时
func TestSchedulerHandleDueCatchesSleep(t *testing.T) {
	s, _ := newGuardTestService(t)
	p := saveWaitPipeline(t, s)
	if _, err := s.SetPipelineSchedule(p.ID, true, "* * * * *", "UTC", CatchUpOnce, 60); err != nil {
		t.Fatalf("设置定时失败: %v", err)
	}

	expr, err := parseCron("* * * * *")
	if err != nil {
		t.Fatalf("解析 cron 失败: %v", err)
	}
	sc := newPipelineScheduler(s)
	sc.reload()
	now := time.Now()
	s.scheduleState.mark(p.ID, "* * * * *", "UTC", now.Add(-5*time.Minute))

	entry := scheduleEntry{
		pipelineID: p.ID,
		name:       p.Name,
		expr:       expr,
		loc:        time.UTC,
		schedule:   PipelineSchedule{Enabled: true, Cron: "* * * * *", Timezone: "UTC", CatchUp: CatchUpOnce, CatchUpWindowMins: 60},
	}
	sc.handleDue(entry, now)

	// 正常定时一次 + 策略补最近一次
	waitRunTrigger(t, s, p.ID, "schedule", 5*time.Second)
	waitRunTrigger(t, s, p.ID, "catchup", 10*time.Second)
}
