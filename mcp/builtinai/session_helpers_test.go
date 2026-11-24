package builtinai

import (
	"testing"
)

func TestSessionListLessAndSort(t *testing.T) {
	list := []Session{
		{ID: "a", UpdatedAt: "2024-01-01", Pinned: false},
		{ID: "b", UpdatedAt: "2024-02-01", Pinned: true},
		{ID: "c", UpdatedAt: "2024-03-01", Pinned: false},
	}
	SortSessions(list)
	if list[0].ID != "b" || list[1].ID != "c" {
		t.Fatalf("%+v", list)
	}
}

func TestSessionPreview(t *testing.T) {
	s := &Session{Messages: []ChatMsg{{Role: "assistant", Content: "hi"}, {Role: "user", Content: "hello world"}}}
	if SessionPreview(s) != "hello world" {
		t.Fatal(SessionPreview(s))
	}
	if SessionPreview(nil) != "" {
		t.Fatal("nil")
	}
}

func TestNewPausedAndErrorMsg(t *testing.T) {
	p := NewPausedMsg("轮次用尽")
	if p.Role != "system" || p.Content != "已暂停：轮次用尽" {
		t.Fatalf("%+v", p)
	}
	e := NewErrorMsg("超时")
	if e.Content != "生成失败：超时" {
		t.Fatalf("%+v", e)
	}
}

func TestNewToolDef(t *testing.T) {
	d := NewToolDef("ssh_exec", "执行", "远程命令")
	if d.Type != "function" || d.Function.Name != "ssh_exec" || d.Function.Description != "执行 — 远程命令" {
		t.Fatalf("%+v", d)
	}
}
