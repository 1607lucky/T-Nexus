package builtinai

import (
	"strings"
	"time"

	"TNexus/mcp/storekit"

	"github.com/google/uuid"
)

// SessionListLess 列表排序：置顶优先，其次更新时间新→旧
func SessionListLess(a, b Session) bool {
	if a.Pinned != b.Pinned {
		return a.Pinned
	}
	return a.UpdatedAt > b.UpdatedAt
}

// SessionPreview 取首条用户消息摘要
func SessionPreview(sess *Session) string {
	if sess == nil {
		return ""
	}
	for _, m := range sess.Messages {
		if m.Role == "user" && strings.TrimSpace(m.Content) != "" {
			return storekit.Clip(m.Content, 48)
		}
	}
	return ""
}

// SortSessions 原地按 SessionListLess 排序
func SortSessions(list []Session) {
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if SessionListLess(list[j], list[i]) {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
}

// NewPausedMsg 工具轮次用尽等暂停提示
func NewPausedMsg(text string) ChatMsg {
	return ChatMsg{
		ID:      uuid.NewString(),
		Role:    "system",
		Content: "已暂停：" + strings.TrimSpace(text),
		At:      time.Now().Format(time.RFC3339),
	}
}

// NewErrorMsg 生成失败系统消息
func NewErrorMsg(errText string) ChatMsg {
	return ChatMsg{
		ID:      uuid.NewString(),
		Role:    "system",
		Content: "生成失败：" + strings.TrimSpace(errText),
		At:      time.Now().Format(time.RFC3339),
	}
}

// NewToolDef 从目录项拼兼容协议工具定义
func NewToolDef(name, title, description string) ToolDef {
	def := ToolDef{Type: "function"}
	def.Function.Name = name
	def.Function.Description = title + " — " + description
	def.Function.Parameters = map[string]any{
		"type":                 "object",
		"additionalProperties": true,
	}
	return def
}
