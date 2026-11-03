package mcp

import (
	"strings"
	"testing"
)

// 批量审批遇到已结束/超时的单项时要继续处理其余项，并返回统计
func TestResolveApprovalBatchContinuesAfterFailure(t *testing.T) {
	s, _ := newGuardTestService(t)
	id1, ch1 := s.approvals.Enqueue(ApprovalRequest{Tool: "ssh_exec", Server: "prod-1", Preview: "echo one", Source: "test"})
	id2, ch2 := s.approvals.Enqueue(ApprovalRequest{Tool: "db_exec", Server: "db-1", Preview: "update t", Source: "test"})

	res := s.ResolveApprovalBatch([]string{id1, "ap_missing", id2, id1}, true, "")
	if res.Resolved != 2 || res.Failed != 1 {
		t.Fatalf("批量结果 = %+v，期望 resolved=2 failed=1", res)
	}
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0], "不存在") {
		t.Fatalf("应记录失败原因，实际 %v", res.Errors)
	}
	for name, ch := range map[string]<-chan approvalDecision{"id1": ch1, "id2": ch2} {
		select {
		case d := <-ch:
			if !d.allow {
				t.Fatalf("%s 应收到放行决策", name)
			}
		default:
			t.Fatalf("%s 没有收到决策", name)
		}
	}
	// 已处理的项不应再出现在待审批里
	if got := len(s.ListApprovals()); got != 0 {
		t.Fatalf("处理后仍有 %d 条待审批", got)
	}
}
