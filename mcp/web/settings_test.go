package web

import "testing"

func TestBindAndListenHost(t *testing.T) {
	h, err := NormalizeBindHost("localhost")
	if err != nil || h != "127.0.0.1" {
		t.Fatalf("%q %v", h, err)
	}
	st := ConsoleSettings{BindLAN: true}
	if ResolveListenHost(st) != "0.0.0.0" {
		t.Fatal(ResolveListenHost(st))
	}
	if DisplayListenHost(st) != "127.0.0.1" {
		t.Fatal(DisplayListenHost(st))
	}
}

func TestBotNotifySignStable(t *testing.T) {
	a := BotNotifySign("sec", 1700000000)
	b := BotNotifySign("sec", 1700000000)
	if a == "" || a != b {
		t.Fatalf("%q %q", a, b)
	}
}
