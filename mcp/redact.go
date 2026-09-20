package mcp

import (
	"context"
	"os"
	"regexp"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

type redactRule struct {
	Name    string
	Kind    string
	Pattern *regexp.Regexp
	Builtin bool
}

type redactRuleYAML struct {
	Name    string `yaml:"name"`
	Pattern string `yaml:"pattern"`
	Kind    string `yaml:"kind"`
	Enabled *bool  `yaml:"enabled"`
}

type redactFileYAML struct {
	Rules []redactRuleYAML `yaml:"rules"`
}

var builtinRedactRules = []redactRule{
	{Name: "generic_password_line", Kind: "credential", Builtin: true, Pattern: regexp.MustCompile(`(?i)(password|passwd|pwd)\s*[:=]\s*(?P<secret>\S+)`)},
	{Name: "api_key_assign", Kind: "token", Builtin: true, Pattern: regexp.MustCompile(`(?i)(api[_-]?key|access[_-]?key)\s*[:=]\s*(?P<secret>\S+)`)},
	{Name: "bearer_token", Kind: "token", Builtin: true, Pattern: regexp.MustCompile(`(?i)Bearer\s+(?P<secret>[A-Za-z0-9._\-+/=]{8,})`)},
	{Name: "aws_access_key", Kind: "token", Builtin: true, Pattern: regexp.MustCompile(`\b(?P<secret>AKIA[0-9A-Z]{16})\b`)},
	{Name: "private_key_pem", Kind: "private_key", Builtin: true, Pattern: regexp.MustCompile(`(?s)-----BEGIN [^-]*PRIVATE KEY-----.*?-----END [^-]*PRIVATE KEY-----`)},
	{Name: "url_with_auth", Kind: "url_with_auth", Builtin: true, Pattern: regexp.MustCompile(`(?i)https?://[^:\s/]+:(?P<secret>[^@\s]+)@[^\s]+`)},
	{Name: "github_token", Kind: "token", Builtin: true, Pattern: regexp.MustCompile(`\b(?P<secret>(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9_]{20,}|github_pat_[A-Za-z0-9_]{20,})\b`)},
	{Name: "gitlab_pat", Kind: "token", Builtin: true, Pattern: regexp.MustCompile(`\b(?P<secret>glpat-[A-Za-z0-9_\-]{20,})\b`)},
	{Name: "openai_api_key", Kind: "token", Builtin: true, Pattern: regexp.MustCompile(`\b(?P<secret>sk-(?:proj-|svcacct-)?[A-Za-z0-9_\-]{20,})\b`)},
	{Name: "jwt_token", Kind: "token", Builtin: true, Pattern: regexp.MustCompile(`\b(?P<secret>eyJ[A-Za-z0-9_-]+\.eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+)\b`)},
	{Name: "postgres_url", Kind: "url_with_auth", Builtin: true, Pattern: regexp.MustCompile(`(?i)postgres(?:ql)?://[^:\s/]+:(?P<secret>[^@\s]+)@[^\s]+`)},
	{Name: "mysql_url", Kind: "url_with_auth", Builtin: true, Pattern: regexp.MustCompile(`(?i)mysql://[^:\s/]+:(?P<secret>[^@\s]+)@[^\s]+`)},
	{Name: "redis_url", Kind: "url_with_auth", Builtin: true, Pattern: regexp.MustCompile(`(?i)redis://(?:[^:\s/]+:)?(?P<secret>[^@/\s]+)@[^\s]+`)},
	{Name: "connection_string_pwd", Kind: "credential", Builtin: true, Pattern: regexp.MustCompile(`(?i);\s*(?:pwd|password)\s*=\s*(?P<secret>[^;\s"']+)`)},
}

var (
	redactRulesMu   sync.RWMutex
	cachedRedactAll []redactRule
)

func loadUserRedactRules() []redactRule {
	root, err := homeDir()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(join(root, "redaction.yaml"))
	if err != nil || len(b) == 0 {
		return nil
	}
	var f redactFileYAML
	if yaml.Unmarshal(b, &f) != nil {
		return nil
	}
	var out []redactRule
	for _, r := range f.Rules {
		if r.Enabled != nil && !*r.Enabled {
			continue
		}
		name := strings.TrimSpace(r.Name)
		pat := strings.TrimSpace(r.Pattern)
		if name == "" || pat == "" {
			continue
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			continue
		}
		kind := strings.TrimSpace(r.Kind)
		if kind == "" {
			kind = "generic"
		}
		out = append(out, redactRule{Name: name, Kind: kind, Pattern: re, Builtin: false})
	}
	return out
}

func allRedactRules() []redactRule {
	redactRulesMu.RLock()
	if cachedRedactAll != nil {
		defer redactRulesMu.RUnlock()
		return cachedRedactAll
	}
	redactRulesMu.RUnlock()

	redactRulesMu.Lock()
	defer redactRulesMu.Unlock()
	if cachedRedactAll != nil {
		return cachedRedactAll
	}
	all := append([]redactRule{}, builtinRedactRules...)
	all = append(all, loadUserRedactRules()...)
	cachedRedactAll = all
	return cachedRedactAll
}

func applyRedact(s string, stash func(plain, rule, kind string)) string {
	if s == "" {
		return s
	}
	out := s
	for _, rule := range allRedactRules() {
		out = rule.Pattern.ReplaceAllStringFunc(out, func(m string) string {
			if strings.Contains(m, "[REDACTED:") {
				return m
			}
			secret := m
			if sub := rule.Pattern.FindStringSubmatch(m); len(sub) > 0 {
				for i, name := range rule.Pattern.SubexpNames() {
					if name == "secret" && i < len(sub) && sub[i] != "" {
						secret = sub[i]
						break
					}
				}
			}
			if strings.Contains(secret, "[REDACTED:") {
				return m
			}
			if stash != nil {
				stash(secret, rule.Name, rule.Kind)
			}
			if strings.Contains(m, secret) && secret != m {
				return strings.Replace(m, secret, "[REDACTED:"+rule.Name+"]", 1)
			}
			return "[REDACTED:" + rule.Name + "]"
		})
	}
	return out
}

func (s *Service) redactText(ctx context.Context, text, server string) string {
	if s == nil || s.sensitive == nil {
		return applyRedact(text, nil)
	}
	days := 30
	if st := s.GetSettings(); st.RedactionTTLDays > 0 {
		days = st.RedactionTTLDays
	}
	return applyRedact(text, func(plain, rule, kind string) {
		ent, err := s.sensitive.Capture(plain, rule, kind, server, days)
		if err == nil {
			noteSensID(ctx, ent.ID)
		}
	})
}
