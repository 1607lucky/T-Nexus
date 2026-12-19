package builtinai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"TNexus/mcp/storekit"
)

// Message 兼容协议消息
type Message struct {
	Role             string     `json:"role"`
	Content          string     `json:"content,omitempty"`
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	ToolCalls        []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
	Name             string     `json:"name,omitempty"`
}

// ToolCall 工具调用块
type ToolCall struct {
	Index    *int   `json:"index,omitempty"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

// ToolDef 工具定义
type ToolDef struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

// ChatRequest 聊天请求
type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Tools    []ToolDef `json:"tools,omitempty"`
	Stream   bool      `json:"stream,omitempty"`
}

// TokenUsage 单次请求 Token 用量
type TokenUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatResponse 聊天响应
type ChatResponse struct {
	ID      string      `json:"id"`
	Model   string      `json:"model"`
	Usage   *TokenUsage `json:"usage,omitempty"`
	Choices []struct {
		Index   int     `json:"index"`
		Message Message `json:"message"`
		Delta   struct {
			Role             string     `json:"role"`
			Content          string     `json:"content"`
			ReasoningContent string     `json:"reasoning_content"`
			Reasoning        string     `json:"reasoning"`
			ToolCalls        []ToolCall `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// StreamCallbacks 流式回调
type StreamCallbacks struct {
	OnContent   func(string)
	OnReasoning func(string)
	OnUsage     func(TokenUsage)
}

// HTTPClient 带超时的 HTTP 客户端
func HTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	return &http.Client{Timeout: timeout + 5*time.Second}
}

// HTTPClientTimeoutFromCtx 按 ctx deadline 估算客户端超时
func HTTPClientTimeoutFromCtx(ctx context.Context) time.Duration {
	if ctx == nil {
		return 120 * time.Second
	}
	dl, ok := ctx.Deadline()
	if !ok {
		return 120 * time.Second
	}
	d := time.Until(dl)
	if d < 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// ChatURL 拼 /chat/completions
func ChatURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

// DoChat 非流式调用
func DoChat(ctx context.Context, baseURL, apiKey string, req ChatRequest) (ChatResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, ChatURL(baseURL), bytes.NewReader(body))
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := HTTPClient(HTTPClientTimeoutFromCtx(ctx)).Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return ChatResponse{}, storekit.WrapErr("[timeout]", "模型请求超时或已取消")
		}
		return ChatResponse{}, storekit.WrapErr("[denied]", "请求模型失败: "+err.Error())
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var out ChatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return ChatResponse{}, storekit.WrapErr("[denied]", fmt.Sprintf("模型响应无法解析（HTTP %d）", resp.StatusCode))
	}
	if out.Error != nil && strings.TrimSpace(out.Error.Message) != "" {
		return out, storekit.WrapErr("[denied]", out.Error.Message)
	}
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		return out, storekit.WrapErr("[denied]", fmt.Sprintf("模型接口错误 HTTP %d：%s", resp.StatusCode, msg))
	}
	return out, nil
}

// StreamChat 流式输出正文与思考过程；tool_calls 在结束后合并返回
func StreamChat(ctx context.Context, baseURL, apiKey string, req ChatRequest, cb StreamCallbacks) (Message, error) {
	req.Stream = true
	body, err := json.Marshal(req)
	if err != nil {
		return Message{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, ChatURL(baseURL), bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	httpReq.Header.Set("Accept", "text/event-stream")
	resp, err := HTTPClient(HTTPClientTimeoutFromCtx(ctx)).Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return Message{}, storekit.WrapErr("[timeout]", "模型请求超时或已取消")
		}
		return Message{}, storekit.WrapErr("[denied]", "请求模型失败: "+err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return Message{}, storekit.WrapErr("[denied]", fmt.Sprintf("模型接口错误 HTTP %d：%s", resp.StatusCode, storekit.Clip(string(raw), 300)))
	}
	msg := Message{Role: "assistant"}
	toolAcc := map[int]*ToolCall{}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var chunk ChatResponse
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return msg, storekit.WrapErr("[denied]", chunk.Error.Message)
		}
		if chunk.Usage != nil && (chunk.Usage.TotalTokens > 0 || chunk.Usage.PromptTokens > 0 || chunk.Usage.CompletionTokens > 0) {
			if cb.OnUsage != nil {
				u := *chunk.Usage
				if u.TotalTokens == 0 {
					u.TotalTokens = u.PromptTokens + u.CompletionTokens
				}
				cb.OnUsage(u)
			}
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		d := chunk.Choices[0].Delta
		if reason := FirstNonEmpty(d.ReasoningContent, d.Reasoning); reason != "" {
			msg.ReasoningContent += reason
			if cb.OnReasoning != nil {
				cb.OnReasoning(reason)
			}
		}
		if d.Content != "" {
			msg.Content += d.Content
			if cb.OnContent != nil {
				cb.OnContent(d.Content)
			}
		}
		for i, tc := range d.ToolCalls {
			idx := i
			if tc.Index != nil {
				idx = *tc.Index
			}
			acc := toolAcc[idx]
			if acc == nil {
				acc = &ToolCall{Type: "function"}
				toolAcc[idx] = acc
			}
			if tc.ID != "" {
				acc.ID = tc.ID
			}
			if tc.Type != "" {
				acc.Type = tc.Type
			}
			if tc.Function.Name != "" {
				acc.Function.Name = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				acc.Function.Arguments += tc.Function.Arguments
			}
		}
	}
	if err := sc.Err(); err != nil && ctx.Err() == nil {
		return msg, storekit.WrapErr("[denied]", "读取模型流失败: "+err.Error())
	}
	if len(toolAcc) > 0 {
		maxIdx := -1
		for k := range toolAcc {
			if k > maxIdx {
				maxIdx = k
			}
		}
		for i := 0; i <= maxIdx; i++ {
			tc, ok := toolAcc[i]
			if !ok {
				continue
			}
			if tc.ID == "" {
				tc.ID = "call_" + fmt.Sprintf("%d_%d", time.Now().UnixNano(), i)
			}
			if tc.Type == "" {
				tc.Type = "function"
			}
			msg.ToolCalls = append(msg.ToolCalls, *tc)
		}
	}
	return msg, nil
}

// FirstNonEmpty 取首个非空白串
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
