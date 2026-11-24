package pipeline

import (
	"testing"
	"time"
)

func TestParseCronSundayAlias(t *testing.T) {
	seven, err := ParseCron("0 0 * * 7")
	if err != nil {
		t.Fatal(err)
	}
	zero, err := ParseCron("0 0 * * 0")
	if err != nil {
		t.Fatal(err)
	}
	if seven.DowBits() != zero.DowBits() {
		t.Fatalf("7 vs 0: %b %b", seven.DowBits(), zero.DowBits())
	}
	from, _ := time.Parse(time.RFC3339, "2026-01-01T00:00:00Z")
	got, ok := seven.Next(from, time.UTC)
	if !ok || got.Format(time.RFC3339) != "2026-01-04T00:00:00Z" {
		t.Fatalf("next=%v ok=%v", got, ok)
	}
}

func TestPreviewSchedule(t *testing.T) {
	pv := PreviewSchedule("0 9 * * 1-5", "UTC", 3)
	if !pv.Valid || len(pv.Next) != 3 {
		t.Fatalf("%+v", pv)
	}
}
