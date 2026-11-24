package pipeline

import (
	"context"
	"testing"
	"time"
)

func TestRunWaitTask(t *testing.T) {
	code, out, err := RunWaitTask(context.Background(), 0)
	if code != 0 || err != nil {
		t.Fatalf("%d %v", code, err)
	}
	_ = out
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	code, _, err = RunWaitTask(ctx, 5)
	if code != 130 || err == nil {
		t.Fatalf("cancelled: %d %v", code, err)
	}
}

func TestIsCommandTask(t *testing.T) {
	if !IsCommandTask(TaskShell) || !IsCommandTask(TaskSSH) {
		t.Fatal("shell/ssh")
	}
	if IsCommandTask(TaskWait) {
		t.Fatal("wait")
	}
}

func TestRunHTTPCheckBadURL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	code, _, err := RunHTTPCheck(ctx, "GET", "://bad", 200, time.Second)
	if err == nil || code == 0 {
		t.Fatal("expected error")
	}
}
