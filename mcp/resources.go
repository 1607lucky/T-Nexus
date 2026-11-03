package mcp

import (
	"context"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// skillCatalogURI 技能目录（固定资源）
	skillCatalogURI = "tnexus://skills"
	// skillURIBase 单个技能正文的 URI 前缀，配合 skillTemplateURI 使用
	skillURIBase     = "tnexus://skills/"
	skillTemplateURI = skillURIBase + "{name}"
)

// registerSkillResources 把技能库暴露成 MCP Resources。
//
// 客户端可在「资源」面板直接浏览技能目录、点开单个技能，不必先调 evaluate_skills；
// 与工具侧保持同一套循序披露：目录只给一句话描述，正文按需读取。
// 这里只读不写，也不进入审批闸门——读技能不改动任何远端状态。
func (s *Service) registerSkillResources() {
	s.mcp.AddResource(&mcpsdk.Resource{
		URI:         skillCatalogURI,
		Name:        "tnexus-skill-catalog",
		Title:       "T-Nexus 技能目录",
		Description: "全部可用技能（内置 + 已启用的用户技能）的名称与一句话说明。单个技能正文见 " + skillTemplateURI,
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		text := s.skillCatalogMarkdown()
		return &mcpsdk.ReadResourceResult{Contents: []*mcpsdk.ResourceContents{{
			URI:      uriOf(req, skillCatalogURI),
			MIMEType: "text/markdown",
			Text:     text,
		}}}, nil
	})

	s.mcp.AddResourceTemplate(&mcpsdk.ResourceTemplate{
		URITemplate: skillTemplateURI,
		Name:        "tnexus-skill",
		Title:       "T-Nexus 技能正文",
		Description: "单个技能的完整 markdown（含步骤与注意事项）。name 取自目录 " + skillCatalogURI,
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcpsdk.ReadResourceRequest) (*mcpsdk.ReadResourceResult, error) {
		uri := uriOf(req, "")
		name, ok := skillNameFromURI(uri)
		if !ok {
			return nil, wrapErr("[notfound]", "技能资源 URI 形如 "+skillURIBase+"<name>，收到: "+uri)
		}
		// 复用 get_skill 的同一套校验：停用的用户技能对 MCP 不可见
		detail, err := s.knowledge.GetSkillDetail(name, "full")
		if err != nil {
			return nil, err
		}
		body := ""
		if v, ok := detail["content"].(string); ok {
			body = v
		}
		if body == "" {
			return nil, wrapErr("[notfound]", "技能正文为空: "+name)
		}
		return &mcpsdk.ReadResourceResult{Contents: []*mcpsdk.ResourceContents{{
			URI:      uri,
			MIMEType: "text/markdown",
			Text:     body,
		}}}, nil
	})
}

// uriOf 取请求里的 URI，缺失时退回 fallback（目录资源被直接列举时可能没有 URI）。
func uriOf(req *mcpsdk.ReadResourceRequest, fallback string) string {
	if req != nil && req.Params != nil {
		if uri := strings.TrimSpace(req.Params.URI); uri != "" {
			return uri
		}
	}
	return fallback
}

// skillNameFromURI 从 tnexus://skills/<name> 里取出技能名，顺带做一次名字合法性校验。
func skillNameFromURI(uri string) (string, bool) {
	uri = strings.TrimSpace(uri)
	if !strings.HasPrefix(uri, skillURIBase) {
		return "", false
	}
	name := strings.TrimPrefix(uri, skillURIBase)
	if i := strings.IndexAny(name, "?#"); i >= 0 {
		name = name[:i]
	}
	name = strings.TrimSuffix(name, "/")
	// 只接受单段名字，避免 ../ 之类穿目录的写法混进来
	if name == "" || strings.ContainsAny(name, "/\\") {
		return "", false
	}
	if !skillNameOK(name) {
		return "", false
	}
	return name, true
}

// skillCatalogMarkdown 生成技能目录正文：按来源分组，便于人和模型快速扫一眼。
func (s *Service) skillCatalogMarkdown() string {
	list := s.knowledge.ListSkillsCatalog()
	var b strings.Builder
	b.WriteString("# T-Nexus 技能目录\n\n")
	fmt.Fprintf(&b, "共 %d 个可用技能。正文按需读取：`%s<name>`（等价于 `get_skill` 的 detail=full）。\n\n", len(list), skillURIBase)
	wrote := false
	for _, g := range []struct{ key, title string }{
		{"builtin", "内置技能"},
		{"user", "用户技能"},
	} {
		var lines []string
		for _, row := range list {
			if catalogString(row["source"]) != g.key {
				continue
			}
			name := catalogString(row["name"])
			desc := strings.TrimSpace(catalogString(row["description"]))
			if desc == "" {
				desc = "（无描述）"
			}
			lines = append(lines, "- `"+name+"` — "+desc)
		}
		if len(lines) == 0 {
			continue
		}
		b.WriteString("## " + g.title + "\n\n")
		b.WriteString(strings.Join(lines, "\n"))
		b.WriteString("\n\n")
		wrote = true
	}
	if !wrote {
		b.WriteString("（暂无可用技能）\n")
	}
	return b.String()
}

// catalogString 宽容读取目录行里的字符串字段（listSkills 用的是 map[string]any）。
func catalogString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case fmt.Stringer:
		return t.String()
	default:
		return ""
	}
}
