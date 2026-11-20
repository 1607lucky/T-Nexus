package mcp

import (
	"strings"
	"testing"
)

func TestDBMissingPasswordErr(t *testing.T) {
	remote := Database{Engine: "mysql", Host: "10.8.0.1", User: "root"}
	if err := dbMissingPasswordErr(remote, ""); err == nil || !strings.Contains(err.Error(), "尚未设置密码") {
		t.Fatalf("remote empty pass: %v", err)
	}
	if err := dbMissingPasswordErr(remote, "x"); err != nil {
		t.Fatalf("with pass: %v", err)
	}
	local := Database{Engine: "mysql", Host: "127.0.0.1", User: "root"}
	if err := dbMissingPasswordErr(local, ""); err != nil {
		t.Fatalf("localhost empty should allow: %v", err)
	}
	redis := Database{Engine: "redis", Host: "10.8.0.1"}
	if err := dbMissingPasswordErr(redis, ""); err != nil {
		t.Fatalf("redis empty should allow: %v", err)
	}
}

func TestFormatSQLDialErr(t *testing.T) {
	raw := formatSQLDialErr("", &fakeErr{s: "Error 1045 (28000): Access denied for user 'root'@'x' (using password: NO)"})
	if !strings.Contains(raw, "未设置密码") {
		t.Fatalf("got %q", raw)
	}
}

type fakeErr struct{ s string }

func (e *fakeErr) Error() string { return e.s }
