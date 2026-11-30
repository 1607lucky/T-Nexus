package mcp

import (
	"fmt"
	"regexp"
	"strings"

	"TNexus/mcp/policy"
)

// DangerRule 危险黑名单规则（内置只读展示 / 自定义可编辑）
type DangerRule struct {
	Pattern string `json:"pattern"`
	Label   string `json:"label"`
	Kind    string `json:"kind"` // command | path
}

func stripDangerWhyPrefix(why string) string {
	for _, p := range []string{"命中危险黑名单: ", "命中致命黑名单: ", "命中自定义危险黑名单: "} {
		if strings.HasPrefix(why, p) {
			return strings.TrimPrefix(why, p)
		}
	}
	return why
}

func builtinSensitivePathRules() []DangerRule {
	return []DangerRule{
		{Pattern: "/etc/shadow", Label: "敏感路径禁止读写", Kind: "path"},
		{Pattern: "/etc/sudoers", Label: "敏感路径禁止读写", Kind: "path"},
		{Pattern: "/etc/passwd", Label: "敏感路径禁止读写", Kind: "path"},
		{Pattern: "/etc/sudoers.d/*", Label: "敏感路径禁止读写", Kind: "path"},
		{Pattern: "/boot/*", Label: "敏感路径禁止读写", Kind: "path"},
		{Pattern: "~/.ssh 与 */.ssh/*", Label: "敏感路径禁止读写", Kind: "path"},
		{Pattern: "*.pem / *.key / *.env / *.p12 / *.pfx", Label: "敏感路径禁止读写", Kind: "path"},
	}
}

// ListBuiltinDangerRules 返回内置危险黑名单（命令正则 + 敏感路径），只读展示用。
func ListBuiltinDangerRules() []DangerRule {
	seen := map[string]struct{}{}
	lethalRules := policy.LethalCommandRules()
	dangerRules := policy.DangerCommandRules()
	out := make([]DangerRule, 0, len(dangerRules)+len(lethalRules)+8)
	appendRule := func(pattern, why, kind string) {
		key := kind + "\x00" + pattern
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, DangerRule{
			Pattern: pattern,
			Label:   stripDangerWhyPrefix(why),
			Kind:    kind,
		})
	}
	for _, r := range lethalRules {
		appendRule(r.Re.String(), r.Why, "command")
	}
	for _, r := range dangerRules {
		appendRule(r.Re.String(), r.Why, "command")
	}
	out = append(out, builtinSensitivePathRules()...)
	return out
}

func (s *Service) ListBuiltinDangerPatterns() []DangerRule {
	return ListBuiltinDangerRules()
}

func (s *Service) ListCustomDangerPatterns() []string {
	st := s.GetSettings()
	return append([]string{}, st.CustomDangerPatterns...)
}

// ValidateRegexPattern 校验 Go regexp 是否可编译
func ValidateRegexPattern(pattern string) error {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return fmt.Errorf("正则不能为空")
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return fmt.Errorf("无效正则: %v", err)
	}
	return nil
}

// ValidateRegexPatterns 批量校验；返回每条的校验结果（顺序与入参一致）
func ValidateRegexPatterns(patterns []string) []map[string]any {
	out := make([]map[string]any, 0, len(patterns))
	for _, raw := range patterns {
		p := strings.TrimSpace(raw)
		item := map[string]any{"pattern": p, "ok": true, "error": ""}
		if err := ValidateRegexPattern(p); err != nil {
			item["ok"] = false
			item["error"] = err.Error()
		}
		out = append(out, item)
	}
	return out
}

func (s *Service) SaveCustomDangerPatterns(patterns []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var norm []string
	seen := map[string]struct{}{}
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if err := ValidateRegexPattern(p); err != nil {
			return wrapErr("[denied]", err.Error()+" — "+p)
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		norm = append(norm, p)
	}
	s.settings.CustomDangerPatterns = norm
	return saveSettings(s.settings)
}

func (s *Service) AddOutboundHost(host string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return fmt.Errorf("host 为空")
	}
	for _, h := range s.settings.OutboundHosts {
		if strings.EqualFold(h, host) {
			return nil
		}
	}
	s.settings.OutboundHosts = append(s.settings.OutboundHosts, host)
	return saveSettings(s.settings)
}
