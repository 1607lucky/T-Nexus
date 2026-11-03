package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 阶段内任务默认并行；声明 mode: serial 后必须严格按定义顺序执行
func TestStageSerialKeepsTaskOrder(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	logPath := filepath.Join(t.TempDir(), "order.log")
	task := func(name string) PipelineTask {
		return PipelineTask{Name: name, Type: PipelineTaskShell, Script: "echo " + name + " >> '" + logPath + "'"}
	}
	p, err := s.SavePipeline(Pipeline{
		Name:    "顺序阶段",
		Enabled: true,
		Stages: []PipelineStage{{
			Name:  "依次执行",
			Mode:  " SERIAL ",
			Tasks: []PipelineTask{task("first"), task("second"), task("third")},
		}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if p.Stages[0].Mode != StageModeSerial {
		t.Fatalf("mode 应归一化为 serial，实际 %q", p.Stages[0].Mode)
	}
	run, err := s.StartPipelineRun(context.Background(), p, "tester", "ui")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	done := waitRun(t, s, run.ID)
	if done.Status != RunStatusSuccess {
		t.Fatalf("status=%s err=%s", done.Status, done.Error)
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读取顺序日志失败: %v", err)
	}
	got := strings.Fields(string(b))
	want := []string{"first", "second", "third"}
	if len(got) != len(want) {
		t.Fatalf("日志行数=%d，实际内容 %q", len(got), string(b))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("执行顺序错误，期望 %v，实际 %v", want, got)
		}
	}
}

// serial 阶段中途失败且未声明 continueOnFail：剩余任务标 skipped，不再启动
func TestStageSerialSkipsRemainingAfterFailure(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	marker := filepath.Join(t.TempDir(), "ran.log")
	p, err := s.SavePipeline(Pipeline{
		Name:    "顺序失败",
		Enabled: true,
		Stages: []PipelineStage{{
			Name: "依次执行",
			Mode: StageModeSerial,
			Tasks: []PipelineTask{
				{Name: "ok", Type: PipelineTaskShell, Script: "echo ok >> '" + marker + "'"},
				{Name: "boom", Type: PipelineTaskShell, Script: "exit 3"},
				{Name: "never", Type: PipelineTaskShell, Script: "echo never >> '" + marker + "'"},
			},
		}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	run, err := s.StartPipelineRun(context.Background(), p, "tester", "ui")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	done := waitRun(t, s, run.ID)
	if done.Status != RunStatusFailed {
		t.Fatalf("阶段失败应让运行失败，实际 %s", done.Status)
	}
	tasks := done.Stages[0].Tasks
	if tasks[1].Status != RunStatusFailed {
		t.Fatalf("第 2 个任务应失败，实际 %s", tasks[1].Status)
	}
	if tasks[2].Status != RunStatusSkipped {
		t.Fatalf("失败后的任务应 skipped，实际 %s", tasks[2].Status)
	}
	if !strings.Contains(tasks[2].Error, "剩余任务未执行") {
		t.Fatalf("skipped 原因不明确: %q", tasks[2].Error)
	}
	b, _ := os.ReadFile(marker)
	if strings.Contains(string(b), "never") {
		t.Fatalf("失败后的任务不应被执行: %q", string(b))
	}
}

// 阶段声明 ignoreFailure：失败只记账，后续阶段照常执行，但整次运行仍标为失败
func TestStageIgnoreFailureContinuesNextStage(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	p, err := s.SavePipeline(Pipeline{
		Name:    "忽略失败",
		Enabled: true,
		Stages: []PipelineStage{
			{
				Name:          "可选检查",
				IgnoreFailure: true,
				Tasks:         []PipelineTask{{Name: "boom", Type: PipelineTaskShell, Script: "exit 4"}},
			},
			{
				Name:  "主流程",
				Tasks: []PipelineTask{{Name: "echo", Type: PipelineTaskShell, Script: "echo still-running"}},
			},
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	run, err := s.StartPipelineRun(context.Background(), p, "tester", "ui")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	done := waitRun(t, s, run.ID)
	if done.Status != RunStatusFailed {
		t.Fatalf("有阶段失败时运行最终应为 failed，实际 %s", done.Status)
	}
	if !strings.Contains(done.Error, "可选检查") {
		t.Fatalf("失败原因应指明阶段: %q", done.Error)
	}
	if done.Stages[0].Status != RunStatusFailed {
		t.Fatalf("阶段 1 应标记失败，实际 %s", done.Stages[0].Status)
	}
	if done.Stages[1].Status != RunStatusSuccess {
		t.Fatalf("阶段 2 应继续执行成功，实际 %s", done.Stages[1].Status)
	}
	if !strings.Contains(done.Stages[1].Tasks[0].Output, "still-running") {
		t.Fatalf("后续阶段输出异常: %q", done.Stages[1].Tasks[0].Output)
	}
}

// maxParallel 只限制同时在跑的任务数，不能漏跑或死锁
func TestStageMaxParallelRunsAllTasks(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	tasks := make([]PipelineTask, 0, 4)
	for _, name := range []string{"t1", "t2", "t3", "t4"} {
		tasks = append(tasks, PipelineTask{Name: name, Type: PipelineTaskShell, Script: "echo " + name})
	}
	p, err := s.SavePipeline(Pipeline{
		Name:    "限并发",
		Enabled: true,
		Stages: []PipelineStage{
			{Name: "并发执行", MaxParallel: 2, Tasks: tasks},
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if p.Stages[0].MaxParallel != 2 {
		t.Fatalf("maxParallel 应保留为 2，实际 %d", p.Stages[0].MaxParallel)
	}
	run, err := s.StartPipelineRun(context.Background(), p, "tester", "ui")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	done := waitRun(t, s, run.ID)
	if done.Status != RunStatusSuccess {
		t.Fatalf("status=%s err=%s", done.Status, done.Error)
	}
	for i, tr := range done.Stages[0].Tasks {
		if tr.Status != RunStatusSuccess {
			t.Fatalf("第 %d 个任务未成功: %s %s", i+1, tr.Status, tr.Error)
		}
	}
}

// 保存时归一化：未知模式回落并行（不落盘）、并发夹取上限、单任务阶段清掉并发限制
func TestNormalizeStageModeAndParallel(t *testing.T) {
	if got := normalizeStageMode(""); got != StageModeParallel {
		t.Fatalf("空模式应回落并行，实际 %q", got)
	}
	if got := normalizeStageMode("weird"); got != StageModeParallel {
		t.Fatalf("未知模式应回落并行，实际 %q", got)
	}
	if got := normalizeStageMode(" Serial "); got != StageModeSerial {
		t.Fatalf("serial 大小写/空白应归一化，实际 %q", got)
	}
	if got := clampStageParallel(0); got != 0 {
		t.Fatalf("0 表示不限，实际 %d", got)
	}
	if got := clampStageParallel(999); got != maxStageParallel {
		t.Fatalf("应夹取到 %d，实际 %d", maxStageParallel, got)
	}

	p := Pipeline{Name: "归一化", Enabled: true, Stages: []PipelineStage{
		{Name: "并行默认", Mode: "weird", MaxParallel: 99, Tasks: []PipelineTask{
			{Type: PipelineTaskShell, Script: "echo a"},
			{Type: PipelineTaskShell, Script: "echo b"},
		}},
		{Name: "单任务", Mode: StageModeSerial, MaxParallel: 4, Tasks: []PipelineTask{
			{Type: PipelineTaskShell, Script: "echo c"},
		}},
	}}
	got, err := normalizePipeline(&p)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if got.Stages[0].Mode != "" {
		t.Fatalf("并行默认值不应落盘，实际 %q", got.Stages[0].Mode)
	}
	if got.Stages[0].MaxParallel != maxStageParallel {
		t.Fatalf("并发上限应夹取到 %d，实际 %d", maxStageParallel, got.Stages[0].MaxParallel)
	}
	if got.Stages[1].MaxParallel != 0 {
		t.Fatalf("单任务阶段应清掉并发限制，实际 %d", got.Stages[1].MaxParallel)
	}
	if got.Stages[1].Mode != StageModeSerial {
		t.Fatalf("serial 应保留，实际 %q", got.Stages[1].Mode)
	}
}
