package mcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"TNexus/crypto"
)

// connectTestClient 用内存传输接一个真实 MCP 客户端，复现客户端侧看到的错误码
func connectTestClient(t *testing.T, s *Service) *mcpsdk.ClientSession {
	t.Helper()
	serverT, clientT := mcpsdk.NewInMemoryTransports()
	ctx := context.Background()
	go func() { _, _ = s.mcp.Connect(ctx, serverT, nil) }()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// 结构化 stages 提交必须能通过真实 MCP 协议；之前客户端只看到 -32603
func TestSavePipelineStructuredOverProtocol(t *testing.T) {
	s, session := newTestService(t)
	approvePending(t, s)

	args := map[string]any{
		"name":   "结构化流水线",
		"intent": "验证结构化提交",
		"stages": []any{
			map[string]any{
				"name": "构建",
				"tasks": []any{
					map[string]any{"name": "hello", "type": "shell", "script": "echo hi"},
				},
			},
		},
	}
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "save_pipeline", Arguments: args})
	if err != nil {
		t.Fatalf("协议层返回错误（客户端会看到 -32603 一类）: %v", err)
	}
	raw, _ := json.Marshal(res)
	if res.IsError {
		t.Fatalf("保存被拒: %s", string(raw))
	}
	t.Logf("结果: %s", string(raw))
}

// newTestService 起一个可解锁凭据库、带内存 MCP 客户端的测试服务
func newTestService(t *testing.T) (*Service, *mcpsdk.ClientSession) {
	t.Helper()
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	if err := crypto.InitVault(); err != nil {
		t.Fatalf("初始化凭据库失败: %v", err)
	}
	s := New()
	t.Cleanup(s.Stop)
	return s, connectTestClient(t, s)
}

// approvePending 后台模拟人放行审批，避免改动型工具调用一直等待
func approvePending(t *testing.T, s *Service) {
	t.Helper()
	go func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if list := s.approvals.List(); len(list) > 0 {
				_ = s.ResolveApproval(list[0].ID, true, "测试放行")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
}

// 旧客户端会带着已下线的 allowAIRun 等多余字段提交，不能被当成入参错误拒掉
func TestSavePipelineToleratesUnknownFields(t *testing.T) {
	s, session := newTestService(t)
	approvePending(t, s)
	args := map[string]any{
		"name":       "多余字段流水线",
		"intent":     "验证多余字段被忽略",
		"allowAIRun": true,
		"stages": []any{
			map[string]any{"name": "构建", "tasks": []any{
				map[string]any{"name": "hello", "type": "shell", "script": "echo hi"},
			}},
		},
	}
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "save_pipeline", Arguments: args})
	if err != nil {
		t.Fatalf("多余字段不应触发协议错误: %v", err)
	}
	if res.IsError {
		raw, _ := json.Marshal(res)
		t.Fatalf("多余字段不应被拒: %s", string(raw))
	}
	// AI 传的 allowAIRun 必须被忽略，仍然保持关闭
	var saved Pipeline
	for _, p := range s.ListPipelines() {
		if p.Name == "多余字段流水线" {
			saved = p
		}
	}
	if saved.ID == "" {
		t.Fatalf("流水线未保存")
	}
	if saved.AllowAIRun {
		t.Fatalf("AI 通过 MCP 不能开启 allowAIRun")
	}
}

// 入参类型写错时必须返回可读的工具错误，而不是协议层内部错误
func TestSavePipelineBadTypeReturnsToolError(t *testing.T) {
	s, session := newTestService(t)
	approvePending(t, s)
	args := map[string]any{
		"name":   "类型错误流水线",
		"intent": "验证错误可读",
		"stages": []any{
			map[string]any{"name": "构建", "tasks": []any{
				map[string]any{"name": "hello", "script": "echo hi", "timeoutSecs": "300"},
			}},
		},
	}
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "save_pipeline", Arguments: args})
	if err != nil {
		t.Fatalf("类型错误不应变成协议错误（客户端只看到 -32603）: %v", err)
	}
	if !res.IsError {
		raw, _ := json.Marshal(res)
		t.Fatalf("类型错误应返回工具错误: %s", string(raw))
	}
	raw, _ := json.Marshal(res)
	t.Logf("工具错误: %s", string(raw))
}
