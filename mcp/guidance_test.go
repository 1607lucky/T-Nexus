package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 关闭自动同步，避免用例改写真实用户的 ~/.claude/CLAUDE.md；
// 需要验证自动同步的用例会自行打开并隔离 HOME。
func TestMain(m *testing.M) {
	guidanceAutoRefresh = false
	os.Exit(m.Run())
}

// setupGuidanceHome 把 HOME 指到临时目录，并预置一个已接入的 Claude Code 配置
func setupGuidanceHome(t *testing.T) (string, func()) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	cfg := `{"mcpServers":{"t-nexus":{"command":"x","args":["--mcp-stdio"]}}}`
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(cfg), 0o644); err != nil {
		t.Fatalf("写客户端配置失败: %v", err)
	}
	old := guidanceAutoRefresh
	return home, func() { guidanceAutoRefresh = old }
}

// 规则正文必须与资源无关：不能出现任何服务器/数据库别名或其拓扑信息
func TestGuidanceContainsNoResources(t *testing.T) {
	_, restore := setupGuidanceHome(t)
	defer restore()
	s := newService()
	if err := s.SaveServer(Server{Alias: "prod-web-01", Host: "10.9.8.7", AIPolicy: PolicyReadonly}); err != nil {
		t.Fatalf("保存服务器失败: %v", err)
	}
	if err := s.SaveDatabase(Database{
		Alias: "prod-mysql", Engine: "mysql", Host: "10.9.8.6", User: "root", AIPolicy: PolicyReadonly,
	}); err != nil {
		t.Fatalf("保存数据库失败: %v", err)
	}
	if _, err := s.WriteGuidance("claude-code"); err != nil {
		t.Fatalf("写规则失败: %v", err)
	}
	body, err := os.ReadFile(guidanceMustPath(t))
	if err != nil {
		t.Fatalf("读规则失败: %v", err)
	}
	for _, leak := range []string{"prod-web-01", "prod-mysql", "10.9.8.7", "当前可见服务器别名", "当前可见数据库别名"} {
		if strings.Contains(string(body), leak) {
			t.Fatalf("规则里不应出现资源信息 %q:\n%s", leak, body)
		}
	}
	// 但要明确要求 AI 现查资源
	if !strings.Contains(string(body), "list_servers") || !strings.Contains(string(body), "list_databases") {
		t.Fatalf("规则应要求 AI 现查资源清单:\n%s", body)
	}
}

// 资源增删不会让规则过时（规则本身不含资源）
func TestGuidanceNotStaleAfterServerChange(t *testing.T) {
	_, restore := setupGuidanceHome(t)
	defer restore()
	s := newService()
	if _, err := s.WriteGuidance("claude-code"); err != nil {
		t.Fatalf("写规则失败: %v", err)
	}
	if st := s.guidanceStatus("claude-code"); !st.OK || st.Stale {
		t.Fatalf("刚写入的规则不应过时: %+v", st)
	}
	if err := s.SaveServer(Server{Alias: "web-1", Host: "1.1.1.1", AIPolicy: PolicyReadonly}); err != nil {
		t.Fatalf("保存服务器失败: %v", err)
	}
	if st := s.guidanceStatus("claude-code"); st.Stale {
		t.Fatalf("资源变化不应影响规则状态: %+v", st)
	}
}

// 区块内部被改动（或模板升级）后必须判定过时，启动同步能修回去；
// 区块外的手写内容不受影响
func TestGuidanceStaleAfterManualEdit(t *testing.T) {
	setupGuidanceHome(t)
	s := newService()
	path := guidanceMustPath(t)
	// 插在区块内部：替换掉第一行正文
	edited := strings.Replace(guidanceBody(), "# T-Nexus MCP 操作规则", "# 我自己改过的标题", 1)
	edited = "# 区块外的手写内容\n\n" + edited
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
	if st := s.guidanceStatus("claude-code"); !st.Stale {
		t.Fatalf("区块内容被改动应判定过时: %+v", st)
	}
	guidanceAutoRefresh = true
	s.refreshGuidance()
	if st := s.guidanceStatus("claude-code"); !st.OK {
		t.Fatalf("自动同步后应恢复一致: %+v", st)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读规则失败: %v", err)
	}
	if strings.Contains(string(body), "我自己改过的标题") {
		t.Fatalf("标记区块内的手写内容会被覆盖（区块归 T-Nexus 管理）:\n%s", body)
	}
	if !strings.Contains(string(body), "区块外的手写内容") {
		t.Fatalf("区块外的手写内容必须保留:\n%s", body)
	}
}

// 重写规则只替换标记区间，区块外的用户内容必须原样保留
func TestGuidanceKeepsUserContent(t *testing.T) {
	setupGuidanceHome(t)
	s := newService()
	path := guidanceMustPath(t)
	userHead := "# 我的个人规则\n\n- 回复用中文\n"
	userTail := "\n## 其它\n- 别删我\n"
	if err := os.WriteFile(path, []byte(userHead+userTail), 0o644); err != nil {
		t.Fatalf("写初始文件失败: %v", err)
	}
	if _, err := s.WriteGuidance("claude-code"); err != nil {
		t.Fatalf("写规则失败: %v", err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读规则失败: %v", err)
	}
	if !strings.Contains(string(first), "我的个人规则") || !strings.Contains(string(first), "别删我") ||
		!strings.Contains(string(first), guidanceBegin) || !strings.Contains(string(first), guidanceEnd) {
		t.Fatalf("用户内容或标记块丢失:\n%s", first)
	}
	// 再写一次：不应出现重复区块，内容不变时也不应改动文件
	if _, err := s.WriteGuidance("claude-code"); err != nil {
		t.Fatalf("二次写规则失败: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读规则失败: %v", err)
	}
	if strings.Count(string(second), guidanceBegin) != 1 {
		t.Fatalf("规则块重复:\n%s", second)
	}
	if string(first) != string(second) {
		t.Fatalf("内容未变化时不应改文件")
	}
}

// 归一化只忽略空白差异，正文改动必须算过时
func TestNormalizeGuidanceIgnoresWhitespaceOnly(t *testing.T) {
	a := guidanceBegin + "\n- a  \n- b\n" + guidanceEnd
	b := guidanceBegin + "\r\n- a\r\n- b\r\n" + guidanceEnd + "\n\n"
	if normalizeGuidance(a) != normalizeGuidance(b) {
		t.Fatal("行尾空格与换行风格不应算作内容差异")
	}
	c := guidanceBegin + "\n- a\n- c\n" + guidanceEnd
	if normalizeGuidance(a) == normalizeGuidance(c) {
		t.Fatal("正文改动必须被识别为差异")
	}
	if _, ok := extractGuidanceBlock("没有标记的文本"); ok {
		t.Fatal("无标记时不应返回区块")
	}
}

func guidanceMustPath(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("取 HOME 失败: %v", err)
	}
	return filepath.Join(home, ".claude", "CLAUDE.md")
}
