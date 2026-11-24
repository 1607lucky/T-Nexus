package approve

import (
	"context"
	"encoding/json"
	"strings"
)

// Item 待审批操作
type Item struct {
	ID            string `json:"id"`
	Tool          string `json:"tool"`
	ToolDesc      string `json:"toolDesc,omitempty"`
	Server        string `json:"server"`
	Preview       string `json:"preview"`
	Summary       string `json:"summary"`
	Intent        string `json:"intent,omitempty"`
	ParamsJSON    string `json:"paramsJson,omitempty"`
	Source        string `json:"source"`
	Reason        string `json:"reason,omitempty"`
	CreatedAt     string `json:"createdAt"`
	ExpiresAt     string `json:"expiresAt"`
	RemainingSecs int    `json:"remainingSecs"`
	IsDanger      bool   `json:"isDanger"`
	// Pipeline 流水线类工具可视化预览（具体类型由 mcp 注入）
	Pipeline any `json:"pipeline,omitempty"`
}

// Request 一次待审批操作的完整描述（侧车可转交桌面）
type Request struct {
	Tool       string `json:"tool"`
	Server     string `json:"server"`
	Preview    string `json:"preview"`
	ParamsJSON string `json:"paramsJson"`
	Source     string `json:"source"`
	Reason     string `json:"reason"`
	IsDanger   bool   `json:"isDanger"`
	Pipeline   any    `json:"pipeline,omitempty"`
}

// Decision 审批决议
type Decision struct {
	Allow        bool
	RejectReason string
}

// Forwarder 把审批转交桌面应用
type Forwarder func(ctx context.Context, req Request) (allow bool, reason string, err error)

// BatchResult 批量审批结果
type BatchResult struct {
	Resolved int      `json:"resolved"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors,omitempty"`
}

// IntentFromParams 从参数对象取 intent
func IntentFromParams(params any) string {
	b, err := json.Marshal(params)
	if err != nil {
		return ""
	}
	return IntentFromJSON(string(b))
}

// IntentFromJSON 从 JSON 参数取 intent
func IntentFromJSON(paramsJSON string) string {
	paramsJSON = strings.TrimSpace(paramsJSON)
	if paramsJSON == "" {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(paramsJSON), &m); err != nil {
		return ""
	}
	if v, ok := m["intent"].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}
