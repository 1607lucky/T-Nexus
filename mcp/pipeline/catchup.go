package pipeline

import (
	"fmt"
	"strings"
	"time"
)

// 错过补偿策略
const (
	CatchUpSkip = "skip"
	CatchUpOnce = "once"
	CatchUpAll  = "all"

	DefaultCatchUpWindowMins = 24 * 60
	MaxCatchUpWindowMins     = 7 * 24 * 60
	MaxCatchUpRuns           = 5
	MaxCatchUpCount          = 100
	CatchUpWaitTimeout       = 2 * time.Hour
)

// NormalizeCatchUpMode 未知或空值一律按「不补跑」
func NormalizeCatchUpMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case CatchUpOnce:
		return CatchUpOnce
	case CatchUpAll:
		return CatchUpAll
	default:
		return CatchUpSkip
	}
}

// NormalizeCatchUpWindowMins 补偿窗口：默认 24 小时，限制在 5 分钟到 7 天
func NormalizeCatchUpWindowMins(mins int) int {
	if mins <= 0 {
		return DefaultCatchUpWindowMins
	}
	if mins < 5 {
		return 5
	}
	if mins > MaxCatchUpWindowMins {
		return MaxCatchUpWindowMins
	}
	return mins
}

// CatchUpWindowOf 从调度取窗口时长
func CatchUpWindowOf(sch *Schedule) time.Duration {
	mins := DefaultCatchUpWindowMins
	if sch != nil {
		mins = NormalizeCatchUpWindowMins(sch.CatchUpWindowMins)
	}
	return time.Duration(mins) * time.Minute
}

// FormatCatchUpWindow 可读窗口
func FormatCatchUpWindow(d time.Duration) string {
	if d >= 24*time.Hour && d%(24*time.Hour) == 0 {
		return fmt.Sprintf("%d 天", int(d/(24*time.Hour)))
	}
	if d >= time.Hour && d%time.Hour == 0 {
		return fmt.Sprintf("%d 小时", int(d/time.Hour))
	}
	return fmt.Sprintf("%d 分钟", int(d/time.Minute))
}

// CronTimesBetween 列出 (after, upto] 内的触发时刻（升序），最多 limit 个。
func CronTimesBetween(expr CronExpr, loc *time.Location, after, upto time.Time, limit int) []time.Time {
	if limit <= 0 {
		limit = MaxCatchUpCount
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

// CatchUpPlan 一次补偿的执行计划
type CatchUpPlan struct {
	Missed    int
	Truncated bool
	Last      time.Time
	Run       []time.Time
	Window    time.Duration
}

// CatchUpTimes 计算 last 到 now 之间错过的触发时刻
func CatchUpTimes(sch *Schedule, expr CronExpr, loc *time.Location, last, now time.Time) (times []time.Time, window time.Duration, truncated bool) {
	window = CatchUpWindowOf(sch)
	start := now.Add(-window)
	if last.After(start) {
		start = last
	}
	times = CronTimesBetween(expr, loc, start, now, MaxCatchUpCount)
	return times, window, len(times) >= MaxCatchUpCount
}

// PlanFromTimes 用已知的错过时刻按策略裁剪
func PlanFromTimes(sch *Schedule, times []time.Time, window time.Duration, truncated bool) CatchUpPlan {
	plan := CatchUpPlan{Missed: len(times), Truncated: truncated, Window: window}
	if len(times) == 0 {
		return plan
	}
	plan.Last = times[len(times)-1]
	mode := CatchUpSkip
	if sch != nil {
		mode = NormalizeCatchUpMode(sch.CatchUp)
	}
	switch mode {
	case CatchUpOnce:
		plan.Run = times[len(times)-1:]
	case CatchUpAll:
		if len(times) > MaxCatchUpRuns {
			times = times[len(times)-MaxCatchUpRuns:]
		}
		plan.Run = times
	}
	return plan
}

// PlanCatchUp 计算 last 到 now 之间错过的触发，并按策略裁剪
func PlanCatchUp(sch *Schedule, expr CronExpr, loc *time.Location, last, now time.Time) CatchUpPlan {
	times, window, truncated := CatchUpTimes(sch, expr, loc, last, now)
	return PlanFromTimes(sch, times, window, truncated)
}

// MissedText 错过次数文案
func (p CatchUpPlan) MissedText() string {
	if p.Truncated {
		return fmt.Sprintf("至少 %d 次", p.Missed)
	}
	return fmt.Sprintf("%d 次", p.Missed)
}
