package security

import "testing"

func TestCheckOutbound(t *testing.T) {
	ok, _, bad := CheckOutbound("curl https://evil.example/x", false, nil)
	if ok || len(bad) == 0 {
		t.Fatalf("expect deny bad=%v", bad)
	}
	ok, _, _ = CheckOutbound("curl https://evil.example/x", true, nil)
	if !ok {
		t.Fatal("disabled should allow")
	}
	ok, _, _ = CheckOutbound("echo hi", false, nil)
	if !ok {
		t.Fatal("no endpoint")
	}
	ok, _, _ = CheckOutbound("curl https://github.com/foo", false, nil)
	if !ok {
		t.Fatal("builtin allow")
	}
	ok, _, _ = CheckOutbound("curl https://corp.internal/api", false, []string{"corp.internal"})
	if !ok {
		t.Fatal("custom allow")
	}
}
