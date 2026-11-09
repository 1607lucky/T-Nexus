package mcp

import (
	"context"
	"strings"
	"testing"
	"time"
)

func waitRunSettled(t *testing.T, s *Service, runID string) PipelineRun {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		run, err := s.GetPipelineRun(runID)
		if err != nil {
			t.Fatalf("GetPipelineRun: %v", err)
		}
		switch run.Status {
		case RunStatusSuccess, RunStatusFailed, RunStatusCancelled:
			return run
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("run 未在 15s 内结束")
	return PipelineRun{}
}

func waitRunWaiting(t *testing.T, s *Service, runID string) PipelineRun {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		run, err := s.GetPipelineRun(runID)
		if err != nil {
			t.Fatalf("GetPipelineRun: %v", err)
		}
		if run.Status == RunStatusWaiting {
			return run
		}
		if run.Status == RunStatusFailed || run.Status == RunStatusSuccess || run.Status == RunStatusCancelled {
			t.Fatalf("unexpected early status=%s err=%s", run.Status, run.Error)
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("run 未进入 waiting")
	return PipelineRun{}
}

func TestNormalizePromptVarsAndLastLine(t *testing.T) {
	got := normalizePromptVars([]string{" APP_VERSION ", "bad-key", "APP_VERSION", "BUILD_1", ""})
	if len(got) != 2 || got[0] != "APP_VERSION" || got[1] != "BUILD_1" {
		t.Fatalf("normalizePromptVars=%v", got)
	}
	if lastNonEmptyOutputLine("a\n\n  1.2.3  \n\n") != "1.2.3" {
		t.Fatalf("last line mismatch")
	}
	if lastNonEmptyOutputLine("") != "" {
		t.Fatal("empty should stay empty")
	}
}

func TestOutputVarAndGatePromptVars(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	p, err := s.SavePipeline(Pipeline{
		Name:      "版本卡点",
		Enabled:   true,
		Variables: map[string]string{"APP_VERSION": ""},
		VariableNotes: map[string]string{
			"APP_VERSION": "发布版本号",
		},
		Stages: []PipelineStage{
			{Name: "取版本", Mode: StageModeSerial, Tasks: []PipelineTask{
				{Name: "read-version", Type: PipelineTaskShell, Script: "printf '0.9.9\\n'", OutputVar: "APP_VERSION"},
			}},
			{Name: "确认版本", Mode: StageModeSerial, Tasks: []PipelineTask{
				{
					Name:        "set-version",
					Type:        PipelineTaskApprove,
					Message:     "当前版本 ${APP_VERSION}，请确认或改成要发布的版本",
					PromptVars:  []string{"APP_VERSION"},
					TimeoutSecs: 60,
				},
			}},
			{Name: "使用版本", Mode: StageModeSerial, Tasks: []PipelineTask{
				{Name: "echo-version", Type: PipelineTaskShell, Script: "echo use-${APP_VERSION}"},
			}},
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	run, err := s.StartPipelineRun(context.Background(), p, "tester", "ui")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	_ = waitRunWaiting(t, s, run.ID)
	gates := s.ListPipelineGates()
	if len(gates) != 1 || gates[0].RunID != run.ID {
		t.Fatalf("gates=%+v", gates)
	}
	if len(gates[0].PromptVars) != 1 || gates[0].PromptVars[0].Key != "APP_VERSION" {
		t.Fatalf("promptVars=%+v", gates[0].PromptVars)
	}
	if gates[0].PromptVars[0].Value != "0.9.9" {
		t.Fatalf("gate value=%q want 0.9.9 (from outputVar)", gates[0].PromptVars[0].Value)
	}
	if !strings.Contains(gates[0].Message, "0.9.9") {
		t.Fatalf("gate message should expand version: %q", gates[0].Message)
	}
	if err := s.ResolvePipelineGate(run.ID, true, "", map[string]string{"APP_VERSION": "1.0.0"}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	done := waitRunSettled(t, s, run.ID)
	if done.Status != RunStatusSuccess {
		t.Fatalf("status=%s err=%s", done.Status, done.Error)
	}
	out := done.Stages[2].Tasks[0].Output
	if !strings.Contains(out, "use-1.0.0") {
		t.Fatalf("expected gate-updated version in later task, out=%q", out)
	}
	if !strings.Contains(done.Stages[0].Tasks[0].Output, "APP_VERSION=0.9.9") {
		t.Fatalf("first task should record outputVar capture, out=%q", done.Stages[0].Tasks[0].Output)
	}
}

func TestResolvePipelineGateRequiresVersion(t *testing.T) {
	isolatedConfigHome(t)
	s := newService()
	p, err := s.SavePipeline(Pipeline{
		Name:    "必填版本",
		Enabled: true,
		Stages: []PipelineStage{
			{Name: "卡点", Mode: StageModeSerial, Tasks: []PipelineTask{
				{Name: "g", Type: PipelineTaskApprove, Message: "填版本", PromptVars: []string{"APP_VERSION"}, TimeoutSecs: 60},
			}},
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	run, err := s.StartPipelineRun(context.Background(), p, "tester", "ui")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	_ = waitRunWaiting(t, s, run.ID)
	err = s.ResolvePipelineGate(run.ID, true, "", map[string]string{"APP_VERSION": ""})
	if err == nil || !strings.Contains(err.Error(), "请填写") {
		t.Fatalf("want required denial, got %v", err)
	}
	if err := s.ResolvePipelineGate(run.ID, false, "不发了", nil); err != nil {
		t.Fatalf("reject: %v", err)
	}
	done := waitRunSettled(t, s, run.ID)
	if done.Status != RunStatusFailed {
		t.Fatalf("status=%s", done.Status)
	}
}
