package mcp

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Stop 必须真正收掉调度器与维护循环，而不是只关 HTTP
func TestStopClosesLifecycleAndScheduler(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	s.schedMu.Lock()
	started := s.scheduler != nil
	s.schedMu.Unlock()
	if !started {
		t.Fatal("调度器未随服务启动")
	}
	s.startAuditJanitor()

	s.Stop()

	s.schedMu.Lock()
	left := s.scheduler
	s.schedMu.Unlock()
	if left != nil {
		t.Fatal("Stop 之后调度器仍在")
	}
	s.lifeMu.Lock()
	on, janitorOn := s.lifeOn, s.auditJanitorOn
	s.lifeMu.Unlock()
	if on || janitorOn {
		t.Fatalf("生命周期未关闭: lifeOn=%v janitorOn=%v", on, janitorOn)
	}
	if !s.waitBackground(2 * time.Second) {
		t.Fatal("Stop 之后仍有后台 goroutine 未退出")
	}
}

// 设置变更会先 Stop 再 StartHTTP：后台循环必须能被重新拉起
func TestStartHTTPRestartsBackgroundAfterStop(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	s.startAuditJanitor()
	s.Stop()

	// 关闭 HTTP 监听，只验证后台循环恢复（避免测试抢占真实端口）
	s.mu.Lock()
	s.settings.Enabled = false
	s.mu.Unlock()
	if err := s.StartHTTP(); err != nil {
		t.Fatalf("StartHTTP: %v", err)
	}
	defer s.Stop()

	s.schedMu.Lock()
	restarted := s.scheduler != nil
	s.schedMu.Unlock()
	if !restarted {
		t.Fatal("Stop 之后 StartHTTP 未恢复调度器")
	}
	s.lifeMu.Lock()
	on, janitorOn := s.lifeOn, s.auditJanitorOn
	s.lifeMu.Unlock()
	if !on || !janitorOn {
		t.Fatalf("后台循环未恢复: lifeOn=%v janitorOn=%v", on, janitorOn)
	}
}

// 服务停止过程中不再接受新的流水线运行，避免留下永远 pending 的记录
func TestPipelineRunRejectedAfterStop(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := newService()
	p, err := s.SavePipeline(Pipeline{
		Name:    "停止后拒绝",
		Enabled: true,
		Stages: []PipelineStage{{
			Name:  "单阶段",
			Tasks: []PipelineTask{{Name: "echo", Type: PipelineTaskShell, Script: "echo hi"}},
		}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	s.Stop()
	defer s.Stop()

	if _, err := s.StartPipelineRun(context.Background(), p, "tester", "ui"); err == nil || !strings.Contains(err.Error(), "服务正在停止") {
		t.Fatalf("期望被拒绝，实际 %v", err)
	}
	s.pipelineRunMu.Lock()
	left := len(s.pipelineRuns)
	s.pipelineRunMu.Unlock()
	if left != 0 {
		t.Fatalf("拒绝的运行不应留在记录里，实际 %d 条", left)
	}
}
