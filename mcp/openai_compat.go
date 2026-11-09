package mcp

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
)

type oaiMessage struct {
	Role             string        `json:"role"`
	Content          string        `json:"content,omitempty"`
	ReasoningContent string        `json:"reasoning_content,omitempty"` // DeepSeek / 通义等思考链
	ToolCalls        []oaiToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string        `json:"tool_call_id,omitempty"`
	Name             string        `json:"name,omitempty"`
}

type oaiToolCall struct {
	Index    *int   `json:"index,omitempty"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

type oaiToolDef struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

type oaiChatRequest struct {
	Model         string            `json:"model"`
	Messages      []oaiMessage      `json:"messages"`
	Tools         []oaiToolDef      `json:"tools,omitempty"`
	Stream        bool              `json:"stream,omitempty"`
}

type oaiChatResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int        `json:"index"`
		Message oaiMessage `json:"message"`
		Delta   struct {
			Role             string        `json:"role"`
			Content          string        `json:"content"`
			ReasoningContent string        `json:"reasoning_content"`
			Reasoning        string        `json:"reasoning"` // 部分网关 / OpenRouter
			ToolCalls        []oaiToolCall `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func (s *Service) openaiHTTPClient() *http.Client {
	return s.openaiHTTPClientFor(0)
}

func (s *Service) openaiHTTPClientFor(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	// 比 context 略宽一点，优先让 ctx 取消给出可读错误
	return &http.Client{Timeout: timeout + 5*time.Second}
}

func httpClientTimeoutFromCtx(ctx context.Context) time.Duration {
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

func (s *Service) openaiChatURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

func (s *Service) openaiDoChat(ctx context.Context, apiKey string, req oaiChatRequest) (oaiChatResponse, error) {
	st := loadBuiltinAISettings()
	body, err := json.Marshal(req)
	if err != nil {
		return oaiChatResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.openaiChatURL(st.BaseURL), bytes.NewReader(body))
	if err != nil {
		return oaiChatResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := s.openaiHTTPClientFor(httpClientTimeoutFromCtx(ctx)).Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return oaiChatResponse{}, wrapErr("[timeout]", "模型请求超时或已取消")
		}
		return oaiChatResponse{}, wrapErr("[denied]", "请求模型失败: "+err.Error())
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	var out oaiChatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return oaiChatResponse{}, wrapErr("[denied]", fmt.Sprintf("模型响应无法解析（HTTP %d）", resp.StatusCode))
	}
	if out.Error != nil && strings.TrimSpace(out.Error.Message) != "" {
		return out, wrapErr("[denied]", out.Error.Message)
	}
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		return out, wrapErr("[denied]", fmt.Sprintf("模型接口错误 HTTP %d：%s", resp.StatusCode, msg))
	}
	return out, nil
}

// oaiStreamCallbacks 流式回调；字段均可为 nil
type oaiStreamCallbacks struct {
	OnContent   func(string)
	OnReasoning func(string)
}

// openaiStreamChat 流式输出正文与思考过程；tool_calls 在结束后合并返回
func (s *Service) openaiStreamChat(ctx context.Context, apiKey string, req oaiChatRequest, cb oaiStreamCallbacks) (oaiMessage, error) {
	st := loadBuiltinAISettings()
	req.Stream = true
	body, err := json.Marshal(req)
	if err != nil {
		return oaiMessage{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.openaiChatURL(st.BaseURL), bytes.NewReader(body))
	if err != nil {
		return oaiMessage{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	httpReq.Header.Set("Accept", "text/event-stream")
	resp, err := s.openaiHTTPClientFor(httpClientTimeoutFromCtx(ctx)).Do(httpReq)
	if err != nil {
		if ctx.Err() != nil {
			return oaiMessage{}, wrapErr("[timeout]", "模型请求超时或已取消")
		}
		return oaiMessage{}, wrapErr("[denied]", "请求模型失败: "+err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return oaiMessage{}, wrapErr("[denied]", fmt.Sprintf("模型接口错误 HTTP %d：%s", resp.StatusCode, clip(string(raw), 300)))
	}

	msg := oaiMessage{Role: "assistant"}
	toolAcc := map[int]*oaiToolCall{}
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
		var chunk oaiChatResponse
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return msg, wrapErr("[denied]", chunk.Error.Message)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		d := chunk.Choices[0].Delta
		if reason := firstNonEmpty(d.ReasoningContent, d.Reasoning); reason != "" {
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
				acc = &oaiToolCall{Type: "function"}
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
		return msg, wrapErr("[denied]", "读取模型流失败: "+err.Error())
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

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// TestBuiltinAI 发一条极短请求验证配置
func (s *Service) TestBuiltinAI(ctx context.Context) (BuiltinAITestResult, error) {
	st := loadBuiltinAISettings()
	key, err := s.builtinAIAPIKey()
	if err != nil {
		return BuiltinAITestResult{OK: false, Message: err.Error()}, err
	}
	start := time.Now()
	resp, err := s.openaiDoChat(ctx, key, oaiChatRequest{
		Model: st.Model,
		Messages: []oaiMessage{
			{Role: "user", Content: "请只回复：ok"},
		},
	})
	lat := time.Since(start).Milliseconds()
	if err != nil {
		return BuiltinAITestResult{OK: false, Message: err.Error(), Latency: lat}, err
	}
	model := resp.Model
	if model == "" {
		model = st.Model
	}
	return BuiltinAITestResult{OK: true, Message: "连通正常", Model: model, Latency: lat}, nil
}
