package mcp

import (
	"strings"
	"testing"
)

func TestBuildApprovalAIUserPrompt(t *testing.T) {
	s := &Service{}
	item := ApprovalItem{
		ID:       "a1",
		Tool:     "ssh_exec",
		Server:   "prod-web",
		Intent:   "重启网关",
		Preview:  "systemctl restart nginx",
		IsDanger: true,
		Source:   "内置 AI",
	}
	out := s.buildApprovalAIUserPrompt(item, []AuditEntry{
		{Time: "2026-01-01T00:00:00Z", Tool: "ssh_exec", Decision: "approved", Reason: "ok"},
	})
	for _, want := range []string{"ssh_exec", "prod-web", "重启网关", "systemctl restart nginx", "最近审计"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in prompt:\n%s", want, out)
		}
	}
	sys := approvalAIReviewSystemPrompt()
	for _, want := range []string{"建议", "要点", "核对", "180"} {
		if !strings.Contains(sys, want) {
			t.Fatalf("system prompt missing %q", want)
		}
	}
}
