package builtinai

import (
	"os"
	"strings"

	"TNexus/crypto"
	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

const SettingsFile = "builtin_ai.yaml"

// ModelProfile 可保存的模型配置档案（便于快速切换服务商/模型）
type ModelProfile struct {
	ID              string `yaml:"id" json:"id"`
	Name            string `yaml:"name" json:"name"`
	BaseURL         string `yaml:"baseUrl" json:"baseUrl"`
	Model           string `yaml:"model" json:"model"`
	EncryptedAPIKey string `yaml:"encryptedApiKey,omitempty" json:"-"`
	ApiKey          string `yaml:"-" json:"apiKey,omitempty"`
	HasAPIKey       bool   `yaml:"-" json:"hasApiKey"`
}

// Settings 内置对话配置（兼容 /v1）
type Settings struct {
	Enabled             bool           `yaml:"enabled" json:"enabled"`
	BaseURL             string         `yaml:"baseUrl" json:"baseUrl"`
	Model               string         `yaml:"model" json:"model"`
	EncryptedAPIKey     string         `yaml:"encryptedApiKey,omitempty" json:"-"`
	ApiKey              string         `yaml:"-" json:"apiKey,omitempty"`
	HasAPIKey           bool           `yaml:"-" json:"hasApiKey"`
	ActiveProfileID     string         `yaml:"activeProfileId,omitempty" json:"activeProfileId,omitempty"`
	Profiles            []ModelProfile `yaml:"profiles,omitempty" json:"profiles,omitempty"`
	AllowTools          bool           `yaml:"allowTools" json:"allowTools"`
	AllowMutating       bool           `yaml:"allowMutating" json:"allowMutating"`
	MaxRounds           int            `yaml:"maxRounds" json:"maxRounds"`
	RoundTimeoutSecs    int            `yaml:"roundTimeoutSecs" json:"roundTimeoutSecs"`
	TotalTimeoutSecs    int            `yaml:"totalTimeoutSecs" json:"totalTimeoutSecs"`
	DailyChatQuota      int            `yaml:"dailyChatQuota,omitempty" json:"dailyChatQuota"`
	DailyChatUsed       int            `yaml:"-" json:"dailyChatUsed"`
	SystemPrompt        string         `yaml:"systemPrompt,omitempty" json:"systemPrompt,omitempty"`
	MaxMessages         int            `yaml:"-" json:"maxMessages"`
	MaxSessions         int            `yaml:"-" json:"maxSessions"`
	DefaultSystemPrompt string         `yaml:"-" json:"defaultSystemPrompt,omitempty"`
}

// TestResult 测连结果
type TestResult struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	Model   string `json:"model,omitempty"`
	Latency int64  `json:"latencyMs"`
}

// DefaultSettings 默认配置
func DefaultSettings() Settings {
	return Settings{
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

// Path 配置文件路径
func Path() (string, error) {
	root, err := storekit.HomeDir()
	if err != nil {
		return "", err
	}
	return storekit.Join(root, SettingsFile), nil
}

// Load 读取配置
func Load() Settings {
	s := DefaultSettings()
	path, err := Path()
	if err != nil {
		return s
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	_ = yaml.Unmarshal(b, &s)
	Normalize(&s)
	s.HasAPIKey = strings.TrimSpace(s.EncryptedAPIKey) != ""
	s.ApiKey = ""
	for i := range s.Profiles {
		s.Profiles[i].HasAPIKey = strings.TrimSpace(s.Profiles[i].EncryptedAPIKey) != ""
		s.Profiles[i].ApiKey = ""
	}
	return s
}

// Save 写入配置（不含明文 Key）
func Save(s Settings) error {
	Normalize(&s)
	path, err := Path()
	if err != nil {
		return err
	}
	out := s
	out.ApiKey = ""
	out.HasAPIKey = false
	if len(s.Profiles) > 0 {
		out.Profiles = make([]ModelProfile, len(s.Profiles))
		for i, p := range s.Profiles {
			p.ApiKey = ""
			p.HasAPIKey = false
			out.Profiles[i] = p
		}
	}
	b, err := yaml.Marshal(out)
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(path, b, 0600)
}

// Normalize 夹取与默认值
func Normalize(s *Settings) {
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
	if s.TotalTimeoutSecs > 0 && s.TotalTimeoutSecs < s.RoundTimeoutSecs {
		s.TotalTimeoutSecs = s.RoundTimeoutSecs
	}
}

// HostFromURL 只取主机名（审计用）
func HostFromURL(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return ""
	}
	u := baseURL
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?"); i >= 0 {
		u = u[:i]
	}
	return u
}

// DecryptAPIKey 解密落盘密钥
func DecryptAPIKey(st Settings) (string, error) {
	if strings.TrimSpace(st.EncryptedAPIKey) == "" {
		return "", storekit.WrapErr("[denied]", "请先配置 API Key")
	}
	return crypto.DecryptText(st.EncryptedAPIKey)
}
