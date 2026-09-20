package mcp

import (
	"fmt"
	"regexp"
	"strings"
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
	out := make([]DangerRule, 0, len(dangerCommandRules)+len(lethalCommandRules)+8)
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
	for _, r := range lethalCommandRules {
		appendRule(r.re.String(), r.why, "command")
	}
	for _, r := range dangerCommandRules {
		appendRule(r.re.String(), r.why, "command")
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

func (s *Service) SaveCustomDangerPatterns(patterns []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var norm []string
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, err := regexp.Compile(p); err != nil {
			return wrapErr("[denied]", "无效正则: "+p+" — "+err.Error())
		}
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
