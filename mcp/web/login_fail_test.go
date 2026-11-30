package web

import (
	"testing"
	"time"
)

func TestLoginFailTableBumpAndLock(t *testing.T) {
	tab := LoginFailTable{}
	for i := 0; i < MaxLoginFail-1; i++ {
		locked, left := tab.Bump("Alice", MaxLoginFail, LoginLockMins)
		if locked || left != MaxLoginFail-1-i {
			t.Fatalf("i=%d locked=%v left=%d", i, locked, left)
		}
	}
	locked, left := tab.Bump("alice", MaxLoginFail, LoginLockMins)
	if !locked || left != 0 {
		t.Fatalf("lock: %v %d", locked, left)
	}
	until, ok := tab.LockUntil("ALICE")
	if !ok || !time.Now().Before(until) {
		t.Fatal("LockUntil")
	}
	tab.Clear("Alice")
	if _, ok := tab.LockUntil("alice"); ok {
		t.Fatal("cleared")
	}
}
