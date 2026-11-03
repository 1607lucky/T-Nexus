package mcp

import (
	"context"
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

// 写入测试用的清单文件（与真实存储同格式）
func writeListFile(t *testing.T, name string, v any) {
	t.Helper()
	root, err := homeDir()
	if err != nil {
		t.Fatalf("定位配置目录失败: %v", err)
	}
	b, err := yaml.Marshal(v)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	if err := os.WriteFile(join(root, name), b, 0o600); err != nil {
		t.Fatalf("写入 %s 失败: %v", name, err)
	}
}

func TestListServersFilterAndPaging(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := &Service{}
	writeListFile(t, serversFile, serversFileData{Servers: []Server{
		{Alias: "web-prod", Host: "10.0.0.1", User: "root", AIPolicy: PolicyApproval, Tags: []string{"prod", "web"}},
		{Alias: "web-dev", Host: "10.0.0.2", User: "deploy", AIPolicy: PolicyReadonly, Tags: []string{"dev", "web"}},
		{Alias: "db-prod", Host: "10.0.0.3", User: "root", AIPolicy: PolicyTrusted, Tags: []string{"prod", "db"}},
		{Alias: "hidden", Host: "10.0.0.4", AIPolicy: PolicyDisabled},
	}})

	call := func(a ListServersArgs) map[string]any {
		t.Helper()
		res, err := s.listServers(context.Background(), a)
		if err != nil {
			t.Fatalf("listServers 失败: %v", err)
		}
		return res.(map[string]any)
	}
	aliases := func(m map[string]any) []string {
		t.Helper()
		out := []string{}
		for _, it := range m["items"].([]map[string]any) {
			out = append(out, it["alias"].(string))
		}
		return out
	}

	// 无参数：策略禁用的机器不可见，其余全量返回
	all := call(ListServersArgs{})
	if all["total"] != 3 || all["hasMore"] != false {
		t.Fatalf("无参数应返回 3 条且无更多: %v", all)
	}
	if got := aliases(all); len(got) != 3 || got[0] != "web-prod" {
		t.Fatalf("顺序应与登记顺序一致: %v", got)
	}

	// 关键字：单词命中
	web := call(ListServersArgs{Query: strp("web")})
	if web["total"] != 2 {
		t.Fatalf("query=web 应命中 2 条: %v", aliases(web))
	}
	// 关键字：空格分词需要同时命中
	combo := call(ListServersArgs{Query: strp("web prod")})
	if combo["total"] != 1 || aliases(combo)[0] != "web-prod" {
		t.Fatalf("query=web prod 应只命中 web-prod: %v", aliases(combo))
	}
	// 标签整值匹配：prod 不会命中 web-prod2 之类的子串
	if got := call(ListServersArgs{Tag: strp("PROD")})["total"]; got != 2 {
		t.Fatalf("tag=PROD 应命中 2 条，实际 %v", got)
	}
	// 策略过滤
	if got := call(ListServersArgs{Policy: strp(PolicyReadonly)})["total"]; got != 1 {
		t.Fatalf("policy=readonly 应命中 1 条，实际 %v", got)
	}
	// 分页：limit=1&offset=1 取中间一条
	page := call(ListServersArgs{Limit: intp(1), Offset: intp(1)})
	if page["total"] != 3 || page["returned"] != 1 || page["hasMore"] != true {
		t.Fatalf("分页元信息不对: %v", page)
	}
	if got := aliases(page); got[0] != "web-dev" {
		t.Fatalf("offset=1 应取到第二条: %v", got)
	}
	if page["hint"] == nil {
		t.Fatalf("还有剩余时应给出 hint: %v", page)
	}
	// limit 超上限被夹到 200
	if got := call(ListServersArgs{Limit: intp(999)})["limit"]; got != maxListLimit {
		t.Fatalf("limit 应被夹到 %d，实际 %v", maxListLimit, got)
	}
	// offset 超过总数：返回空页而不是越界
	over := call(ListServersArgs{Offset: intp(99)})
	if over["returned"] != 0 || len(over["items"].([]map[string]any)) != 0 {
		t.Fatalf("offset 越界应返回空页: %v", over)
	}
}

func TestListDatabasesFilterAndPaging(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := &Service{}
	writeListFile(t, databasesFile, databasesFileData{Databases: []Database{
		{Alias: "app-mysql", Engine: "mysql", Host: "10.0.0.1", DBName: "app", AIPolicy: PolicyApproval, Tags: []string{"prod"}},
		{Alias: "cache-redis", Engine: "redis", Host: "10.0.0.2", AIPolicy: PolicyReadonly, Tags: []string{"prod"}},
		{Alias: "local-sqlite", Engine: "sqlite3", Host: "", DBName: "/tmp/x.db", AIPolicy: PolicyTrusted},
		{Alias: "hidden-pg", Engine: "postgres", Host: "10.0.0.3", AIPolicy: PolicyDisabled},
	}})

	call := func(a ListDatabasesArgs) map[string]any {
		t.Helper()
		res, err := s.handleListDatabases(context.Background(), a)
		if err != nil {
			t.Fatalf("handleListDatabases 失败: %v", err)
		}
		return res.(map[string]any)
	}

	if got := call(ListDatabasesArgs{})["total"]; got != 3 {
		t.Fatalf("无参数应返回 3 条（禁用项不可见），实际 %v", got)
	}
	// 引擎归一化：sqlite3 应能被 sqlite 命中
	if got := call(ListDatabasesArgs{Engine: strp("sqlite")})["total"]; got != 1 {
		t.Fatalf("engine=sqlite 应命中 1 条，实际 %v", got)
	}
	if got := call(ListDatabasesArgs{Query: strp("app")})["total"]; got != 1 {
		t.Fatalf("query=app 应命中 1 条，实际 %v", got)
	}
	if got := call(ListDatabasesArgs{Tag: strp("prod")})["total"]; got != 2 {
		t.Fatalf("tag=prod 应命中 2 条，实际 %v", got)
	}
	if got := call(ListDatabasesArgs{Policy: strp(PolicyTrusted)})["total"]; got != 1 {
		t.Fatalf("policy=trusted 应命中 1 条，实际 %v", got)
	}
	all := call(ListDatabasesArgs{})
	for _, it := range all["items"].([]map[string]any) {
		if it["alias"] == "local-sqlite" {
			if it["readOnly"] != true {
				t.Fatalf("未授予写权限时应标记只读: %v", it)
			}
			return
		}
	}
	t.Fatalf("sqlite 数据库未出现在列表中: %v", all)
}

func strp(v string) *string { return &v }
func intp(v int) *int       { return &v }

func TestPageWindowDefaults(t *testing.T) {
	if l, o := pageWindow(nil, nil); l != defaultListLimit || o != 0 {
		t.Fatalf("默认窗口应为 %d/0，实际 %d/%d", defaultListLimit, l, o)
	}
	if l, o := pageWindow(intp(-5), intp(-1)); l != defaultListLimit || o != 0 {
		t.Fatalf("非法值应回退默认: %d/%d", l, o)
	}
	if l, _ := pageWindow(intp(maxListLimit+100), nil); l != maxListLimit {
		t.Fatalf("limit 应被夹到 %d，实际 %d", maxListLimit, l)
	}
}

func TestMatchKeywordsAndTags(t *testing.T) {
	if !matchKeywords("  ", "anything") {
		t.Fatal("空关键字应视为不过滤")
	}
	if !matchKeywords("WEB prod", "web-prod", "10.0.0.1") {
		t.Fatal("多关键字应全部命中才通过")
	}
	if matchKeywords("web staging", "web-prod") {
		t.Fatal("任一关键字不命中就应排除")
	}
	if !hasTag([]string{"Prod", "web"}, "prod") {
		t.Fatal("标签匹配应忽略大小写")
	}
	if hasTag([]string{"production"}, "prod") {
		t.Fatal("标签应按整值匹配，不做子串")
	}
}
