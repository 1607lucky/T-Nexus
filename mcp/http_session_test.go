package mcp

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// mcpTestPost 向 /mcp 发一条 JSON-RPC 请求，可带旧会话头
func mcpTestPost(t *testing.T, url, token, sessionID, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	if sessionID != "" {
		req.Header.Set(mcpSessionHeader, sessionID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return resp
}

const initializeBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"qoder","version":"1.0"}}}`

const listServersBody = `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_servers","arguments":{}}}`

// mcpTestPostBody 发 JSON-RPC 请求并返回响应体（用于断言是否被初始化状态拒绝）
func mcpTestPostBody(t *testing.T, url, token, sessionID, body string) (int, string, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	if sessionID != "" {
		req.Header.Set(mcpSessionHeader, sessionID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get(mcpSessionHeader), string(out)
}

// 客户端没走 initialize 就直接调工具时，不能落进「未初始化会话」
// 否则会得到 method "tools/call" is invalid during session initialization（code 51500）
func TestCallWithoutInitializeIsNotRejected(t *testing.T) {
	setupSharedHome(t)
	svc := New()
	defer svc.Stop()
	srv := httptest.NewServer(svc.httpMux())
	defer srv.Close()
	tok, err := svc.IssueToken(IssueOpts{Name: "qoder", Client: "qoder"})
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	status, _, body := mcpTestPostBody(t, srv.URL+"/mcp", tok.Plaintext, "", listServersBody)
	if status != http.StatusOK {
		t.Fatalf("期望 200，实际 %d: %s", status, body)
	}
	if strings.Contains(body, "invalid during session initialization") || strings.Contains(body, `"error"`) {
		t.Fatalf("工具调用被初始化校验拒绝: %s", body)
	}
	if !strings.Contains(body, "result") {
		t.Fatalf("未返回工具结果: %s", body)
	}
}

// 没带会话头但做了 initialize：应签发新会话，之后用该会话调工具正常
func TestInitializeWithoutSessionHeaderIssuesSession(t *testing.T) {
	setupSharedHome(t)
	svc := New()
	defer svc.Stop()
	srv := httptest.NewServer(svc.httpMux())
	defer srv.Close()
	tok, err := svc.IssueToken(IssueOpts{Name: "qoder", Client: "qoder"})
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	status, sid, body := mcpTestPostBody(t, srv.URL+"/mcp", tok.Plaintext, "", initializeBody)
	if status != http.StatusOK || sid == "" {
		t.Fatalf("initialize 未签发会话: status=%d sid=%q body=%s", status, sid, body)
	}
	if !svc.sessions.known(sid) {
		t.Fatal("新会话未登记")
	}
	status, _, callBody := mcpTestPostBody(t, srv.URL+"/mcp", tok.Plaintext, sid, listServersBody)
	if status != http.StatusOK || strings.Contains(callBody, `"error"`) {
		t.Fatalf("有状态会话调用工具失败: status=%d body=%s", status, callBody)
	}
}

// 窥探 initialize 时不能截断大请求体（脚本/文件内容动辄上百 KB）
func TestRequestHasInitializeKeepsLargeBody(t *testing.T) {
	big := strings.Repeat("x", 2<<20)
	payload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"sftp_write","arguments":{"content":"` + big + `"}}}`
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(payload))
	if requestHasInitialize(req) {
		t.Fatal("普通工具调用被误判成 initialize")
	}
	got, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("读取请求体失败: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("请求体被截断: 期望 %d，实际 %d", len(payload), len(got))
	}
	if string(got) != payload {
		t.Fatal("请求体内容被改变")
	}
}

// 旧会话（应用/客户端重启后残留）不应再报 404，工具调用要能继续
func TestStaleSessionFallsBackToStateless(t *testing.T) {
	setupSharedHome(t)
	svc := New()
	defer svc.Stop()
	var mu sync.Mutex
	var events []string
	svc.SetEmitter(func(event string, _ any) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, event)
	})
	srv := httptest.NewServer(svc.httpMux())
	defer srv.Close()
	tok, err := svc.IssueToken(IssueOpts{Name: "qoder", Client: "qoder"})
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	// 首次握手：拿到有状态会话 ID
	resp := mcpTestPost(t, srv.URL+"/mcp", tok.Plaintext, "", initializeBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("initialize 期望 200，实际 %d", resp.StatusCode)
	}
	sid := resp.Header.Get(mcpSessionHeader)
	if sid == "" {
		t.Fatal("initialize 未返回 Mcp-Session-Id")
	}
	if !svc.sessions.known(sid) {
		t.Fatal("会话 ID 未登记")
	}
	// 模拟 T-Nexus 重启：进程内会话登记清空
	svc.sessions.reset()
	resp = mcpTestPost(t, srv.URL+"/mcp", tok.Plaintext, sid, listServersBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("旧会话调用工具期望 200，实际 %d", resp.StatusCode)
	}
	mu.Lock()
	hinted := strings.Join(events, ",")
	mu.Unlock()
	if !strings.Contains(hinted, "mcp:session-stale") {
		t.Fatalf("未提示旧会话，收到事件: %s", hinted)
	}
	// 旧会话 DELETE：当作已关闭，避免客户端卡在错误里
	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+tok.Plaintext)
	req.Header.Set(mcpSessionHeader, sid)
	dresp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("DELETE 失败: %v", err)
	}
	_ = dresp.Body.Close()
	if dresp.StatusCode != http.StatusNoContent {
		t.Fatalf("旧会话 DELETE 期望 204，实际 %d", dresp.StatusCode)
	}
}

// 客户端愿意重新 initialize 时，应换到一个新的有状态会话
func TestStaleSessionReinitializeIssuesNewSession(t *testing.T) {
	setupSharedHome(t)
	svc := New()
	defer svc.Stop()
	srv := httptest.NewServer(svc.httpMux())
	defer srv.Close()
	tok, err := svc.IssueToken(IssueOpts{Name: "qoder", Client: "qoder"})
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	old := "stale-session-from-last-process"
	resp := mcpTestPost(t, srv.URL+"/mcp", tok.Plaintext, old, initializeBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("带旧会话 initialize 期望 200，实际 %d", resp.StatusCode)
	}
	fresh := resp.Header.Get(mcpSessionHeader)
	if fresh == "" || fresh == old {
		t.Fatalf("未签发新会话，实际 %q", fresh)
	}
	if !svc.sessions.known(fresh) {
		t.Fatal("新会话未登记")
	}
	resp = mcpTestPost(t, srv.URL+"/mcp", tok.Plaintext, fresh, listServersBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("新会话调用工具期望 200，实际 %d", resp.StatusCode)
	}
}

// 非 initialize 的旧会话请求也要能在 5 秒内返回，而不是超时/挂住
func TestStaleSessionCallRespondsQuickly(t *testing.T) {
	setupSharedHome(t)
	svc := New()
	defer svc.Stop()
	srv := httptest.NewServer(svc.httpMux())
	defer srv.Close()
	tok, err := svc.IssueToken(IssueOpts{Name: "qoder", Client: "qoder"})
	if err != nil {
		t.Fatalf("签发 token 失败: %v", err)
	}
	start := time.Now()
	resp := mcpTestPost(t, srv.URL+"/mcp", tok.Plaintext, "another-old-session", listServersBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", resp.StatusCode)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("旧会话兜底过慢: %s", elapsed)
	}
}
