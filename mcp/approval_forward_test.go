package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"TNexus/crypto"
)

// waitApprovalItem 等审批队列出现第一条
func waitApprovalItem(t *testing.T, s *Service) ApprovalItem {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if list := s.approvals.List(); len(list) > 0 {
			return list[0]
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("未进入审批队列")
	return ApprovalItem{}
}

// setupSharedHome 让「桌面端」和「侧车」共用同一份配置目录（真实部署也是同一份）
func setupSharedHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	crypto.SetConfigHomeFunc(func() string { return dir })
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("初始化凭据库失败: %v", err)
	}
	return dir
}

// 侧车把审批转交桌面：桌面端批准后，侧车的 gate 应放行
func TestSidecarApprovalForwardedToDesktop(t *testing.T) {
	setupSharedHome(t)
	desktop := New()
	defer desktop.Stop()
	srv := httptest.NewServer(desktop.httpMux())
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("解析测试地址失败: %v", err)
	}
	issued, err := desktop.IssueToken(IssueOpts{Name: "qoder-sidecar", Client: "qoder"})
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	t.Setenv("TNEXUS_RPC_PORT", u.Port())
	t.Setenv("TNEXUS_TOKEN", issued.Plaintext)

	sidecar := New()
	defer sidecar.Stop()
	sidecar.approvals.SetForwarder(newDesktopApprovalForwarder())

	intent := "新建一条测试流水线"
	done := make(chan error, 1)
	go func() {
		args := SavePipelineArgs{
			Name:   "侧车审批流水线",
			Intent: &intent,
			Stages: []PipelineStageInput{
				{Name: "测试", Tasks: []PipelineTaskInput{{Name: "echo", Script: "echo ok"}}},
			},
		}
		_, _, err := sidecar.gate(context.Background(), "save_pipeline", "", "新建流水线「侧车审批流水线」", args)
		done <- err
	}()

	// 审批项必须出现在桌面端的队列里（人才能看到）
	item := waitApprovalItem(t, desktop)
	if item.Tool != "save_pipeline" {
		t.Fatalf("桌面端收到的工具不对: %s", item.Tool)
	}
	if item.Pipeline == nil {
		t.Fatal("转交的审批缺少流水线预览")
	}
	if err := desktop.ResolveApproval(item.ID, true, "测试放行"); err != nil {
		t.Fatalf("桌面端审批失败: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("桌面批准后侧车应放行: %v", err)
	}
}

// 桌面端拒绝时，侧车应收到拒绝并带原因
func TestSidecarApprovalRejectedByDesktop(t *testing.T) {
	setupSharedHome(t)
	desktop := New()
	defer desktop.Stop()
	srv := httptest.NewServer(desktop.httpMux())
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	issued, err := desktop.IssueToken(IssueOpts{Name: "qoder-sidecar", Client: "qoder"})
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	t.Setenv("TNEXUS_RPC_PORT", u.Port())
	t.Setenv("TNEXUS_TOKEN", issued.Plaintext)

	sidecar := New()
	defer sidecar.Stop()
	sidecar.approvals.SetForwarder(newDesktopApprovalForwarder())

	intent := "删除测试流水线"
	done := make(chan error, 1)
	go func() {
		args := SavePipelineArgs{
			Name:   "被拒流水线",
			Intent: &intent,
			Stages: []PipelineStageInput{
				{Name: "测试", Tasks: []PipelineTaskInput{{Name: "echo", Script: "echo ok"}}},
			},
		}
		_, _, err := sidecar.gate(context.Background(), "save_pipeline", "", "新建流水线「被拒流水线」", args)
		done <- err
	}()
	item := waitApprovalItem(t, desktop)
	if err := desktop.ResolveApproval(item.ID, false, "不允许"); err != nil {
		t.Fatalf("桌面端拒绝失败: %v", err)
	}
	err = <-done
	if err == nil || !strings.Contains(err.Error(), "[denied]") {
		t.Fatalf("桌面拒绝后侧车应返回 [denied]: %v", err)
	}
}

// 桌面端不可达时必须快速失败并给出可操作提示，不能空转到超时
func TestSidecarApprovalFailsFastWithoutDesktop(t *testing.T) {
	setupSharedHome(t)
	t.Setenv("TNEXUS_RPC_PORT", "")
	t.Setenv("TNEXUS_TOKEN", "dummy")
	// 指向一个必然没人监听的端口
	t.Setenv("TNEXUS_RPC_PORT", "1")

	sidecar := New()
	defer sidecar.Stop()
	sidecar.approvals.SetForwarder(newDesktopApprovalForwarder())

	intent := "测试"
	start := time.Now()
	_, _, err := sidecar.gate(context.Background(), "save_pipeline", "", "新建流水线「无桌面」", SavePipelineArgs{
		Name:   "无桌面",
		Intent: &intent,
		Stages: []PipelineStageInput{
			{Name: "测试", Tasks: []PipelineTaskInput{{Name: "echo", Script: "echo ok"}}},
		},
	})
	if err == nil {
		t.Fatal("桌面不可达时应报错")
	}
	if !strings.Contains(err.Error(), "[approval]") {
		t.Fatalf("应提示审批不可用: %v", err)
	}
	if time.Since(start) > 20*time.Second {
		t.Fatalf("失败应快速返回，实际耗时 %s", time.Since(start))
	}
}

// 远程审批端点必须鉴权，防止本机其它程序伪造审批
func TestApprovalEndpointRequiresToken(t *testing.T) {
	setupSharedHome(t)
	desktop := New()
	defer desktop.Stop()
	srv := httptest.NewServer(desktop.httpMux())
	defer srv.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/approvals", strings.NewReader(`{"tool":"save_pipeline"}`))
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("未带 Token 应返回 401，实际 %d", resp.StatusCode)
	}
}
