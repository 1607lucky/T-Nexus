package mcp

import "testing"

func TestNewPausedChatMsg(t *testing.T) {
	m := newPausedChatMsg("工具轮次已用尽")
	if m.Role != "system" || m.Content != "已暂停：工具轮次已用尽" {
		t.Fatalf("%+v", m)
	}
}
