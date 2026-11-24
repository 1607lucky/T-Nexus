package mcp

import (
	"os"
	"strings"
	"testing"

	"TNexus/crypto"
)

func TestBuiltinAISettingsRoundTrip(t *testing.T) {
	isolatedConfigHome(t)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	if err := crypto.InitVault(); err != nil {
		t.Fatal(err)
	}
	s := New()
	t.Cleanup(s.Stop)

	got, err := s.SaveBuiltinAISettings(BuiltinAISettings{
		Enabled:       true,
		BaseURL:       "https://example.com/v1/",
		Model:         "demo-model",
		ApiKey:        "sk-test-key-1234567890",
		AllowTools:    true,
		AllowMutating: false,
		MaxRounds:     6,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Enabled || !got.HasAPIKey || got.Model != "demo-model" {
		t.Fatalf("got %+v", got)
	}
	if got.BaseURL != "https://example.com/v1" {
		t.Fatalf("baseURL normalize: %s", got.BaseURL)
	}
	if got.ApiKey != "" {
		t.Fatal("api key must not echo")
	}
	key, err := s.builtinAIAPIKey()
	if err != nil || key != "sk-test-key-1234567890" {
		t.Fatalf("decrypt key=%q err=%v", key, err)
	}
	// 空 key 保留
	got2, err := s.SaveBuiltinAISettings(BuiltinAISettings{
		Enabled: true, BaseURL: got.BaseURL, Model: "demo-model-2", AllowTools: true, MaxRounds: 6,
	})
	if err != nil || !got2.HasAPIKey || got2.Model != "demo-model-2" {
		t.Fatalf("keep key: %+v err=%v", got2, err)
	}
}

func TestNewBuiltinAISession(t *testing.T) {
	isolatedConfigHome(t)
	s := New()
	t.Cleanup(s.Stop)
	sess := s.NewBuiltinAISession()
	if sess.ID == "" {
		t.Fatal("empty id")
	}
	list := s.ListBuiltinAISessions()
	if len(list) != 1 {
		t.Fatalf("list=%d", len(list))
	}
}

func TestBuiltinAIHostAndSessionPersist(t *testing.T) {
	if got := builtinAIHost("https://example.com/v1/"); got != "example.com" {
		t.Fatalf("host=%q", got)
	}
	dir := t.TempDir()
	t.Setenv("TNEXUS_CONFIG_HOME", dir)
	t.Setenv("TNEXUS_FORCE_FILE_KEYRING", "1")
	if err := crypto.InitVault(); err != nil {
		t.Fatal(err)
	}
	s := New()
	t.Cleanup(s.Stop)
	sess := s.NewBuiltinAISession()
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	s.builtinAI.NextGen++
	gen := s.builtinAI.NextGen
	s.builtinAI.Gens[sess.ID] = gen
	s.builtinAI.Mu.Unlock()
	if _, ok := s.appendBuiltinAssistant(sess.ID, "secret-chat-body", "", nil, gen, false); !ok {
		t.Fatal("append assistant failed")
	}
	encPath, _ := builtinAISessionsPath()
	raw, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "secret-chat-body") {
		t.Fatal("session file must not contain plaintext")
	}
	legacy, _ := builtinAISessionsLegacyPath()
	if _, err := os.Stat(legacy); err == nil {
		t.Fatal("legacy plaintext json should be removed")
	}
	s2 := New()
	t.Cleanup(s2.Stop)
	got, err := s2.GetBuiltinAISession(sess.ID)
	if err != nil || len(got.Messages) != 1 || got.Messages[0].Content != "secret-chat-body" {
		t.Fatalf("persist: %+v err=%v", got, err)
	}
}

func TestBuiltinAIChatQuota(t *testing.T) {
	isolatedConfigHome(t)
	s := New()
	t.Cleanup(s.Stop)
	st := BuiltinAISettings{DailyChatQuota: 1}
	if err := s.checkBuiltinAIChatQuota(st); err != nil {
		t.Fatal(err)
	}
	got := s.GetBuiltinAISettings()
	if got.DailyChatUsed != 1 {
		t.Fatalf("used=%d", got.DailyChatUsed)
	}
	if err := s.checkBuiltinAIChatQuota(st); err == nil {
		t.Fatal("expected quota deny")
	}
}

func TestBuiltinAITimeoutNormalize(t *testing.T) {
	st := BuiltinAISettings{RoundTimeoutSecs: 5, TotalTimeoutSecs: 3}
	normalizeBuiltinAISettings(&st)
	if st.RoundTimeoutSecs != 15 {
		t.Fatalf("round=%d", st.RoundTimeoutSecs)
	}
	if st.TotalTimeoutSecs < st.RoundTimeoutSecs {
		t.Fatalf("total=%d round=%d", st.TotalTimeoutSecs, st.RoundTimeoutSecs)
	}
}
