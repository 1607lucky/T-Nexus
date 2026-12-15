package mcp

import (
	"strings"
	"testing"
)

func TestServiceSnippetsIncludesExecPathAndPort(t *testing.T) {
	s, _ := newTestService(t)
	sn := s.Snippets()
	if sn.HTTPPort <= 0 {
		t.Fatalf("HTTPPort 应大于 0，实际: %d", sn.HTTPPort)
	}
	if !strings.Contains(sn.HTTPURL, "/mcp") {
		t.Fatalf("HTTPURL 应包含 /mcp，实际: %s", sn.HTTPURL)
	}
	if strings.TrimSpace(sn.ExecPath) == "" {
		t.Fatalf("ExecPath 不应为空")
	}
}
