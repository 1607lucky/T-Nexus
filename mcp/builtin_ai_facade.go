package mcp

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"TNexus/crypto"
	"TNexus/mcp/builtinai"
)

type (
	BuiltinAISettings   = builtinai.Settings
	BuiltinAITestResult = builtinai.TestResult
	BuiltinAISession    = builtinai.Session
	BuiltinAIChatMsg    = builtinai.ChatMsg
	BuiltinAIChatEvent  = builtinai.ChatEvent

	oaiMessage         = builtinai.Message
	oaiToolCall        = builtinai.ToolCall
	oaiToolDef         = builtinai.ToolDef
	oaiChatRequest     = builtinai.ChatRequest
	oaiChatResponse    = builtinai.ChatResponse
	oaiStreamCallbacks = builtinai.StreamCallbacks
)

const (
	builtinAIFile           = builtinai.SettingsFile
	builtinAISessionsFile   = builtinai.SessionsEnc
	builtinAISessionsLegacy = builtinai.SessionsLeg
	builtinAIMaxSessions    = builtinai.MaxSessions
	builtinAIMaxMsgs        = builtinai.MaxMsgs
	builtinAIUsageKey       = builtinai.UsageKey
)

func defaultBuiltinAISettings() BuiltinAISettings     { return builtinai.DefaultSettings() }
func loadBuiltinAISettings() BuiltinAISettings        { return builtinai.Load() }
func saveBuiltinAISettings(s BuiltinAISettings) error { return builtinai.Save(s) }
func normalizeBuiltinAISettings(s *BuiltinAISettings) { builtinai.Normalize(s) }
func builtinAIHost(baseURL string) string             { return builtinai.HostFromURL(baseURL) }
func firstNonEmpty(vals ...string) string             { return builtinai.FirstNonEmpty(vals...) }
func builtinAIPath() (string, error)                  { return builtinai.Path() }

func (s *Service) openaiHTTPClient() *http.Client {
	return s.openaiHTTPClientFor(0)
}

func (s *Service) openaiHTTPClientFor(timeout time.Duration) *http.Client {
	_ = s
	return builtinai.HTTPClient(timeout)
}

func (s *Service) openaiChatURL(base string) string {
	_ = s
	return builtinai.ChatURL(base)
}

func (s *Service) openaiDoChat(ctx context.Context, apiKey string, req oaiChatRequest) (oaiChatResponse, error) {
	_ = s
	st := loadBuiltinAISettings()
	return builtinai.DoChat(ctx, st.BaseURL, apiKey, req)
}

func (s *Service) openaiStreamChat(ctx context.Context, apiKey string, req oaiChatRequest, cb oaiStreamCallbacks) (oaiMessage, error) {
	_ = s
	st := loadBuiltinAISettings()
	return builtinai.StreamChat(ctx, st.BaseURL, apiKey, req, cb)
}

func (s *Service) builtinAIAPIKey() (string, error) {
	_ = s
	return builtinai.DecryptAPIKey(loadBuiltinAISettings())
}

// TestBuiltinAI 发一条极短请求验证配置
func (s *Service) TestBuiltinAI(ctx context.Context) (BuiltinAITestResult, error) {
	st := loadBuiltinAISettings()
	key, err := s.builtinAIAPIKey()
	if err != nil {
		return BuiltinAITestResult{OK: false, Message: err.Error()}, err
	}
	start := time.Now()
	resp, err := s.openaiDoChat(ctx, key, oaiChatRequest{
		Model: st.Model,
		Messages: []oaiMessage{
			{Role: "user", Content: "请只回复：ok"},
		},
	})
	lat := time.Since(start).Milliseconds()
	if err != nil {
		return BuiltinAITestResult{OK: false, Message: err.Error(), Latency: lat}, err
	}
	model := resp.Model
	if model == "" {
		model = st.Model
	}
	return BuiltinAITestResult{OK: true, Message: "连通正常", Model: model, Latency: lat}, nil
}

func (s *Service) checkBuiltinAIChatQuota(st BuiltinAISettings) error {
	if st.DailyChatQuota <= 0 || s.usage == nil {
		return nil
	}
	ok, used := s.usage.Inc(builtinAIUsageKey, st.DailyChatQuota)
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
		st.DailyChatUsed = s.usage.Used(builtinAIUsageKey)
	}
	return st
}

// SaveBuiltinAISettings 保存配置；ApiKey 空表示保留原密钥，单横线 "-" 表示清空
func (s *Service) SaveBuiltinAISettings(in BuiltinAISettings) (BuiltinAISettings, error) {
	cur := loadBuiltinAISettings()
	next := in
	normalizeBuiltinAISettings(&next)

	// 合并多模型档案（按 ID 保留既有加密密钥）
	curByID := make(map[string]builtinai.ModelProfile, len(cur.Profiles))
	for _, p := range cur.Profiles {
		curByID[p.ID] = p
	}
	if len(in.Profiles) > 0 {
		merged := make([]builtinai.ModelProfile, 0, len(in.Profiles))
		for _, p := range in.Profiles {
			p.ID = strings.TrimSpace(p.ID)
			p.Name = strings.TrimSpace(p.Name)
			p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
			p.Model = strings.TrimSpace(p.Model)
			if p.ID == "" || p.Model == "" {
				continue
			}
			if p.Name == "" {
				p.Name = p.Model
			}
			pk := strings.TrimSpace(p.ApiKey)
			switch {
			case pk == "-":
				p.EncryptedAPIKey = ""
			case pk != "":
				enc, err := crypto.EncryptText(pk)
				if err != nil {
					return BuiltinAISettings{}, err
				}
				p.EncryptedAPIKey = enc
			default:
				if old, ok := curByID[p.ID]; ok {
					p.EncryptedAPIKey = old.EncryptedAPIKey
				} else if p.ID == strings.TrimSpace(in.ActiveProfileID) && cur.EncryptedAPIKey != "" {
					p.EncryptedAPIKey = cur.EncryptedAPIKey
				}
			}
			p.ApiKey = ""
			p.HasAPIKey = p.EncryptedAPIKey != ""
			merged = append(merged, p)
		}
		next.Profiles = merged
	}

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

	// 若指定了当前激活档案，且切换了档案，则同步档案内的地址/模型/密钥
	activeID := strings.TrimSpace(next.ActiveProfileID)
	if activeID != "" {
		for i := range next.Profiles {
			if next.Profiles[i].ID == activeID {
				if activeID != strings.TrimSpace(cur.ActiveProfileID) && key == "" {
					next.BaseURL = next.Profiles[i].BaseURL
					next.Model = next.Profiles[i].Model
					next.EncryptedAPIKey = next.Profiles[i].EncryptedAPIKey
				} else {
					next.Profiles[i].BaseURL = next.BaseURL
					next.Profiles[i].Model = next.Model
					next.Profiles[i].EncryptedAPIKey = next.EncryptedAPIKey
				}
				break
			}
		}
	}

	if err := saveBuiltinAISettings(next); err != nil {
		return BuiltinAISettings{}, err
	}
	return s.GetBuiltinAISettings(), nil
}
