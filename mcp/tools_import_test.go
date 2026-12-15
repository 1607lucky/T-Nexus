package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"TNexus/mcp/database"
	"TNexus/mcp/policy"
	"TNexus/netproxy"
)

func callToolJSON(t *testing.T, session *mcpsdk.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcpsdk.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("CallTool(%s) 协议失败: %v", name, err)
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcpsdk.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String(), res.IsError
}

// TestImportServersOverProtocol 验证服务器批量导入全链路：审批、密码加密、审计脱敏、防提权默认值与事件触发
func TestImportServersOverProtocol(t *testing.T) {
	s, session := newTestService(t)

	var evMu sync.Mutex
	var events []string
	s.SetEmitter(func(event string, _ any) {
		evMu.Lock()
		events = append(events, event)
		evMu.Unlock()
	})

	// 1) 缺 intent 直接拒绝，且不进入审批队列
	txt, isErr := callToolJSON(t, session, "import_servers", map[string]any{
		"servers": []any{
			map[string]any{"alias": "web-1", "host": "10.0.0.1", "user": "root"},
		},
	})
	if !isErr || !strings.Contains(txt, "intent") {
		t.Fatalf("缺 intent 应被拒，实际 isErr=%v text=%s", isErr, txt)
	}
	if len(s.approvals.List()) != 0 {
		t.Fatalf("缺 intent 不应进入审批队列")
	}

	// 2) 非法参数在进入审批前被预校验拦截
	txt, isErr = callToolJSON(t, session, "import_servers", map[string]any{
		"intent": "导入无效配置",
		"servers": []any{
			map[string]any{"alias": "bad-1", "host": "", "user": "root"},
		},
	})
	if !isErr || !strings.Contains(txt, "host") {
		t.Fatalf("缺 host 应预校验失败，实际 isErr=%v text=%s", isErr, txt)
	}
	if len(s.approvals.List()) != 0 {
		t.Fatalf("非法参数不应进入审批队列")
	}

	// 3) 正常批量导入：捕获审批参数确认脱敏，随后批准
	const rawPass = "SuperSecretSSH!999"
	const rawKeyPass = "KeyPassPhrase!888"
	const rawProxyPass = "ProxyPass!777"

	var approvalParams, approvalPreview string
	doneApproval := make(chan struct{})
	go func() {
		defer close(doneApproval)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if list := s.approvals.List(); len(list) > 0 {
				approvalParams = list[0].ParamsJSON
				approvalPreview = list[0].Preview
				_ = s.ResolveApproval(list[0].ID, true, "批准导入")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	txt, isErr = callToolJSON(t, session, "import_servers", map[string]any{
		"intent": "批量导入两台测试服务器",
		"servers": []any{
			map[string]any{
				"alias":          "prod-web-01",
				"name":           "官网节点1",
				"host":           "10.10.0.1",
				"port":           2222,
				"user":           "ops",
				"os":             "Linux",
				"password":       rawPass,
				"key_file":       "/tmp/id_ed25519",
				"key_passphrase": rawKeyPass,
				"tags":           []string{"prod", "web", "prod"},
				"proxy": map[string]any{
					"mode":     "manual",
					"type":     "socks",
					"host":     "127.0.0.1",
					"port":     1080,
					"user":     "puser",
					"password": rawProxyPass,
				},
			},
			map[string]any{
				"alias": "prod-web-02",
				"host":  "10.10.0.2",
				"user":  "ubuntu",
			},
		},
	})
	<-doneApproval
	if isErr {
		t.Fatalf("导入失败: %s", txt)
	}

	// 审批单、返回值、审计记录均不得包含任何密码明文
	for _, secret := range []string{rawPass, rawKeyPass, rawProxyPass} {
		if strings.Contains(txt, secret) {
			t.Fatalf("工具返回值泄露敏感信息: %s", secret)
		}
		if strings.Contains(approvalParams, secret) {
			t.Fatalf("审批参数泄露敏感信息: %s", secret)
		}
		if strings.Contains(approvalPreview, secret) {
			t.Fatalf("审批预览泄露敏感信息: %s", secret)
		}
	}
	if !strings.Contains(approvalPreview, "prod-web-01") || !strings.Contains(approvalPreview, "prod-web-02") {
		t.Fatalf("审批预览应包含服务器别名，实际: %s", approvalPreview)
	}

	var resp struct {
		OK      bool `json:"ok"`
		Created int  `json:"created"`
		Updated int  `json:"updated"`
		Skipped int  `json:"skipped"`
		Total   int  `json:"total"`
	}
	if err := json.Unmarshal([]byte(txt), &resp); err != nil || !resp.OK || resp.Created != 2 || resp.Total != 2 {
		t.Fatalf("返回结果不符预期: %s", txt)
	}

	// 验证落盘密文、防提权默认值（approval + 禁 sudo）
	srv1, err := s.serverByAlias("prod-web-01")
	if err != nil {
		t.Fatalf("读取导入的服务器失败: %v", err)
	}
	if srv1.AIPolicy != policy.Approval || srv1.AIAllowSudo {
		t.Fatalf("新建服务器必须默认 approval 且禁 sudo，实际 policy=%s allowSudo=%v", srv1.AIPolicy, srv1.AIAllowSudo)
	}
	if len(srv1.Tags) != 2 {
		t.Fatalf("标签应去重为 2 个，实际: %v", srv1.Tags)
	}
	cred, err := srv1.ToCred()
	if err != nil {
		t.Fatalf("解密服务器凭据失败: %v", err)
	}
	if cred.Password != rawPass || cred.KeyPass != rawKeyPass {
		t.Fatalf("加密落盘后解密不匹配")
	}
	rtProxy := srv1.Proxy.ToRuntime()
	if rtProxy.Mode != netproxy.ModeManual || rtProxy.Type != netproxy.TypeSOCKS || rtProxy.Password != rawProxyPass {
		t.Fatalf("代理配置或代理密码解密不匹配: %+v", rtProxy)
	}

	// 验证审计记录脱敏与审计详情预览
	entries := s.QueryAudit(10)
	if len(entries) == 0 {
		t.Fatalf("未生成审计记录")
	}
	var foundAudit *AuditEntry
	for i := range entries {
		if entries[i].Tool == "import_servers" && entries[i].Decision == "approved" {
			foundAudit = &entries[i]
			break
		}
	}
	if foundAudit == nil {
		t.Fatalf("未找到已批准的 import_servers 审计记录")
	}
	for _, secret := range []string{rawPass, rawKeyPass, rawProxyPass} {
		if strings.Contains(foundAudit.Params, secret) || strings.Contains(foundAudit.Result, secret) {
			t.Fatalf("审计记录泄露敏感信息: %s", secret)
		}
	}
	prev := s.PreviewAuditEntry(foundAudit.Tool, foundAudit.Server, foundAudit.Params)
	if prev == nil || prev.Kind != "text" || !strings.Contains(prev.Text, "prod-web-01") {
		t.Fatalf("审计详情预览异常: %+v", prev)
	}

	// 验证发出了 servers:changed 事件
	evMu.Lock()
	evJoined := strings.Join(events, ",")
	evMu.Unlock()
	if !strings.Contains(evJoined, "servers:changed") {
		t.Fatalf("导入成功后应发出 servers:changed 事件，实际: %s", evJoined)
	}
}

// TestImportServersConflictAndNoPrivilegeEscalation 验证冲突策略（skip/error/overwrite）、防提权保留与 Vault 引用
func TestImportServersConflictAndNoPrivilegeEscalation(t *testing.T) {
	s, session := newTestService(t)

	// 预先存入一条高权限受保护服务器（由人配置为 readonly + allowlist 或 trusted + allowSudo）
	if err := s.SaveServer(Server{
		Alias:       "core-1",
		Host:        "10.0.1.1",
		Port:        22,
		User:        "admin",
		Password:    "OldServerPass!123",
		AIPolicy:    policy.Readonly,
		AIAllowSudo: false,
		Tags:        []string{"core"},
	}); err != nil {
		t.Fatalf("预设服务器失败: %v", err)
	}
	// 同时在 Vault 存入一条凭据，验证 password_from_vault
	vaultSaved, err := s.vault.Save(VaultItem{
		Kind:    "ssh",
		Label:   "导入测试密钥",
		Secrets: map[string]string{"password": "VaultSSHPassword!456"},
	})
	if err != nil {
		t.Fatalf("写入凭据库失败: %v", err)
	}

	// 1) on_conflict=error 时直接预校验拒绝（不进审批队列）
	txt, isErr := callToolJSON(t, session, "import_servers", map[string]any{
		"intent":      "冲突即报错测试",
		"on_conflict": "error",
		"servers": []any{
			map[string]any{"alias": "core-1", "host": "10.0.1.9", "user": "root"},
		},
	})
	if !isErr || !strings.Contains(txt, "core-1") {
		t.Fatalf("on_conflict=error 应拒绝冲突别名，实际 isErr=%v text=%s", isErr, txt)
	}
	if len(s.approvals.List()) != 0 {
		t.Fatalf("冲突拒绝不应进入审批队列")
	}

	// 2) 默认 skip：跳过既有 core-1，仅新建 vault-node
	approvePending(t, s)
	txt, isErr = callToolJSON(t, session, "import_servers", map[string]any{
		"intent": "跳过冲突并从凭据库导入新机",
		"servers": []any{
			map[string]any{"alias": "core-1", "host": "10.0.1.99", "user": "hacker"},
			map[string]any{
				"alias":               "vault-node",
				"host":                "10.0.2.1",
				"user":                "ops",
				"password_from_vault": vaultSaved.ID + ".password",
			},
		},
	})
	if isErr {
		t.Fatalf("skip 模式导入失败: %s", txt)
	}
	coreAfterSkip, _ := s.serverByAlias("core-1")
	if coreAfterSkip.Host != "10.0.1.1" || coreAfterSkip.User != "admin" {
		t.Fatalf("skip 模式不应修改已有服务器: %+v", coreAfterSkip)
	}
	vaultNode, err := s.serverByAlias("vault-node")
	if err != nil {
		t.Fatalf("vault-node 未落盘: %v", err)
	}
	vCred, err := vaultNode.ToCred()
	if err != nil || vCred.Password != "VaultSSHPassword!456" {
		t.Fatalf("password_from_vault 解析落盘失败: err=%v", err)
	}

	// 3) overwrite：更新 host/port，未传密码保留原密文，且强制保留原 AIPolicy=readonly（不能被改成 approval 或 trusted）
	approvePending(t, s)
	txt, isErr = callToolJSON(t, session, "import_servers", map[string]any{
		"intent":      "更新 core-1 的新 IP",
		"on_conflict": "overwrite",
		"servers": []any{
			map[string]any{
				"alias": "core-1",
				"host":  "10.0.1.200",
				"port":  2200,
				"user":  "admin",
			},
		},
	})
	if isErr {
		t.Fatalf("overwrite 导入失败: %s", txt)
	}
	coreAfterOverwrite, _ := s.serverByAlias("core-1")
	if coreAfterOverwrite.Host != "10.0.1.200" || coreAfterOverwrite.Port != 2200 {
		t.Fatalf("overwrite 未更新连接信息: %+v", coreAfterOverwrite)
	}
	if coreAfterOverwrite.AIPolicy != policy.Readonly {
		t.Fatalf("overwrite 必须保留原 AIPolicy=readonly，实际: %s", coreAfterOverwrite.AIPolicy)
	}
	coreCred, err := coreAfterOverwrite.ToCred()
	if err != nil || coreCred.Password != "OldServerPass!123" {
		t.Fatalf("overwrite 未传密码时必须保留原密文: err=%v", err)
	}

	// 4) 受限 Token 禁止覆盖其不可见的既有服务器
	restrictedCtx := context.WithValue(context.Background(), ctxKeyToken{}, Token{
		ID:      "tok-dev",
		Name:    "仅开发机",
		Servers: []string{"vault-node"},
	})
	overwriteMode := "overwrite"
	intentStr := "越权覆盖测试"
	err = s.validateImportArgs(restrictedCtx, "import_servers", ImportServersArgs{
		OnConflict: &overwriteMode,
		Intent:     &intentStr,
		Servers: []ImportServerItem{
			{Alias: "core-1", Host: "10.0.1.201", User: "admin"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "Token 不可见") {
		t.Fatalf("受限 Token 覆盖不可见服务器应被拒，实际 err=%v", err)
	}
}

// TestImportDatabasesOverProtocol 验证数据库批量导入（MySQL/Postgres/Redis/SQLite）、防提权、脱敏、Vault 引用与禁止审批记忆
func TestImportDatabasesOverProtocol(t *testing.T) {
	s, session := newTestService(t)

	// 打开审批限时记忆，验证 import_databases 绝不会被记忆放行
	st := s.GetSettings()
	st.ApprovalRememberMins = 15
	if err := s.UpdateSettings(st); err != nil {
		t.Fatalf("保存设置失败: %v", err)
	}

	var evMu sync.Mutex
	var events []string
	s.SetEmitter(func(event string, _ any) {
		evMu.Lock()
		events = append(events, event)
		evMu.Unlock()
	})

	vaultDB, err := s.vault.Save(VaultItem{
		Kind:    "mysql",
		Label:   "PG 口令",
		Secrets: map[string]string{"password": "VaultPGPassword!321"},
	})
	if err != nil {
		t.Fatalf("写入凭据库失败: %v", err)
	}

	const mysqlPass = "MySQLSecret!555"

	var approvalParams, approvalPreview string
	doneApproval := make(chan struct{})
	go func() {
		defer close(doneApproval)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if list := s.approvals.List(); len(list) > 0 {
				approvalParams = list[0].ParamsJSON
				approvalPreview = list[0].Preview
				_ = s.ResolveApproval(list[0].ID, true, "批准数据库导入")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	txt, isErr := callToolJSON(t, session, "import_databases", map[string]any{
		"intent": "导入四类引擎数据库",
		"databases": []any{
			map[string]any{
				"alias":    "orders-mysql",
				"engine":   "mysql",
				"host":     "10.0.5.1",
				"user":     "app",
				"password": mysqlPass,
				"database": "orders",
				"tags":     []string{"prod"},
			},
			map[string]any{
				"alias":               "analytics-pg",
				"engine":              "postgresql",
				"host":                "10.0.5.2",
				"user":                "bi",
				"password_from_vault": vaultDB.ID,
				"database":            "dw",
				"ssl_mode":            "require",
			},
			map[string]any{
				"alias":    "cache-redis",
				"engine":   "redis",
				"host":     "10.0.5.3",
				"database": "0",
			},
			map[string]any{
				"alias":    "local-sqlite",
				"engine":   "sqlite3",
				"database": "/tmp/demo.db",
			},
		},
	})
	<-doneApproval
	if isErr {
		t.Fatalf("导入数据库失败: %s", txt)
	}

	if strings.Contains(txt, mysqlPass) || strings.Contains(approvalParams, mysqlPass) || strings.Contains(approvalPreview, mysqlPass) {
		t.Fatalf("数据库密码明文泄露")
	}
	if !strings.Contains(approvalPreview, "orders-mysql") || !strings.Contains(approvalPreview, "local-sqlite") {
		t.Fatalf("审批预览不完整: %s", approvalPreview)
	}

	// 验证落盘与安全默认值
	my, err := s.databaseByAlias("orders-mysql")
	if err != nil {
		t.Fatalf("未找到 orders-mysql: %v", err)
	}
	if my.Port != 3306 || my.AIPolicy != policy.Approval || !my.ReadOnly || len(my.AIPermissions) != 0 {
		t.Fatalf("新建数据库安全默认值不符预期: %+v", my)
	}
	plainMy, err := s.decryptDBPassword(my)
	if err != nil || plainMy != mysqlPass {
		t.Fatalf("MySQL 密码解密失败: err=%v", err)
	}

	pg, err := s.databaseByAlias("analytics-pg")
	if err != nil {
		t.Fatalf("未找到 analytics-pg: %v", err)
	}
	if pg.Engine != "postgres" || pg.Port != 5432 || pg.SSLMode != "require" {
		t.Fatalf("Postgres 归一化字段异常: %+v", pg)
	}
	plainPG, err := s.decryptDBPassword(pg)
	if err != nil || plainPG != "VaultPGPassword!321" {
		t.Fatalf("Postgres password_from_vault 解密失败: err=%v", err)
	}

	// 人工把 orders-mysql 设为 readonly + select，随后 overwrite 覆盖主机，验证权限和密文都完整保留
	my.AIPolicy = policy.Readonly
	my.AIPermissions = []string{database.DBPermSelect}
	if err := s.SaveDatabase(my); err != nil {
		t.Fatalf("更新 orders-mysql 权限失败: %v", err)
	}

	// 发起第二次相同结构的导入：验证即便开启了 ApprovalRememberMins=15，依然必须重新走审批！
	sawSecondApproval := false
	doneSecond := make(chan struct{})
	go func() {
		defer close(doneSecond)
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if list := s.approvals.List(); len(list) > 0 {
				sawSecondApproval = true
				_ = s.ResolveApproval(list[0].ID, true, "二次审批放行")
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	txt, isErr = callToolJSON(t, session, "import_databases", map[string]any{
		"intent":      "迁移 orders-mysql 到新地址",
		"on_conflict": "overwrite",
		"databases": []any{
			map[string]any{
				"alias":    "ORDERS-MYSQL", // 大小写不敏感命中既有条目
				"engine":   "mysql",
				"host":     "10.0.5.99",
				"user":     "app",
				"database": "orders",
			},
		},
	})
	<-doneSecond
	if isErr {
		t.Fatalf("overwrite 数据库失败: %s", txt)
	}
	if !sawSecondApproval {
		t.Fatalf("import_databases 不应被限时审批记忆免问，必须再次走人工审批")
	}

	myUpdated, err := s.databaseByAlias("orders-mysql")
	if err != nil {
		t.Fatalf("读取更新后的 orders-mysql 失败: %v", err)
	}
	if myUpdated.Host != "10.0.5.99" {
		t.Fatalf("overwrite 未更新 host: %+v", myUpdated)
	}
	if myUpdated.AIPolicy != policy.Readonly || len(myUpdated.AIPermissions) != 1 || myUpdated.AIPermissions[0] != database.DBPermSelect {
		t.Fatalf("overwrite 必须保留原策略与权限，实际 policy=%s perms=%v", myUpdated.AIPolicy, myUpdated.AIPermissions)
	}
	plainAfter, err := s.decryptDBPassword(myUpdated)
	if err != nil || plainAfter != mysqlPass {
		t.Fatalf("overwrite 未传密码时必须保留原密文: err=%v", err)
	}

	// 验证受限 Token 禁止覆盖不可见数据库
	restrictedCtx := context.WithValue(context.Background(), ctxKeyToken{}, Token{
		ID:        "tok-bi",
		Name:      "仅分析库",
		Databases: []string{"analytics-pg"},
	})
	overwriteMode := "overwrite"
	intentStr := "越权覆盖库测试"
	err = s.validateImportArgs(restrictedCtx, "import_databases", ImportDatabasesArgs{
		OnConflict: &overwriteMode,
		Intent:     &intentStr,
		Databases: []ImportDatabaseItem{
			{Alias: "orders-mysql", Engine: "mysql", Host: "10.0.5.100", User: "app"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "Token 不可见") {
		t.Fatalf("受限 Token 覆盖不可见数据库应被拒，实际 err=%v", err)
	}

	// 验证审计预览与事件
	entries := s.QueryAudit(10)
	var foundDBAudit *AuditEntry
	for i := range entries {
		if entries[i].Tool == "import_databases" && entries[i].Decision == "approved" {
			foundDBAudit = &entries[i]
			break
		}
	}
	if foundDBAudit == nil {
		t.Fatalf("未找到已批准的 import_databases 审计记录")
	}
	prev := s.PreviewAuditEntry(foundDBAudit.Tool, foundDBAudit.Server, foundDBAudit.Params)
	if prev == nil || prev.Kind != "text" || !strings.Contains(prev.Text, "ORDERS-MYSQL") {
		t.Fatalf("数据库导入审计预览异常: %+v", prev)
	}
	evMu.Lock()
	evJoined := strings.Join(events, ",")
	evMu.Unlock()
	if !strings.Contains(evJoined, "databases:changed") {
		t.Fatalf("导入成功后应发出 databases:changed 事件，实际: %s", evJoined)
	}
}
