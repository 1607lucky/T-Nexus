package mcp

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type SkillHit struct {
	Name        string   `json:"name"`
	Source      string   `json:"source"`
	Description string   `json:"description"`
	Triggers    []string `json:"triggers"`
	HitCount    int      `json:"hitCount"`
}

type builtinSkill struct {
	Name        string
	Description string
	Triggers    []string
	Body        string
}

type Knowledge struct{}

func newKnowledge() *Knowledge {
	_ = mustSubdir(userSkillsDir)
	return &Knowledge{}
}

func skillNameOK(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func (k *Knowledge) ListSkillNames() []string {
	seen := map[string]struct{}{}
	var out []string
	for _, s := range builtinSkills() {
		if _, ok := seen[s.Name]; ok {
			continue
		}
		seen[s.Name] = struct{}{}
		out = append(out, s.Name)
	}
	dir := mustSubdir(userSkillsDir)
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	if out == nil {
		out = []string{}
	}
	sort.Strings(out)
	return out
}

func (k *Knowledge) ListSkills() []map[string]any {
	return k.listSkills(false)
}

// ListSkillsCatalog MCP evaluate_skills（无 prompt）用：仅 name/source/description（截断），无 triggers/正文
func (k *Knowledge) ListSkillsCatalog() []map[string]any {
	return k.listSkills(true)
}

func (k *Knowledge) listSkills(catalogOnly bool) []map[string]any {
	byName := map[string]map[string]any{}
	order := make([]string, 0)
	add := func(name, source, desc string, triggers []string) {
		if _, ok := byName[name]; !ok {
			order = append(order, name)
		}
		if source == "builtin" {
			if _, ok := byName[name]; ok {
				return
			}
		}
		descOut := strings.TrimSpace(desc)
		if catalogOnly {
			descOut = clipRunes(descOut, 100)
			byName[name] = map[string]any{
				"name":        name,
				"source":      source,
				"description": descOut,
			}
			return
		}
		tr := triggers
		if tr == nil {
			tr = []string{}
		}
		byName[name] = map[string]any{
			"name":        name,
			"source":      source,
			"description": descOut,
			"triggers":    tr,
		}
	}
	for _, s := range builtinSkills() {
		add(s.Name, "builtin", s.Description, s.Triggers)
	}
	dir := mustSubdir(userSkillsDir)
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		body, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		meta := parseSkillMeta(string(body))
		add(name, "user", meta.Description, meta.Triggers)
	}
	out := make([]map[string]any, 0, len(order))
	sort.Strings(order)
	for _, name := range order {
		if row, ok := byName[name]; ok {
			out = append(out, row)
		}
	}
	return out
}

func clipRunes(s string, max int) string {
	if max <= 0 || s == "" {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func (k *Knowledge) GetSkill(name string) (string, error) {
	if !skillNameOK(name) {
		return "", wrapErr("[notfound]", "技能名非法")
	}
	user := filepath.Join(mustSubdir(userSkillsDir), name+".md")
	if b, err := os.ReadFile(user); err == nil {
		if int64(len(b)) > 64*1024 {
			return "", wrapErr("[denied]", "技能正文超过 64 KiB")
		}
		return string(b), nil
	}
	for _, s := range builtinSkills() {
		if s.Name == name {
			return s.Body, nil
		}
	}
	return "", wrapErr("[notfound]", "未找到技能 "+name)
}

// GetSkillDetail detail=outline|full；默认 outline
func (k *Knowledge) GetSkillDetail(name, detail string) (map[string]any, error) {
	body, err := k.GetSkill(name)
	if err != nil {
		return nil, err
	}
	detail = strings.ToLower(strings.TrimSpace(detail))
	if detail == "" {
		detail = "outline"
	}
	meta := parseSkillMeta(body)
	out := map[string]any{
		"name":        name,
		"detail":      detail,
		"description": meta.Description,
	}
	if detail == "full" {
		out["content"] = body
		out["bytes"] = len(body)
		return out, nil
	}
	if detail != "outline" {
		return nil, wrapErr("[denied]", "detail 仅支持 outline / full")
	}
	out["outline"] = skillOutline(body)
	out["hint"] = "需要完整步骤时再 get_skill(detail=full)；勿批量拉取多个技能全文"
	return out, nil
}

func skillOutline(body string) string {
	var b strings.Builder
	lines := strings.Split(body, "\n")
	inFM := false
	fmDone := false
	if strings.HasPrefix(strings.TrimSpace(body), "---") {
		inFM = true
	}
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if inFM {
			b.WriteString(line)
			b.WriteByte('\n')
			if i > 0 && trim == "---" {
				inFM = false
				fmDone = true
			}
			continue
		}
		if !fmDone && i == 0 {
			// no frontmatter
		}
		if strings.HasPrefix(trim, "#") {
			b.WriteString(trim)
			b.WriteByte('\n')
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return clipRunes(strings.TrimSpace(body), 400)
	}
	return out
}

// SaveUserSkill 写入用户技能（覆盖同名 .md）；不可覆盖内置名
func (k *Knowledge) SaveUserSkill(name, body string) error {
	name = strings.TrimSpace(name)
	if !skillNameOK(name) {
		return wrapErr("[denied]", "技能名非法（仅字母数字 ._-）")
	}
	if k.IsBuiltinSkill(name) {
		return wrapErr("[denied]", "不可覆盖内置技能 "+name+"；请换新名另存用户技能")
	}
	if int64(len(body)) > 64*1024 {
		return wrapErr("[denied]", "技能正文超过 64 KiB")
	}
	path := filepath.Join(mustSubdir(userSkillsDir), name+".md")
	return os.WriteFile(path, []byte(body), 0600)
}

// UserSkillExists 用户技能文件是否已存在
func (k *Knowledge) UserSkillExists(name string) bool {
	name = strings.TrimSpace(name)
	if !skillNameOK(name) {
		return false
	}
	_, err := os.Stat(filepath.Join(mustSubdir(userSkillsDir), name+".md"))
	return err == nil
}

// IsBuiltinSkill 是否为内置技能名
func (k *Knowledge) IsBuiltinSkill(name string) bool {
	name = strings.TrimSpace(name)
	for _, s := range builtinSkills() {
		if s.Name == name {
			return true
		}
	}
	return false
}

// DeleteUserSkill 删除用户技能
func (k *Knowledge) DeleteUserSkill(name string) error {
	name = strings.TrimSpace(name)
	if !skillNameOK(name) {
		return wrapErr("[denied]", "技能名非法")
	}
	if k.IsBuiltinSkill(name) {
		return wrapErr("[denied]", "不可删除内置技能 "+name)
	}
	path := filepath.Join(mustSubdir(userSkillsDir), name+".md")
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return wrapErr("[notfound]", "未找到用户技能 "+name)
		}
		return err
	}
	return os.Remove(path)
}

func (k *Knowledge) Evaluate(prompt string) []SkillHit {
	return k.EvaluateLimit(prompt, 5)
}

func (k *Knowledge) EvaluateLimit(prompt string, limit int) []SkillHit {
	if limit <= 0 {
		limit = 5
	}
	if limit > 10 {
		limit = 10
	}
	p := strings.ToLower(prompt)
	var hits []SkillHit
	add := func(name, source, desc string, triggers []string) {
		n := 0
		for _, t := range triggers {
			if t != "" && strings.Contains(p, strings.ToLower(t)) {
				n++
			}
		}
		if n == 0 {
			return
		}
		hits = append(hits, SkillHit{
			Name:        name,
			Source:      source,
			Description: clipRunes(desc, 100),
			Triggers:    triggers,
			HitCount:    n,
		})
	}
	for _, s := range builtinSkills() {
		add(s.Name, "builtin", s.Description, s.Triggers)
	}
	dir := mustSubdir(userSkillsDir)
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		body, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		meta := parseSkillMeta(string(body))
		add(name, "user", meta.Description, meta.Triggers)
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].HitCount != hits[j].HitCount {
			return hits[i].HitCount > hits[j].HitCount
		}
		return sourcePri(hits[i].Source) < sourcePri(hits[j].Source)
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func sourcePri(s string) int {
	switch s {
	case "user":
		return 0
	default:
		return 1
	}
}

type skillMeta struct {
	Description string
	Triggers    []string
}

func parseSkillMeta(body string) skillMeta {
	m := skillMeta{}
	if strings.HasPrefix(body, "---") {
		if i := strings.Index(body[3:], "---"); i >= 0 {
			fm := body[3 : 3+i]
			for _, line := range strings.Split(fm, "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "description:") {
					m.Description = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "description:")), `"'`)
				}
				if strings.HasPrefix(line, "triggers:") {
					raw := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "triggers:")), "[]")
					for _, p := range strings.Split(raw, ",") {
						p = strings.Trim(strings.TrimSpace(p), `"'`)
						if p != "" {
							m.Triggers = append(m.Triggers, p)
						}
					}
				}
			}
		}
	}
	if m.Description == "" {
		m.Description = firstLine(body)
	}
	return m
}
