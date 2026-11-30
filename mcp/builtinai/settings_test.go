package builtinai

import "testing"

func TestNormalizeTimeouts(t *testing.T) {
	st := Settings{RoundTimeoutSecs: 5, TotalTimeoutSecs: 3}
	Normalize(&st)
	if st.RoundTimeoutSecs != 15 {
		t.Fatalf("round=%d", st.RoundTimeoutSecs)
	}
	if st.TotalTimeoutSecs < st.RoundTimeoutSecs {
		t.Fatalf("total=%d round=%d", st.TotalTimeoutSecs, st.RoundTimeoutSecs)
	}
}

func TestHostFromURL(t *testing.T) {
	if got := HostFromURL("https://example.com/v1/"); got != "example.com" {
		t.Fatalf("got=%q", got)
	}
}

func TestChatURL(t *testing.T) {
	if got := ChatURL("https://api.example.com/v1"); got != "https://api.example.com/v1/chat/completions" {
		t.Fatalf("got=%q", got)
	}
}
