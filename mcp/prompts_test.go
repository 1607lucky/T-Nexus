package mcp

import (
	"context"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// 提示词要能在真实协议里被列出、拉取，且必填参数缺失时报错而不是返回半截正文
func TestPromptsOverProtocol(t *testing.T) {
	_, session := newTestService(t)
	ctx := context.Background()

	list, err := session.ListPrompts(ctx, nil)
	if err != nil {
		t.Fatalf("列出提示词失败: %v", err)
	}
	if len(list.Prompts) != len(promptDefs) {
		t.Fatalf("应返回 %d 条提示词，实际 %d", len(promptDefs), len(list.Prompts))
	}
	// 协议层不保证顺序，按集合比对名称，并确认标题/描述已带上
	seen := map[string]*mcpsdk.Prompt{}
	for _, p := range list.Prompts {
		seen[p.Name] = p
		if p.Title == "" || p.Description == "" {
			t.Fatalf("提示词缺少标题或描述: %+v", p)
		}
	}
	for _, d := range promptDefs {
		if seen[d.name] == nil {
			t.Fatalf("提示词 %s 未被列出", d.name)
		}
	}

	res, err := session.GetPrompt(ctx, &mcpsdk.GetPromptParams{
		Name:      "server-health-check",
		Arguments: map[string]string{"server": "web-prod", "focus": "nginx"},
	})
	if err != nil {
		t.Fatalf("拉取提示词失败: %v", err)
	}
	if len(res.Messages) != 1 {
		t.Fatalf("应返回 1 条消息，实际 %d", len(res.Messages))
	}
	text := res.Messages[0].Content.(*mcpsdk.TextContent).Text
	if !strings.Contains(text, "web-prod") || !strings.Contains(text, "nginx") {
		t.Fatalf("参数未替换进正文: %s", text)
	}
	if strings.Contains(text, "{{") {
		t.Fatalf("正文里还有未替换的占位符: %s", text)
	}

	// 缺必填参数：协议层要报错，不能拿空模板去跑
	if _, err := session.GetPrompt(ctx, &mcpsdk.GetPromptParams{Name: "safe-change"}); err == nil {
		t.Fatal("缺少 server/change 时应返回错误")
	}
	// 不存在的提示词同样报错
	if _, err := session.GetPrompt(ctx, &mcpsdk.GetPromptParams{Name: "no-such-prompt"}); err == nil {
		t.Fatal("未知提示词应返回错误")
	}
}

func TestRenderPromptFillsMissingArg(t *testing.T) {
	def := promptDef{
		name: "demo",
		args: []*mcpsdk.PromptArgument{{Name: "server"}, {Name: "focus"}},
		body: "对 {{server}} 巡检，重点 {{focus}}。",
	}
	got := renderPrompt(def, map[string]string{"server": "  web-1  "})
	if !strings.Contains(got, "对 web-1 巡检") {
		t.Fatalf("参数应去空白后填入: %s", got)
	}
	if !strings.Contains(got, "重点 未提供") {
		t.Fatalf("缺失参数应写成「未提供」: %s", got)
	}
}

func TestPromptCatalogCoversDefs(t *testing.T) {
	s := &Service{}
	cat := s.PromptCatalog()
	if len(cat) != len(promptDefs) {
		t.Fatalf("目录应有 %d 条，实际 %d", len(promptDefs), len(cat))
	}
	for i, d := range promptDefs {
		if cat[i].Name != d.name || len(cat[i].Arguments) != len(d.args) {
			t.Fatalf("第 %d 条目录与定义不一致: %+v", i, cat[i])
		}
	}
}
