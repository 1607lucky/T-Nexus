package builtinai

import (
	"strings"
	"testing"
)

func TestMessagesFromSession(t *testing.T) {
	sess := &Session{Messages: []ChatMsg{
		{Role: "system", Content: "skip"},
		{ID: "1", Role: "user", Content: "hi"},
		{ID: "2", Role: "assistant", Content: "ok", ToolCallsJSON: `[{"id":"c1","type":"function","function":{"name":"nexus_ping"}}]`},
		{ID: "3", Role: "tool", Tool: "nexus_ping", Content: "pong"},
	}}
	msgs := MessagesFromSession(sess)
	if len(msgs) != 3 || msgs[0].Role != "user" || len(msgs[1].ToolCalls) != 1 || msgs[2].ToolCallID != "call_3" {
		t.Fatalf("%+v", msgs)
	}
}

func TestFormatSkillsHint(t *testing.T) {
	if FormatSkillsHint(nil) != "" {
		t.Fatal("empty")
	}
	h := FormatSkillsHint([]map[string]any{{"name": "a", "description": "d"}})
	if !strings.Contains(h, "a") || !strings.Contains(h, "d") || !strings.Contains(h, "evaluate_skills") {
		t.Fatal(h)
	}
}

func TestEnsureToolCallIDs(t *testing.T) {
	calls := []ToolCall{{}}
	EnsureToolCallIDs(calls)
	if calls[0].ID == "" || calls[0].Type != "function" {
		t.Fatalf("%+v", calls[0])
	}
}

func TestWithSkillsHint(t *testing.T) {
	if WithSkillsHint("sys", "") != "sys" {
		t.Fatal("no hint")
	}
	if WithSkillsHint("sys", "hint") != "sys\n\nhint" {
		t.Fatal(WithSkillsHint("sys", "hint"))
	}
}
