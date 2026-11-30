package knowledge

import (
	"TNexus/mcp/storekit"
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// SkillImportResult 技能导入结果摘要
type SkillImportResult struct {
	Imported    []string `json:"imported"`
	Overwritten []string `json:"overwritten"`
	Skipped     []string `json:"skipped"`
	Failed      []string `json:"failed"`
}

type skillCandidate struct {
	Name string
	Body string
	From string
}

// ImportSkillsFromPath 从主流技能包导入：
// - .md / SKILL.md：单文件
// - 目录：skill-name/SKILL.md（Agent Skills / Cursor / Claude）或扁平 *.md
// - .zip：同上布局（claude.ai 上传形态）
func (k *Knowledge) ImportSkillsFromPath(path string, overwrite bool) (SkillImportResult, error) {
	res := SkillImportResult{
		Imported:    []string{},
		Overwritten: []string{},
		Skipped:     []string{},
		Failed:      []string{},
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return res, fmt.Errorf("未选择文件或目录")
	}
	st, err := os.Stat(path)
	if err != nil {
		return res, err
	}
	var cands []skillCandidate
	if st.IsDir() {
		cands, err = discoverSkillsFromDir(path)
	} else if strings.EqualFold(filepath.Ext(path), ".zip") {
		cands, err = discoverSkillsFromZip(path)
	} else {
		cands, err = discoverSkillsFromFile(path)
	}
	if err != nil {
		return res, err
	}
	if len(cands) == 0 {
		return res, fmt.Errorf("未识别到可导入的技能（需 .md / SKILL.md / zip）")
	}
	for _, c := range cands {
		name, body, nerr := NormalizeImportedSkill(c.Name, c.Body)
		if nerr != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", displayFrom(c), nerr))
			continue
		}
		if k.IsBuiltinSkill(name) {
			res.Skipped = append(res.Skipped, name+"（与内置同名，已跳过）")
			continue
		}
		exists := k.UserSkillExists(name)
		if exists && !overwrite {
			res.Skipped = append(res.Skipped, name+"（已存在，未覆盖）")
			continue
		}
		if err := k.SaveUserSkill(name, body); err != nil {
			res.Failed = append(res.Failed, name+": "+err.Error())
			continue
		}
		if exists {
			res.Overwritten = append(res.Overwritten, name)
		} else {
			res.Imported = append(res.Imported, name)
		}
	}
	return res, nil
}

func displayFrom(c skillCandidate) string {
	if c.From != "" {
		return c.From
	}
	if c.Name != "" {
		return c.Name
	}
	return "unknown"
}

// ExportUserSkillsZip 导出用户技能为 Agent Skills 布局 zip：<name>/SKILL.md
// names 为空则导出全部用户技能。不可导出内置技能。
func (k *Knowledge) ExportUserSkillsZip(destPath string, names []string) error {
	destPath = strings.TrimSpace(destPath)
	if destPath == "" {
		return fmt.Errorf("未指定导出路径")
	}
	list, err := k.resolveExportNames(names)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return fmt.Errorf("没有可导出的用户技能")
	}
	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()
	for _, name := range list {
		if k.IsBuiltinSkill(name) {
			return fmt.Errorf("内置技能不可导出：" + name)
		}
		if !k.UserSkillExists(name) {
			return fmt.Errorf("未找到用户技能 " + name)
		}
		body, err := k.GetSkill(name)
		if err != nil {
			return err
		}
		body = ensureExportFrontmatter(name, body)
		w, err := zw.Create(filepath.ToSlash(filepath.Join(name, "SKILL.md")))
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, body); err != nil {
			return err
		}
	}
	return nil
}

// ExportSkillMarkdown 导出单个用户技能为 .md 文件（内置不可导出）
func (k *Knowledge) ExportSkillMarkdown(destPath, name string) error {
	destPath = strings.TrimSpace(destPath)
	name = strings.TrimSpace(name)
	if destPath == "" || name == "" {
		return fmt.Errorf("参数无效")
	}
	if k.IsBuiltinSkill(name) {
		return fmt.Errorf("内置技能不可导出")
	}
	if !k.UserSkillExists(name) {
		return fmt.Errorf("未找到用户技能 " + name)
	}
	body, err := k.GetSkill(name)
	if err != nil {
		return err
	}
	body = ensureExportFrontmatter(name, body)
	return storekit.WriteFileAtomic(destPath, []byte(body), 0600)
}

func (k *Knowledge) resolveExportNames(names []string) ([]string, error) {
	if len(names) == 0 {
		dir := storekit.MustSubdir(UserSkillsDir)
		ents, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		var out []string
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			out = append(out, strings.TrimSuffix(e.Name(), ".md"))
		}
		return out, nil
	}
	var out []string
	seen := map[string]struct{}{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || !SkillNameOK(n) {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	return out, nil
}

func discoverSkillsFromFile(path string) ([]skillCandidate, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	base := filepath.Base(path)
	hint := strings.TrimSuffix(base, filepath.Ext(base))
	if strings.EqualFold(base, "SKILL.md") || strings.EqualFold(base, "skill.md") {
		hint = filepath.Base(filepath.Dir(path))
		if hint == "." || hint == "/" || hint == "" {
			hint = "imported-skill"
		}
	}
	return []skillCandidate{{Name: hint, Body: string(b), From: base}}, nil
}

func discoverSkillsFromDir(root string) ([]skillCandidate, error) {
	root = filepath.Clean(root)
	// 单技能目录：根下直接有 SKILL.md
	if body, ok := readSkillMD(root); ok {
		name := filepath.Base(root)
		return []skillCandidate{{Name: name, Body: body, From: filepath.Join(filepath.Base(root), "SKILL.md")}}, nil
	}
	var out []skillCandidate
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	hasSubSkill := false
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		sub := filepath.Join(root, e.Name())
		if body, ok := readSkillMD(sub); ok {
			hasSubSkill = true
			out = append(out, skillCandidate{Name: e.Name(), Body: body, From: filepath.Join(e.Name(), "SKILL.md")})
		}
	}
	// 扁平 *.md（非 SKILL.md）；若已有子目录技能则一并收录顶层 md
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".md") {
			continue
		}
		if strings.EqualFold(name, "SKILL.md") || strings.EqualFold(name, "skill.md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			continue
		}
		hint := strings.TrimSuffix(name, filepath.Ext(name))
		out = append(out, skillCandidate{Name: hint, Body: string(b), From: name})
	}
	if len(out) == 0 && !hasSubSkill {
		return nil, fmt.Errorf("目录中未找到 SKILL.md 或 .md 技能文件")
	}
	return out, nil
}

func discoverSkillsFromZip(zipPath string) ([]skillCandidate, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return discoverSkillsFromZipReader(&zr.Reader)
}

func discoverSkillsFromZipBytes(data []byte) ([]skillCandidate, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	return discoverSkillsFromZipReader(zr)
}

func discoverSkillsFromZipReader(zr *zip.Reader) ([]skillCandidate, error) {
	type entry struct {
		name string
		body []byte
	}
	files := map[string]entry{}
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		if strings.HasSuffix(name, "/") || f.FileInfo().IsDir() {
			continue
		}
		// 忽略隐藏/ macOS 垃圾
		base := filepath.Base(name)
		if strings.HasPrefix(base, ".") || strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(name), ".md") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(rc, 64*1024+1))
		_ = rc.Close()
		if err != nil {
			continue
		}
		if len(b) > 64*1024 {
			continue
		}
		files[name] = entry{name: name, body: b}
	}

	var out []skillCandidate
	seen := map[string]struct{}{}
	add := func(nameHint, from string, body []byte) {
		key := strings.ToLower(strings.TrimSpace(nameHint))
		if key == "" {
			return
		}
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, skillCandidate{Name: nameHint, Body: string(body), From: from})
	}

	// 优先 */SKILL.md
	for name, e := range files {
		base := filepath.Base(name)
		if !strings.EqualFold(base, "SKILL.md") && !strings.EqualFold(base, "skill.md") {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(name))
		hint := filepath.Base(dir)
		if hint == "." || hint == "/" || hint == "" {
			hint = "imported-skill"
		}
		add(hint, name, e.body)
	}
	// 顶层或其它扁平 .md
	for name, e := range files {
		base := filepath.Base(name)
		if strings.EqualFold(base, "SKILL.md") || strings.EqualFold(base, "skill.md") {
			continue
		}
		hint := strings.TrimSuffix(base, filepath.Ext(base))
		add(hint, name, e.body)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("zip 中未找到 SKILL.md 或 .md 技能文件")
	}
	return out, nil
}

// ImportSkillsFromBytes 从内存中的 .md / .zip 导入（供 URL 安装）
func (k *Knowledge) ImportSkillsFromBytes(data []byte, filename string, overwrite bool) (SkillImportResult, error) {
	res := SkillImportResult{
		Imported:    []string{},
		Overwritten: []string{},
		Skipped:     []string{},
		Failed:      []string{},
	}
	if len(data) == 0 {
		return res, fmt.Errorf("空内容")
	}
	filename = strings.TrimSpace(filename)
	lower := strings.ToLower(filename)
	var cands []skillCandidate
	var err error
	if strings.HasSuffix(lower, ".zip") {
		cands, err = discoverSkillsFromZipBytes(data)
	} else {
		hint := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
		if hint == "" || hint == "." {
			hint = "imported-skill"
		}
		cands = []skillCandidate{{Name: hint, Body: string(data), From: filename}}
	}
	if err != nil {
		return res, err
	}
	if len(cands) == 0 {
		return res, fmt.Errorf("未识别到可导入的技能")
	}
	for _, c := range cands {
		name, body, nerr := NormalizeImportedSkill(c.Name, c.Body)
		if nerr != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", displayFrom(c), nerr))
			continue
		}
		if k.IsBuiltinSkill(name) {
			res.Skipped = append(res.Skipped, name+"（与内置同名，已跳过）")
			continue
		}
		exists := k.UserSkillExists(name)
		if exists && !overwrite {
			res.Skipped = append(res.Skipped, name+"（已存在，未覆盖）")
			continue
		}
		if err := k.SaveUserSkill(name, body); err != nil {
			res.Failed = append(res.Failed, name+": "+err.Error())
			continue
		}
		if exists {
			res.Overwritten = append(res.Overwritten, name)
		} else {
			res.Imported = append(res.Imported, name)
		}
	}
	return res, nil
}

func readSkillMD(dir string) (string, bool) {
	for _, n := range []string{"SKILL.md", "skill.md"} {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err == nil {
			return string(b), true
		}
	}
	return "", false
}

func NormalizeImportedSkill(nameHint, body string) (string, string, error) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if int64(len(body)) > 64*1024 {
		return "", "", fmt.Errorf("正文超过 64 KiB")
	}
	fmName, fmDesc, fmTriggers, restBody, hasFM := splitSkillFrontmatter(body)
	name := sanitizeSkillName(fmName)
	if name == "" {
		name = sanitizeSkillName(nameHint)
	}
	if name == "" {
		return "", "", fmt.Errorf("无法推断技能名")
	}
	if !SkillNameOK(name) {
		return "", "", fmt.Errorf("技能名非法：" + name)
	}
	desc := strings.TrimSpace(fmDesc)
	if desc == "" {
		desc = firstMeaningfulLine(restBody)
	}
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: ")
	b.WriteString(name)
	b.WriteByte('\n')
	b.WriteString("enabled: true\n")
	if desc != "" {
		b.WriteString("description: ")
		b.WriteString(yamlSingleLine(desc))
		b.WriteByte('\n')
	}
	if len(fmTriggers) > 0 {
		b.WriteString("triggers: [")
		for i, t := range fmTriggers {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(t)
		}
		b.WriteString("]\n")
	} else if !hasFM {
		// 无 frontmatter 的纯 md：从描述抽几个词作弱触发
	}
	b.WriteString("---\n\n")
	b.WriteString(strings.TrimSpace(restBody))
	b.WriteByte('\n')
	out := b.String()
	if int64(len(out)) > 64*1024 {
		return "", "", fmt.Errorf("正文超过 64 KiB")
	}
	return name, out, nil
}

func ensureExportFrontmatter(name, body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	fmName, fmDesc, fmTriggers, restBody, hasFM := splitSkillFrontmatter(body)
	_ = fmName
	if !hasFM {
		desc := firstMeaningfulLine(body)
		var b strings.Builder
		b.WriteString("---\nname: ")
		b.WriteString(name)
		b.WriteByte('\n')
		if desc != "" {
			b.WriteString("description: ")
			b.WriteString(yamlSingleLine(desc))
			b.WriteByte('\n')
		}
		b.WriteString("---\n\n")
		b.WriteString(strings.TrimSpace(body))
		b.WriteByte('\n')
		return b.String()
	}
	// 确保 name 字段存在，便于 Cursor / Claude 互导
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: ")
	b.WriteString(name)
	b.WriteByte('\n')
	if fmDesc != "" {
		b.WriteString("description: ")
		b.WriteString(yamlSingleLine(fmDesc))
		b.WriteByte('\n')
	}
	if len(fmTriggers) > 0 {
		b.WriteString("triggers: [")
		for i, t := range fmTriggers {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(t)
		}
		b.WriteString("]\n")
	}
	// 保留 enabled
	meta := parseSkillMeta(body)
	if !meta.Enabled {
		b.WriteString("enabled: false\n")
	}
	b.WriteString("---\n")
	if strings.TrimSpace(restBody) != "" {
		b.WriteByte('\n')
		b.WriteString(strings.TrimSpace(restBody))
		b.WriteByte('\n')
	}
	return b.String()
}

func splitSkillFrontmatter(body string) (name, desc string, triggers []string, rest string, ok bool) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	trim := strings.TrimSpace(body)
	if !strings.HasPrefix(trim, "---") {
		return "", "", nil, body, false
	}
	// 与文件开头对齐
	if !strings.HasPrefix(body, "---") {
		body = trim
	}
	restAll := body
	if strings.HasPrefix(body, "---\n") {
		restAll = body[4:]
	} else if strings.HasPrefix(body, "---") {
		restAll = strings.TrimPrefix(body, "---")
		restAll = strings.TrimPrefix(restAll, "\n")
	}
	end := strings.Index(restAll, "\n---")
	if end < 0 {
		return "", "", nil, body, false
	}
	fm := restAll[:end]
	after := restAll[end+4:] // skip \n---
	after = strings.TrimPrefix(after, "\n")

	inTriggers := false
	for _, line := range strings.Split(fm, "\n") {
		trimLine := strings.TrimSpace(line)
		if inTriggers {
			if strings.HasPrefix(trimLine, "- ") {
				v := strings.Trim(strings.TrimSpace(trimLine[2:]), `"'`)
				if v != "" {
					triggers = append(triggers, v)
				}
				continue
			}
			if trimLine == "" || strings.HasPrefix(trimLine, "#") {
				continue
			}
			inTriggers = false
		}
		lower := strings.ToLower(trimLine)
		switch {
		case strings.HasPrefix(lower, "name:"):
			name = strings.Trim(strings.TrimSpace(trimLine[len("name:"):]), `"'`)
		case strings.HasPrefix(lower, "description:"):
			desc = strings.Trim(strings.TrimSpace(trimLine[len("description:"):]), `"'`)
			if desc == ">" || desc == "|" || desc == ">-" || desc == "|-" {
				desc = ""
			}
		case strings.HasPrefix(lower, "triggers:"):
			raw := strings.TrimSpace(trimLine[len("triggers:"):])
			if raw == "" || raw == "|" || raw == ">" {
				inTriggers = true
				continue
			}
			raw = strings.Trim(raw, "[]")
			for _, p := range strings.Split(raw, ",") {
				p = strings.Trim(strings.TrimSpace(p), `"'`)
				if p != "" {
					triggers = append(triggers, p)
				}
			}
		}
	}
	// 多行 description：简单再扫一遍
	if desc == "" {
		lines := strings.Split(fm, "\n")
		for i, line := range lines {
			if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "description:") {
				continue
			}
			restDesc := strings.TrimSpace(line[strings.Index(line, ":")+1:])
			if restDesc != "" && restDesc != "|" && restDesc != ">" && restDesc != "|-" && restDesc != ">-" {
				desc = strings.Trim(restDesc, `"'`)
				break
			}
			var parts []string
			for j := i + 1; j < len(lines); j++ {
				l := lines[j]
				if len(l) > 0 && (l[0] == ' ' || l[0] == '\t') {
					parts = append(parts, strings.TrimSpace(l))
					continue
				}
				break
			}
			desc = strings.TrimSpace(strings.Join(parts, " "))
			break
		}
	}
	return name, desc, triggers, after, true
}

func sanitizeSkillName(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		ok := unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-'
		if ok {
			b.WriteRune(r)
			lastDash = r == '-'
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-.")
	if len(out) > 64 {
		out = out[:64]
		out = strings.Trim(out, "-.")
	}
	return out
}

func yamlSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, `:#'"[]{}`) {
		s = strings.ReplaceAll(s, `"`, `'`)
		return `"` + s + `"`
	}
	return s
}

func firstMeaningfulLine(body string) string {
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "---") {
			continue
		}
		t = strings.TrimLeft(t, "# ")
		if t != "" {
			return clipRunes(t, 120)
		}
	}
	return ""
}

// FormatSkillImportSummary 生成简短中文摘要
func FormatSkillImportSummary(r SkillImportResult) string {
	var parts []string
	if n := len(r.Imported); n > 0 {
		parts = append(parts, fmt.Sprintf("新增 %d", n))
	}
	if n := len(r.Overwritten); n > 0 {
		parts = append(parts, fmt.Sprintf("覆盖 %d", n))
	}
	if n := len(r.Skipped); n > 0 {
		parts = append(parts, fmt.Sprintf("跳过 %d", n))
	}
	if n := len(r.Failed); n > 0 {
		parts = append(parts, fmt.Sprintf("失败 %d", n))
	}
	if len(parts) == 0 {
		return "无变更"
	}
	var buf bytes.Buffer
	buf.WriteString(strings.Join(parts, "，"))
	if len(r.Failed) > 0 {
		buf.WriteString("。失败：")
		buf.WriteString(strings.Join(r.Failed, "; "))
	} else if len(r.Skipped) > 0 && len(r.Imported)+len(r.Overwritten) == 0 {
		buf.WriteString("（")
		buf.WriteString(strings.Join(r.Skipped, "; "))
		buf.WriteString("）")
	}
	return buf.String()
}
