package mcp

import (
	"encoding/json"
	"fmt"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func textOK(s string) (*mcpsdk.CallToolResult, any, error) {
	return &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: s}},
	}, nil, nil
}

func jsonOK(v any) (*mcpsdk.CallToolResult, any, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: string(b)}},
	}, nil, nil
}

func toolErr(err error) (*mcpsdk.CallToolResult, any, error) {
	if err == nil {
		return textOK("ok")
	}
	return &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: err.Error()}},
		IsError: true,
	}, nil, nil
}

func wrapErr(prefix, msg string) error {
	if prefix == "" {
		return fmt.Errorf("%s", msg)
	}
	return fmt.Errorf("%s %s", prefix, msg)
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

func clip(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// toolErrRes 供底层 ToolHandler 使用：把错误包成可读的工具错误结果，而不是协议级错误。
func toolErrRes(err error) (*mcpsdk.CallToolResult, error) {
	res, _, _ := toolErr(err)
	return res, nil
}

// textOKRes 供底层 ToolHandler 使用：纯文本结果。
func textOKRes(s string) (*mcpsdk.CallToolResult, error) {
	res, _, _ := textOK(s)
	return res, nil
}

// jsonOKRes 供底层 ToolHandler 使用：JSON 结果。
func jsonOKRes(v any) (*mcpsdk.CallToolResult, error) {
	res, _, err := jsonOK(v)
	return res, err
}
