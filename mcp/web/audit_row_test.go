package web

import "testing"

func TestBuildAuditRowsNewestFirst(t *testing.T) {
	raw := []AuditEntryInput{
		{ID: "1", Tool: "a", Reason: "old"},
		{ID: "2", Tool: "b", Reason: "new"},
	}
	rows := BuildAuditRowsNewestFirst(raw, 1, 120, 160)
	if len(rows) != 1 || rows[0].ID != "2" {
		t.Fatalf("%+v", rows)
	}
}

func TestCapSlice(t *testing.T) {
	in := []int{1, 2, 3}
	if len(CapSlice(in, 2)) != 2 || CapSlice(in, 0)[0] != 1 {
		t.Fatal(CapSlice(in, 2))
	}
}
