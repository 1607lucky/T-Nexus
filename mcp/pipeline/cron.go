package pipeline

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CronExpr 五段式表达式（分 时 日 月 周），支持 * / a-b / */n / a-b/n / 逗号列表。
type CronExpr struct {
	minute  uint64
	hour    uint64
	dom     uint64
	month   uint64
	dow     uint64
	domStar bool
	dowStar bool
	text    string
}

func (c CronExpr) String() string { return c.text }

// DowBits 星期位图（测试与调试用）
func (c CronExpr) DowBits() uint64 { return c.dow }

// ParseCron 解析五段 cron
func ParseCron(expr string) (CronExpr, error) {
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
	if out.dow, out.dowStar, err = parseCronField(fields[4], 0, 7); err != nil {
		return CronExpr{}, fmt.Errorf("星期: %w", err)
	}
	if out.dow&(1<<7) != 0 {
		out.dow |= 1 << 0
		out.dow &^= 1 << 7
	}
	return out, nil
}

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

// Next 返回 after 之后的第一个匹配时刻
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

// SchedulePreview 校验结果 + 接下来几次触发时刻
type SchedulePreview struct {
	Valid bool     `json:"valid"`
	Error string   `json:"error,omitempty"`
	Next  []string `json:"next"`
}

// PreviewSchedule 校验 cron 并列出接下来 count 次触发时刻
func PreviewSchedule(cron, timezone string, count int) SchedulePreview {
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
	expr, err := ParseCron(cron)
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
