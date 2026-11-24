package builtinai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// CallLocalTool 经内存传输调用本机 MCP Server（内置 AI 工具面）
func CallLocalTool(ctx context.Context, srv *mcpsdk.Server, clientName, name, argsJSON string) (string, error) {
	if srv == nil {
		return "", fmt.Errorf("MCP 服务未就绪")
	}
	args := ParseToolArgsJSON(argsJSON)
	if strings.TrimSpace(clientName) == "" {
		clientName = "t-nexus-builtin-ai"
	}
	serverT, clientT := mcpsdk.NewInMemoryTransports()
	go func() { _, _ = srv.Connect(ctx, serverT, nil) }()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: clientName, Version: "1"}, nil)
	session, err := client.Connect(ctx, clientT, nil)
	if err != nil {
		return "", fmt.Errorf("连接本机工具面失败: %w", err)
	}
	defer session.Close()
	res, err := session.CallTool(ctx, &mcpsdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	return FormatToolCallResult(res)
}

// ParseToolArgsJSON 解析工具参数；非法 JSON 视为空对象
func ParseToolArgsJSON(argsJSON string) any {
	if strings.TrimSpace(argsJSON) == "" {
		return map[string]any{}
	}
	var args any
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return map[string]any{}
	}
	return args
}

// FormatToolCallResult 优先拼 TextContent，否则整包 JSON；IsError 时返回 error
func FormatToolCallResult(res *mcpsdk.CallToolResult) (string, error) {
	if res == nil {
		return "", nil
	}
	raw, _ := json.Marshal(res)
	text := string(raw)
	if len(res.Content) > 0 {
		parts := make([]string, 0, len(res.Content))
		for _, c := range res.Content {
			if c == nil {
				continue
			}
			if t, ok := c.(*mcpsdk.TextContent); ok {
				parts = append(parts, t.Text)
			}
		}
		if len(parts) > 0 {
			text = strings.Join(parts, "\n")
		}
	}
	if res.IsError {
		return text, fmt.Errorf("%s", text)
	}
	return text, nil
}
