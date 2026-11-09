package mcp

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"TNexus/crypto"
	"TNexus/data"

	"gopkg.in/yaml.v3"
)

const builtinAIFile = "builtin_ai.yaml"

// BuiltinAISettings 内置 AI（OpenAI 兼容协议）配置
type BuiltinAISettings struct {
	Enabled bool   `yaml:"enabled" json:"enabled"`
	BaseURL string `yaml:"baseUrl" json:"baseUrl"`
	Model   string `yaml:"model" json:"model"`
	// EncryptedAPIKey 加密落盘；前端用 ApiKey 写入明文（空=保留原密钥）
	EncryptedAPIKey string `yaml:"encryptedApiKey,omitempty" json:"-"`
	ApiKey          string `yaml:"-" json:"apiKey,omitempty"`
	HasAPIKey       bool   `yaml:"-" json:"hasApiKey"`
	// AllowTools 是否启用工具调用（Agent）
	AllowTools bool `yaml:"allowTools" json:"allowTools"`
	// AllowMutating 是否向模型暴露改动型工具（仍走审批）
	AllowMutating bool `yaml:"allowMutating" json:"allowMutating"`
	MaxRounds     int  `yaml:"maxRounds" json:"maxRounds"`
	// RoundTimeoutSecs 单轮模型请求超时（秒）；含流式读完
	RoundTimeoutSecs int `yaml:"roundTimeoutSecs" json:"roundTimeoutSecs"`
	// TotalTimeoutSecs 整次对话/Agent 总超时（秒，含工具）；0=不额外限制（仍受轮次与单轮超时约束）
	TotalTimeoutSecs int `yaml:"totalTimeoutSecs" json:"totalTimeoutSecs"`
	// DailyChatQuota 每日对话轮次上限（用户发一条算一轮）；0=不限
	DailyChatQuota int `yaml:"dailyChatQuota,omitempty" json:"dailyChatQuota"`
	// DailyChatUsed 今日已用次数（仅展示，不落盘）
	DailyChatUsed int    `yaml:"-" json:"dailyChatUsed"`
	SystemPrompt  string `yaml:"systemPrompt,omitempty" json:"systemPrompt,omitempty"`
	// MaxMessages / MaxSessions 容量上限（只读展示）
	MaxMessages int `yaml:"-" json:"maxMessages"`
	MaxSessions int `yaml:"-" json:"maxSessions"`
	// DefaultSystemPrompt 内置默认提示全文（设置页恢复默认用）
	DefaultSystemPrompt string `yaml:"-" json:"defaultSystemPrompt,omitempty"`
}

// BuiltinAITestResult 测连结果
type BuiltinAITestResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Model   string `json:"model,omitempty"`
	Latency int64  `json:"latencyMs"`
}

func defaultBuiltinAISettings() BuiltinAISettings {
	return BuiltinAISettings{
		Enabled:          false,
		BaseURL:          "https://api.openai.com/v1",
		Model:            "gpt-4o-mini",
		AllowTools:       true,
		AllowMutating:    false,
		MaxRounds:        8,
		RoundTimeoutSecs: 120,
		TotalTimeoutSecs: 600,
	}
}

func builtinAIPath() (string, error) {
	root, err := homeDir()
	if err != nil {
		return "", err
	}
	return join(root, builtinAIFile), nil
}

func loadBuiltinAISettings() BuiltinAISettings {
	s := defaultBuiltinAISettings()
	path, err := builtinAIPath()
	if err != nil {
		return s
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	_ = yaml.Unmarshal(b, &s)
	normalizeBuiltinAISettings(&s)
	s.HasAPIKey = strings.TrimSpace(s.EncryptedAPIKey) != ""
	s.ApiKey = ""
	return s
}

func saveBuiltinAISettings(s BuiltinAISettings) error {
	normalizeBuiltinAISettings(&s)
	path, err := builtinAIPath()
	if err != nil {
		return err
	}
	out := s
	out.ApiKey = ""
	out.HasAPIKey = false
	b, err := yaml.Marshal(out)
	if err != nil {
		return err
	}
	return data.WriteFileAtomic(path, b, 0600)
}

func normalizeBuiltinAISettings(s *BuiltinAISettings) {
	if s == nil {
		return
	}
	s.BaseURL = strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	if s.BaseURL == "" {
		s.BaseURL = "https://api.openai.com/v1"
	}
	s.Model = strings.TrimSpace(s.Model)
	if s.Model == "" {
		s.Model = "gpt-4o-mini"
	}
	if s.MaxRounds <= 0 {
		s.MaxRounds = 8
	}
	if s.MaxRounds > 24 {
		s.MaxRounds = 24
	}
	if s.DailyChatQuota < 0 {
		s.DailyChatQuota = 0
	}
	if s.DailyChatQuota > 10000 {
		s.DailyChatQuota = 10000
	}
	if s.RoundTimeoutSecs <= 0 {
		s.RoundTimeoutSecs = 120
	}
	if s.RoundTimeoutSecs < 15 {
		s.RoundTimeoutSecs = 15
	}
	if s.RoundTimeoutSecs > 600 {
		s.RoundTimeoutSecs = 600
	}
	if s.TotalTimeoutSecs < 0 {
		s.TotalTimeoutSecs = 0
	}
	if s.TotalTimeoutSecs > 3600 {
		s.TotalTimeoutSecs = 3600
	}
	// 若同时配置了总超时，保证不低于单轮
	if s.TotalTimeoutSecs > 0 && s.TotalTimeoutSecs < s.RoundTimeoutSecs {
		s.TotalTimeoutSecs = s.RoundTimeoutSecs
	}
}

const builtinAIUsageKey = "builtin-ai"

func builtinAIHost(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return ""
	}
	// 只记主机名，不记完整 URL / Key
	u := baseURL
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?"); i >= 0 {
		u = u[:i]
	}
	return u
}

func (s *Service) checkBuiltinAIChatQuota(st BuiltinAISettings) error {
	if st.DailyChatQuota <= 0 || s.usage == nil {
		return nil
	}
	ok, used := s.usage.inc(builtinAIUsageKey, st.DailyChatQuota)
	if !ok {
		return wrapErr("[denied]", fmt.Sprintf("今日内置 AI 对话配额已用完（%d 次），明日自动重置", used))
	}
	return nil
}

func (s *Service) GetBuiltinAISettings() BuiltinAISettings {
	st := loadBuiltinAISettings()
	st.MaxMessages = builtinAIMaxMsgs
	st.MaxSessions = builtinAIMaxSessions
	st.DefaultSystemPrompt = defaultBuiltinSystemPrompt()
	if s != nil && s.usage != nil {
		st.DailyChatUsed = s.usage.used(builtinAIUsageKey)
	}
	return st
}

// SaveBuiltinAISettings 保存配置；ApiKey 空表示保留原密钥，单横线 "-" 表示清空
func (s *Service) SaveBuiltinAISettings(in BuiltinAISettings) (BuiltinAISettings, error) {
	cur := loadBuiltinAISettings()
	next := in
	normalizeBuiltinAISettings(&next)
	key := strings.TrimSpace(in.ApiKey)
	switch {
	case key == "-":
		next.EncryptedAPIKey = ""
	case key != "":
		enc, err := crypto.EncryptText(key)
		if err != nil {
			return BuiltinAISettings{}, err
		}
		next.EncryptedAPIKey = enc
	default:
		next.EncryptedAPIKey = cur.EncryptedAPIKey
	}
	if err := saveBuiltinAISettings(next); err != nil {
		return BuiltinAISettings{}, err
	}
	return s.GetBuiltinAISettings(), nil
}

func (s *Service) builtinAIAPIKey() (string, error) {
	st := loadBuiltinAISettings()
	if strings.TrimSpace(st.EncryptedAPIKey) == "" {
		return "", wrapErr("[denied]", "请先配置 API Key")
	}
	return crypto.DecryptText(st.EncryptedAPIKey)
}

// builtinAISessions 内存中的进行中对话取消句柄
type builtinAIRuntime struct {
	mu            sync.Mutex
	cancels       map[string]func()
	gens          map[string]uint64
	nextGen       uint64
	reviewCancels map[string]context.CancelFunc
	reviewGens    map[string]uint64
	sessions      map[string]*BuiltinAISession
}

func (s *Service) ensureBuiltinAIRuntime() {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	if s.builtinAI == nil {
		s.builtinAI = &builtinAIRuntime{
			cancels:       map[string]func(){},
			gens:          map[string]uint64{},
			reviewCancels: map[string]context.CancelFunc{},
			reviewGens:    map[string]uint64{},
			sessions:      loadBuiltinAISessionsFromDisk(),
		}
	}
}
