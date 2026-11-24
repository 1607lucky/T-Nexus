package sensitive

import (
	"os"
	"regexp"
	"strings"
	"sync"

	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

// FileRedaction 用户自定义脱敏规则文件名
const FileRedaction = "redaction.yaml"

// Rule 单条出口脱敏规则（内置或用户自定义）
type Rule struct {
	Name    string
	Kind    string
	Pattern *regexp.Regexp
	Builtin bool
}

type ruleYAML struct {
	Name    string `yaml:"name"`
	Pattern string `yaml:"pattern"`
	Kind    string `yaml:"kind"`
	Enabled *bool  `yaml:"enabled"`
}

type fileYAML struct {
	Rules []ruleYAML `yaml:"rules"`
}

var builtinRules = []Rule{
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
	rulesMu   sync.RWMutex
	cachedAll []Rule
)

func loadUserRules() []Rule {
	root, err := storekit.HomeDir()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(storekit.Join(root, FileRedaction))
	if err != nil || len(b) == 0 {
		return nil
	}
	var f fileYAML
	if yaml.Unmarshal(b, &f) != nil {
		return nil
	}
	var out []Rule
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
		out = append(out, Rule{Name: name, Kind: kind, Pattern: re, Builtin: false})
	}
	return out
}

func AllRules() []Rule {
	rulesMu.RLock()
	if cachedAll != nil {
		defer rulesMu.RUnlock()
		return cachedAll
	}
	rulesMu.RUnlock()

	rulesMu.Lock()
	defer rulesMu.Unlock()
	if cachedAll != nil {
		return cachedAll
	}
	all := append([]Rule{}, builtinRules...)
	all = append(all, loadUserRules()...)
	cachedAll = all
	return cachedAll
}

func Apply(s string, stash func(plain, rule, kind string)) string {
	if s == "" {
		return s
	}
	out := s
	for _, rule := range AllRules() {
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
