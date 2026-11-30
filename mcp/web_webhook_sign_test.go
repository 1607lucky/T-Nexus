package mcp

import (
	"strings"
	"testing"
)

func TestBotNotifySignMatchesFeishuStyle(t *testing.T) {
	// 与飞书文档算法一致：key = timestamp+"\n"+secret，msg 为空，再 Base64
	got := botNotifySign("test_secret", 1599360473)
	want := "FW06sV98dJlmB07TC2kBBUSpkGrDmWP+mE2IRa7SQhA="
	if got != want {
		t.Fatalf("botNotifySign=%q，期望 %q", got, want)
	}
}

func TestEncodeNotifyBodyBotIncludesSignStrings(t *testing.T) {
	raw, err := encodeNotifyBody("bot", webHookPayload{
		Type: "test", Title: "标题", Body: "正文", URL: "https://example.com/#/approvals/1", At: "now",
	}, "test_secret")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, part := range []string{`"msg_type":"text"`, `"timestamp":"`, `"sign":"`} {
		if !strings.Contains(s, part) {
			t.Fatalf("飞书体缺少 %s: %s", part, s)
		}
	}
}
