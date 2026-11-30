package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"TNexus/crypto"
)

// RunStdio 以 stdio 运行 MCP（Claude Code / Codex / OpenCode；Cursor 走 HTTP）
func RunStdio() error {
	if warnDesktopHTTP() {
		_, _ = fmt.Fprintln(os.Stderr, "检测到桌面 T-Nexus MCP HTTP 已在运行。stdio 是独立进程，审批弹窗在桌面应用里；Cursor 请走 HTTP 接入。其它客户端若需审批 UI，请保持桌面应用开启。")
	}
	s := newService()
	// 侧车没有界面：审批转交桌面应用，由人在 UI 里决定
	s.approvals.SetForwarder(newDesktopApprovalForwarder())
	// 侧车拿不到 DEK：加解密转交桌面，解锁状态也以桌面为准
	crypto.SetRemoteCipher(&desktopCipher{})
	return s.mcp.Run(context.Background(), &mcpsdk.StdioTransport{})
}

func warnDesktopHTTP() bool {
	root, err := homeDir()
	if err != nil {
		return false
	}
	b, err := os.ReadFile(filepath.Join(root, runtimeFile))
	if err != nil {
		return false
	}
	var info struct {
		PID  int `json:"pid"`
		Port int `json:"port"`
	}
	if json.Unmarshal(b, &info) != nil || info.Port <= 0 {
		return false
	}
	if info.PID > 0 && info.PID == os.Getpid() {
		return false
	}
	c := http.Client{Timeout: 400 * time.Millisecond}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/health", info.Port))
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == 200 || resp.StatusCode == 401
}

// HasStdioFlag 是否以 MCP stdio 模式启动
func HasStdioFlag(args []string) bool {
	for _, a := range args {
		if a == "--mcp-stdio" || a == "-mcp-stdio" {
			return true
		}
	}
	return false
}
