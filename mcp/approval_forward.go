package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// 远程审批：stdio 侧车（Claude Code / Qoder / Codex）没有界面，
// 自身排队只会空转到超时，所以把审批转给已运行的桌面应用，
// 由桌面端弹审批框，用户在 UI 里点「允许 / 拒绝」。

const approvalPollInterval = 400 * time.Millisecond

// desktopHTTPBase 找桌面应用的本地 HTTP 端口：优先环境变量（接入时写入），
// 兜底读桌面应用写下的 runtime.json
func desktopHTTPBase() (string, bool) {
	if v := strings.TrimSpace(os.Getenv("TNEXUS_RPC_PORT")); v != "" {
		if port, err := strconv.Atoi(v); err == nil && port > 0 {
			return fmt.Sprintf("http://127.0.0.1:%d", port), true
		}
	}
	root, err := homeDir()
	if err != nil {
		return "", false
	}
	b, err := os.ReadFile(root + string(os.PathSeparator) + runtimeFile)
	if err != nil {
		return "", false
	}
	var info struct {
		Port int `json:"port"`
	}
	if json.Unmarshal(b, &info) != nil || info.Port <= 0 {
		return "", false
	}
	return fmt.Sprintf("http://127.0.0.1:%d", info.Port), true
}

// newDesktopApprovalForwarder 构造侧车用的审批转发器
func newDesktopApprovalForwarder() ApprovalForwarder {
	return func(ctx context.Context, req ApprovalRequest) (bool, string, error) {
		base, ok := desktopHTTPBase()
		if !ok {
			return false, "", wrapErr("[approval]", "无法确定 T-Nexus 桌面应用端口，请先在 T-Nexus 中开启 MCP 服务")
		}
		token := strings.TrimSpace(os.Getenv("TNEXUS_TOKEN"))
		if token == "" {
			return false, "", wrapErr("[approval]", "缺少接入 Token，请重新在 T-Nexus 中接入本客户端")
		}
		id, err := postRemoteApproval(ctx, base, token, req)
		if err != nil {
			return false, "", err
		}
		return waitRemoteApproval(ctx, base, token, id)
	}
}

func postRemoteApproval(ctx context.Context, base, token string, req ApprovalRequest) (string, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return "", wrapErr("[approval]", "审批请求序列化失败")
	}
	postCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(postCtx, http.MethodPost, base+"/approvals", bytes.NewReader(body))
	if err != nil {
		return "", wrapErr("[approval]", "构造审批请求失败")
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return "", wrapErr("[approval]", "无法连接 T-Nexus 桌面应用，请先启动应用以完成人工审批")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return "", wrapErr("[approval]", fmt.Sprintf("T-Nexus 桌面应用拒绝了审批请求（HTTP %d）", resp.StatusCode))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || strings.TrimSpace(out.ID) == "" {
		return "", wrapErr("[approval]", "T-Nexus 桌面应用返回的审批 id 无效")
	}
	return out.ID, nil
}

// waitRemoteApproval 轮询桌面端的审批结果，直到有结论、取消或超时
func waitRemoteApproval(ctx context.Context, base, token, id string) (bool, string, error) {
	deadline := time.Now().Add(10 * time.Minute)
	for {
		if time.Now().After(deadline) {
			return false, "", wrapErr("[denied]", "审批超时，已自动拒绝")
		}
		select {
		case <-ctx.Done():
			return false, "", wrapErr("[cancelled]", "审批已取消")
		case <-time.After(approvalPollInterval):
		}
		status, reason, err := getRemoteApproval(ctx, base, token, id)
		if err != nil {
			return false, "", err
		}
		switch status {
		case "pending":
			continue
		case "allow":
			return true, "", nil
		case "deny":
			return false, reason, nil
		case "expired":
			return false, "", wrapErr("[denied]", "审批超时，已自动拒绝")
		default:
			return false, "", wrapErr("[approval]", "T-Nexus 桌面应用返回了未知的审批状态: "+status)
		}
	}
}

func getRemoteApproval(ctx context.Context, base, token, id string) (status string, reason string, err error) {
	getCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(getCtx, http.MethodGet, base+"/approvals/"+id, nil)
	if err != nil {
		return "", "", wrapErr("[approval]", "构造审批查询失败")
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return "", "", wrapErr("[approval]", "无法连接 T-Nexus 桌面应用，请保持应用运行")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNotFound {
		return "expired", "", nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", wrapErr("[approval]", fmt.Sprintf("T-Nexus 桌面应用审批查询失败（HTTP %d）", resp.StatusCode))
	}
	var out struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", "", wrapErr("[approval]", "T-Nexus 桌面应用返回的审批结果无效")
	}
	return strings.TrimSpace(out.Status), out.Reason, nil
}
