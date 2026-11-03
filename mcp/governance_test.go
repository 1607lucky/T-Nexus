package mcp

import (
	"context"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// cron 解析与下次触发
// ---------------------------------------------------------------------------

func TestParseCronValid(t *testing.T) {
	cases := []string{
		"* * * * *",
		"*/15 * * * *",
		"0 3 * * *",
		"0 0 1 * *",
		"0 0 * * 7",
		"0 0 * * 0-7",
		"5,35 8-18/2 * * 1-5",
		"0 0 1,15 * *",
		"30 6 * 1-12 0",
	}
	for _, expr := range cases {
		if _, err := parseCron(expr); err != nil {
			t.Errorf("%q 应可解析，却报错: %v", expr, err)
		}
	}
}

func TestParseCronInvalid(t *testing.T) {
	cases := []string{
		"",
		"* * * *",
		"* * * * * *",
		"60 * * * *",
		"* 24 * * *",
		"* * 0 * *",
		"* * * 13 *",
		"* * * * 8",
		"*/0 * * * *",
		"5-1 * * * *",
		"a * * * *",
	}
	for _, expr := range cases {
		if _, err := parseCron(expr); err == nil {
			t.Errorf("%q 应被拒绝", expr)
		}
	}
}

func TestCronNextSamples(t *testing.T) {
	utc := time.UTC
	cases := []struct {
		expr string
		from string
		want string
	}{
		{"*/15 * * * *", "2026-01-01T10:07:00Z", "2026-01-01T10:15:00Z"},
		{"0 3 * * *", "2026-01-01T04:00:00Z", "2026-01-02T03:00:00Z"},
		{"0 0 1 * *", "2026-01-02T00:00:00Z", "2026-02-01T00:00:00Z"},
		{"30 23 * * *", "2026-03-09T23:31:00Z", "2026-03-10T23:30:00Z"},
	}
	for _, c := range cases {
		expr, err := parseCron(c.expr)
		if err != nil {
			t.Fatalf("%q 解析失败: %v", c.expr, err)
		}
		from, err := time.Parse(time.RFC3339, c.from)
		if err != nil {
			t.Fatalf("测试时间解析失败: %v", err)
		}
		got, ok := expr.Next(from, utc)
		if !ok {
			t.Fatalf("%q 在 5 年内无触发", c.expr)
		}
		if got.Format(time.RFC3339) != c.want {
			t.Errorf("%q 从 %s 的下次触发 = %s，期望 %s",
				c.expr, c.from, got.Format(time.RFC3339), c.want)
		}
	}
}

// 日与周同时受限时按标准 cron 取 OR：每月 1 号「或」每周一
func TestCronDayOfMonthOrWeekday(t *testing.T) {
	expr, err := parseCron("0 0 1 * 1")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	from, _ := time.Parse(time.RFC3339, "2026-01-02T00:00:00Z") // 周五
	got, ok := expr.Next(from, time.UTC)
	if !ok {
		t.Fatal("应有触发时刻")
	}
	// 2026-01-05 是周一，早于 2026-02-01
	if want := "2026-01-05T00:00:00Z"; got.Format(time.RFC3339) != want {
		t.Errorf("dom/dow OR 语义错误: 得到 %s，期望 %s", got.Format(time.RFC3339), want)
	}
}

// 7 是周日的别名，必须与 0 等价（旧实现会在范围校验处直接拒绝 7）
func TestCronSundayAlias(t *testing.T) {
	seven, err := parseCron("0 0 * * 7")
	if err != nil {
		t.Fatalf(`"0 0 * * 7" 解析失败: %v`, err)
	}
	zero, err := parseCron("0 0 * * 0")
	if err != nil {
		t.Fatalf(`"0 0 * * 0" 解析失败: %v`, err)
	}
	if seven.dow != zero.dow {
		t.Fatalf("周字段 7 与 0 不等价: 7 -> %b, 0 -> %b", seven.dow, zero.dow)
	}
	from, _ := time.Parse(time.RFC3339, "2026-01-01T00:00:00Z") // 周四
	got, ok := seven.Next(from, time.UTC)
	if !ok {
		t.Fatal("应有触发时刻")
	}
	if want := "2026-01-04T00:00:00Z"; got.Format(time.RFC3339) != want {
		t.Errorf("下次周日 = %s，期望 %s", got.Format(time.RFC3339), want)
	}
}

func TestPreviewPipelineSchedule(t *testing.T) {
	if pv := PreviewPipelineSchedule("", "", 3); pv.Valid || pv.Error == "" {
		t.Fatalf("空表达式应报错: %+v", pv)
	}
	if pv := PreviewPipelineSchedule("* * * *", "", 3); pv.Valid {
		t.Fatalf("段数不足应报错: %+v", pv)
	}
	if pv := PreviewPipelineSchedule("* * * * *", "Mars/Olympus", 3); pv.Valid {
		t.Fatalf("非法时区应报错: %+v", pv)
	}
	pv := PreviewPipelineSchedule("*/15 * * * *", "UTC", 3)
	if !pv.Valid {
		t.Fatalf("合法表达式被拒: %+v", pv)
	}
	if len(pv.Next) != 3 {
		t.Fatalf("应给出 3 次触发，实际 %d", len(pv.Next))
	}
	var last time.Time
	for _, s := range pv.Next {
		cur, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatalf("触发时刻格式错误 %q: %v", s, err)
		}
		if !last.IsZero() && !cur.After(last) {
			t.Fatalf("触发时刻未递增: %s 在 %s 之后", s, last.Format(time.RFC3339))
		}
		last = cur
	}
}

// ---------------------------------------------------------------------------
// 定时调度：只能人设，AI 改定义即停用
// ---------------------------------------------------------------------------

func TestSetPipelineSchedule(t *testing.T) {
	s, _ := newGuardTestService(t)
	p := seedPipeline(t, s)

	if _, err := s.SetPipelineSchedule(p.ID, true, "", "", "skip", 0); err == nil {
		t.Fatal("开启调度但没填 cron 应被拒绝")
	}
	if _, err := s.SetPipelineSchedule(p.ID, true, "bad cron", "", "skip", 0); err == nil {
		t.Fatal("非法 cron 应被拒绝")
	}

	saved, err := s.SetPipelineSchedule(p.ID, true, "0 3 * * *", "UTC", "once", 120)
	if err != nil {
		t.Fatalf("保存调度失败: %v", err)
	}
	if saved.Schedule == nil || !saved.Schedule.Enabled || saved.Schedule.Cron != "0 3 * * *" {
		t.Fatalf("调度未按预期保存: %+v", saved.Schedule)
	}

	// 重新读盘要能拿到同一份调度
	again, err := s.PipelineByID(p.ID)
	if err != nil {
		t.Fatalf("重新读取失败: %v", err)
	}
	if again.Schedule == nil || !again.Schedule.Enabled || again.Schedule.Timezone != "UTC" {
		t.Fatalf("调度未持久化: %+v", again.Schedule)
	}

	// 关闭时保留 cron，方便人一键重开
	off, err := s.SetPipelineSchedule(p.ID, false, "0 3 * * *", "UTC", "once", 120)
	if err != nil {
		t.Fatalf("关闭调度失败: %v", err)
	}
	if off.Schedule == nil || off.Schedule.Enabled {
		t.Fatalf("调度应已停用: %+v", off.Schedule)
	}
	if off.Schedule.Cron != "0 3 * * *" {
		t.Fatalf("停用后 cron 应保留，实际 %q", off.Schedule.Cron)
	}
}

// AI 的 save_pipeline 改过定义后，人开的定时必须自动停用（cron 保留）
func TestAISavePipelineDisablesSchedule(t *testing.T) {
	s, _ := newGuardTestService(t)
	p := seedPipeline(t, s)
	if _, err := s.SetPipelineSchedule(p.ID, true, "0 3 * * *", "UTC", "skip", 0); err != nil {
		t.Fatalf("预置调度失败: %v", err)
	}

	id := p.ID
	got, err := s.pipelineFromSaveArgs(SavePipelineArgs{
		ID:   &id,
		Name: "发布流水线 v2",
		Stages: []PipelineStageInput{{
			Name:  "构建",
			Tasks: []PipelineTaskInput{{Name: "build", Type: "shell", Script: "echo two"}},
		}},
	})
	if err != nil {
		t.Fatalf("AI 保存失败: %v", err)
	}
	if got.Schedule == nil {
		t.Fatal("AI 改定义后应保留 cron 供人重开，实际被清空")
	}
	if got.Schedule.Enabled {
		t.Fatal("AI 改定义后调度必须停用")
	}
	if got.Schedule.Cron != "0 3 * * *" {
		t.Fatalf("cron 应原样保留，实际 %q", got.Schedule.Cron)
	}
}

// 人侧保存（界面只改定义、不带 schedule）不能顺手把定时删掉
func TestSavePipelineKeepsHumanSchedule(t *testing.T) {
	s, _ := newGuardTestService(t)
	p := seedPipeline(t, s)
	saved, err := s.SetPipelineSchedule(p.ID, true, "0 3 * * *", "UTC", "skip", 0)
	if err != nil {
		t.Fatalf("预置调度失败: %v", err)
	}

	saved.Schedule = nil // 模拟界面提交时未包含 schedule
	saved.Name = "改名后"
	got, err := s.SavePipeline(saved)
	if err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	if got.Schedule == nil || !got.Schedule.Enabled || got.Schedule.Cron != "0 3 * * *" {
		t.Fatalf("人侧保存不应丢失定时: %+v", got.Schedule)
	}
}

// ---------------------------------------------------------------------------
// 限时审批记忆
// ---------------------------------------------------------------------------

func TestApprovalMemoryLifecycle(t *testing.T) {
	m := newApprovalMemory()
	key := memoryKey("ssh_exec", "prod-1", "systemctl restart nginx")

	if m.hit(key) {
		t.Fatal("未记录前不应命中")
	}
	m.remember(key, time.Minute)
	if !m.hit(key) {
		t.Fatal("有效期内应命中")
	}
	// 目标或内容不同都不能命中
	if m.hit(memoryKey("ssh_exec", "prod-1", "systemctl stop nginx")) {
		t.Fatal("不同操作内容不应命中")
	}
	if m.hit(memoryKey("ssh_exec", "prod-2", "systemctl restart nginx")) {
		t.Fatal("不同目标不应命中")
	}

	m.clear()
	if m.hit(key) {
		t.Fatal("clear 后不应命中")
	}

	// 空键与非法 TTL 都是空操作
	m.remember("", time.Minute)
	m.remember(key, 0)
	if m.hit("") {
		t.Fatal("空键不应命中")
	}
	if m.hit(key) {
		t.Fatal("TTL<=0 不应写入记忆")
	}
}

func TestApprovalMemoryExpires(t *testing.T) {
	m := newApprovalMemory()
	key := memoryKey("db_exec", "mysql-1", "update t set a=1 where id=2")
	m.remember(key, 20*time.Millisecond)
	if !m.hit(key) {
		t.Fatal("刚写入应命中")
	}
	time.Sleep(40 * time.Millisecond)
	if m.hit(key) {
		t.Fatal("过期后不应命中")
	}
	if len(m.entries) != 0 {
		t.Fatalf("过期条目应在命中时清除，剩余 %d", len(m.entries))
	}
}

// 记忆键不能保留操作明文
func TestMemoryKeyHidesPreview(t *testing.T) {
	secret := "update users set password='p@ssw0rd' where id=1"
	key := memoryKey("db_exec", "mysql-1", secret)
	if strings.Contains(key, secret) || strings.Contains(key, "p@ssw0rd") {
		t.Fatalf("记忆键泄露了操作明文: %s", key)
	}
	if !strings.HasPrefix(key, "db_exec|mysql-1|") {
		t.Fatalf("记忆键格式不符: %s", key)
	}
}

// ---------------------------------------------------------------------------
// 工具目录与 annotations（客户端实际看到的内容）
// ---------------------------------------------------------------------------

func TestToolAnnotationsOverProtocol(t *testing.T) {
	s, _ := newGuardTestService(t)
	session := connectTestClient(t, s)

	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("列举工具失败: %v", err)
	}
	if len(res.Tools) != len(toolKinds) {
		t.Fatalf("工具数 %d 与注册表 %d 不一致", len(res.Tools), len(toolKinds))
	}
	for _, tool := range res.Tools {
		ann := tool.Annotations
		if ann == nil {
			t.Fatalf("%s 缺少 annotations", tool.Name)
		}
		if strings.TrimSpace(ann.Title) == "" {
			t.Fatalf("%s 缺少 title", tool.Name)
		}
		kind, ok := toolKinds[tool.Name]
		if !ok {
			t.Fatalf("%s 不在 toolKinds 注册表里", tool.Name)
		}
		wantReadOnly := kind == kindMeta || kind == kindReadonly
		if ann.ReadOnlyHint != wantReadOnly {
			t.Errorf("%s(%s) readOnlyHint = %v，期望 %v", tool.Name, kind, ann.ReadOnlyHint, wantReadOnly)
		}
		if ann.DestructiveHint == nil {
			t.Fatalf("%s 缺少 destructiveHint", tool.Name)
		}
		if *ann.DestructiveHint == wantReadOnly {
			t.Errorf("%s(%s) destructiveHint = %v，与只读性矛盾", tool.Name, kind, *ann.DestructiveHint)
		}
		if wantReadOnly && !ann.IdempotentHint {
			t.Errorf("%s(%s) 只读工具应标记幂等", tool.Name, kind)
		}
	}
}

func TestToolCatalogMatchesRegistry(t *testing.T) {
	s, _ := newGuardTestService(t)
	cat := s.ToolCatalog()
	if len(cat) != len(toolKinds) {
		t.Fatalf("目录 %d 条与注册表 %d 个不一致", len(cat), len(toolKinds))
	}
	rank := map[string]int{kindMeta: 0, kindReadonly: 1, kindMutating: 2}
	prev := -1
	seen := map[string]bool{}
	for _, e := range cat {
		if _, ok := toolKinds[e.Name]; !ok {
			t.Fatalf("目录里出现未注册工具: %s", e.Name)
		}
		if seen[e.Name] {
			t.Fatalf("目录重复条目: %s", e.Name)
		}
		seen[e.Name] = true
		if e.Title == "" || e.Description == "" || e.Kind == "" || e.Scope == "" {
			t.Fatalf("%s 目录字段不完整: %+v", e.Name, e)
		}
		if r := rank[e.Kind]; r < prev {
			t.Fatalf("目录未按 meta → readonly → mutating 排序：%s 排在 %s 之后", e.Kind, cat[0].Kind)
		} else {
			prev = r
		}
	}
}

// ---------------------------------------------------------------------------
// 审计实时流与统计
// ---------------------------------------------------------------------------

func TestAuditAppendEmitsAndAggregates(t *testing.T) {
	s, _ := newGuardTestService(t)

	got := make(chan AuditEntry, 4)
	s.audit.SetOnAppend(func(e AuditEntry) { got <- e })

	s.audit.Append(AuditEntry{Tool: "ssh_exec", Server: "prod-1", Decision: "auto", Ms: 120})
	s.audit.Append(AuditEntry{Tool: "db_exec", Server: "mysql-1", Decision: "denied", Reason: "denied_by_policy"})
	s.audit.Append(AuditEntry{Tool: "db_exec", Server: "mysql-1", Decision: "denied", Reason: "denied_by_policy"})
	s.audit.Append(AuditEntry{Tool: "sftp_write", Server: "prod-1", Decision: "approved", Ms: 80})

	// 回调在锁外执行，且带上了补全的 id/time
	for i := 0; i < 4; i++ {
		select {
		case e := <-got:
			if e.ID == "" || e.Time == "" {
				t.Fatalf("实时事件缺少 id/time: %+v", e)
			}
		case <-time.After(time.Second):
			t.Fatal("审计追加未推送实时事件")
		}
	}

	st := s.Stats(0)
	if st.Total != 4 {
		t.Fatalf("总调用 = %d，期望 4", st.Total)
	}
	if st.Auto != 1 || st.Approved != 1 || st.Denied != 2 {
		t.Fatalf("决策计数不符: %+v", st)
	}
	if st.AvgMs != 100 {
		t.Errorf("平均耗时 = %d，期望 100", st.AvgMs)
	}
	if len(st.ByTool) == 0 || st.ByTool[0].Key != "db_exec" || st.ByTool[0].Count != 2 {
		t.Errorf("高频工具统计不符: %+v", st.ByTool)
	}
	if len(st.TopReasons) != 1 || st.TopReasons[0].Key != "denied_by_policy" || st.TopReasons[0].Count != 2 {
		t.Errorf("拒绝原因统计不符: %+v", st.TopReasons)
	}
}

// ---------------------------------------------------------------------------
// 通知：节流与未读
// ---------------------------------------------------------------------------

func TestNotifyThrottleAndUnread(t *testing.T) {
	s, _ := newGuardTestService(t)

	s.notify(NotifyLevelWarn, NotifyKindBlocked, "危险操作已拦截", "why", "", time.Minute, "blocked:test")
	s.notify(NotifyLevelWarn, NotifyKindBlocked, "危险操作已拦截", "why", "", time.Minute, "blocked:test")

	items := s.notifications.List(10)
	if len(items) != 1 {
		t.Fatalf("同一节流键应只落一条通知，实际 %d", len(items))
	}
	if items[0].ID == "" || items[0].Time == "" {
		t.Fatalf("通知缺少 id/time: %+v", items[0])
	}
	if n := s.notifications.UnreadCount(); n != 1 {
		t.Fatalf("未读数 = %d，期望 1", n)
	}
	if err := s.notifications.MarkRead([]string{items[0].ID}); err != nil {
		t.Fatalf("标记已读失败: %v", err)
	}
	if n := s.notifications.UnreadCount(); n != 0 {
		t.Fatalf("标记已读后未读数 = %d，期望 0", n)
	}
	if err := s.notifications.Clear(); err != nil {
		t.Fatalf("清空失败: %v", err)
	}
	if items := s.notifications.List(10); len(items) != 0 {
		t.Fatalf("清空后仍有 %d 条", len(items))
	}
}
