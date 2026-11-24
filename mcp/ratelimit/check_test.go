package ratelimit

import (
	"testing"
	"time"
)

func TestTokenKey(t *testing.T) {
	if TokenKey("") != "local" || TokenKey("  ") != "local" {
		t.Fatal("local")
	}
	if TokenKey(" abc ") != "abc" {
		t.Fatal("trim")
	}
}

func TestCheck_RateAndQuota(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	now := time.Now()
	lim := NewLimiter()
	usage := &UsageStore{day: todayKey(), cnt: map[string]int{}}

	if d := Check(lim, usage, "t1", 0, 0, now); d != nil {
		t.Fatal("unlimited")
	}
	if d := Check(lim, usage, "t1", 1, 0, now); d != nil {
		t.Fatal("first allow")
	}
	if d := Check(lim, usage, "t1", 1, 0, now); d == nil || d.Kind != "rate" {
		t.Fatalf("rate=%+v", d)
	}

	lim2 := NewLimiter()
	usage2 := &UsageStore{day: todayKey(), cnt: map[string]int{}}
	if d := Check(lim2, usage2, "t2", 0, 1, now); d != nil {
		t.Fatal("first quota")
	}
	if d := Check(lim2, usage2, "t2", 0, 1, now); d == nil || d.Kind != "quota" {
		t.Fatalf("quota=%+v", d)
	}
}
