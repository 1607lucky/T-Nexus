package sshpool

import (
	"errors"
	"testing"
)

func TestIsConnErr(t *testing.T) {
	if !IsConnErr(errors.New("connection reset by peer")) {
		t.Fatal("reset")
	}
	if IsConnErr(errors.New("exit status 1")) {
		t.Fatal("exit")
	}
}

func TestHumanizeAuthError(t *testing.T) {
	err := HumanizeAuthError(errors.New("ssh: unable to authenticate, no supported methods remain"))
	if err == nil || err.Error() != "密码或密钥不正确" {
		t.Fatal(err)
	}
	passthrough := HumanizeAuthError(errors.New("connection refused"))
	if passthrough.Error() != "connection refused" {
		t.Fatal(passthrough)
	}
}

func TestPoolNil(t *testing.T) {
	var p *Pool
	if _, err := p.Acquire("a"); err == nil {
		t.Fatal("nil pool")
	}
	p.Drop("a")
	p.CloseAll()
	if err := p.WithRetry(nil, "a", nil); err == nil {
		t.Fatal("nil with retry")
	}
}
