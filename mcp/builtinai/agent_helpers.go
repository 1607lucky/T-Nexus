package builtinai

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// MessagesFromSession 将会话历史转为兼容协议消息（不含系统提示；跳过 system 气泡）
func MessagesFromSession(sess *Session) []Message {
	if sess == nil {
		return nil
	}
	out := make([]Message, 0, len(sess.Messages))
	for _, m := range sess.Messages {
		switch m.Role {
		case "user":
			out = append(out, Message{Role: "user", Content: m.Content})
		case "assistant":
			am := Message{Role: "assistant", Content: m.Content}
			if strings.TrimSpace(m.ToolCallsJSON) != "" {
				_ = json.Unmarshal([]byte(m.ToolCallsJSON), &am.ToolCalls)
			}
			out = append(out, am)
		case "tool":
			callID := strings.TrimSpace(m.ToolCallID)
			if callID == "" {
				callID = "call_" + m.ID
			}
			out = append(out, Message{
				Role: "tool", Content: m.Content, Name: m.Tool, ToolCallID: callID,
			})
		}
	}
	return out
}

// FormatSkillsHint 技能短目录提示；cat 项需含 name / description
func FormatSkillsHint(cat []map[string]any) string {
	if len(cat) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("可用技能短目录（循序披露：先 evaluate_skills，再 get_skill(outline/full)，禁止一次拉多份全文）：\n")
	limit := len(cat)
	if limit > 24 {
		limit = 24
	}
	for i := 0; i < limit; i++ {
		name, _ := cat[i]["name"].(string)
		desc, _ := cat[i]["description"].(string)
		if name == "" {
			continue
		}
		b.WriteString("- ")
		b.WriteString(name)
		if desc != "" {
			b.WriteString("：")
			b.WriteString(desc)
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}

// EnsureToolCallIDs 补全空 ID / Type
func EnsureToolCallIDs(calls []ToolCall) {
	for i := range calls {
		if strings.TrimSpace(calls[i].ID) == "" {
			calls[i].ID = "call_" + uuid.NewString()
		}
		if calls[i].Type == "" {
			calls[i].Type = "function"
		}
	}
}

// PauseRoundsMessage 工具轮次用尽暂停文案
func PauseRoundsMessage(maxRounds int) string {
	return fmt.Sprintf("工具轮次已用尽（上限 %d）。可点「继续」在现有上下文上再跑，或点「重试」从头再来；也可在模型设置提高上限。", maxRounds)
}

// WithSkillsHint 系统提示后追加技能目录（hint 空则原样返回）
func WithSkillsHint(sys, hint string) string {
	hint = strings.TrimSpace(hint)
	if hint == "" {
		return sys
	}
	sys = strings.TrimSpace(sys)
	if sys == "" {
		return hint
	}
	return sys + "\n\n" + hint
}
