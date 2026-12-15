package mcp

import (
	"context"
	"fmt"
	"strings"

	"TNexus/mcp/database"
	"TNexus/mcp/policy"
	"TNexus/mcp/proxysettings"
	"TNexus/mcp/servers"
	"TNexus/netproxy"
)

const maxImportBatch = 100

// ImportServerProxy 导入服务器时的可选代理配置（密码加密落盘，审计自动脱敏）。
type ImportServerProxy struct {
	Mode     string `json:"mode,omitempty" jsonschema:"可选：none（默认，直连）或 manual（手动代理）。"`
	Type     string `json:"type,omitempty" jsonschema:"可选：http（默认）或 socks。"`
	Host     string `json:"host,omitempty" jsonschema:"代理主机（mode 为 manual 时必填）。"`
	Port     int    `json:"port,omitempty" jsonschema:"代理端口 1～65535（mode 为 manual 时必填）。"`
	User     string `json:"user,omitempty" jsonschema:"可选：代理用户名。"`
	Password string `json:"password,omitempty" jsonschema:"可选：代理密码（加密落盘，审计与返回值绝不留明文）。"`
}

// ImportServerItem 单条待导入服务器。
// 安全护栏：不接受 aiPolicy / aiAllowlist / aiAllowSudo，避免 AI 自我提权。
type ImportServerItem struct {
	Alias                  string             `json:"alias" jsonschema:"必填：服务器唯一别名（如 prod-web-01）。"`
	Name                   string             `json:"name,omitempty" jsonschema:"可选：显示名称。"`
	Host                   string             `json:"host" jsonschema:"必填：主机 IP 或域名。"`
	Port                   int                `json:"port,omitempty" jsonschema:"可选：SSH 端口（默认 22，范围 1～65535）。"`
	User                   string             `json:"user" jsonschema:"必填：SSH 登录用户名。"`
	OS                     string             `json:"os,omitempty" jsonschema:"可选：系统类型提示（如 Linux / Windows）。"`
	KeyFile                string             `json:"key_file,omitempty" jsonschema:"可选：本机 SSH 私钥文件路径。"`
	Password               string             `json:"password,omitempty" jsonschema:"可选：SSH 密码（加密落盘，审计脱敏，永不回传）。"`
	KeyPassphrase          string             `json:"key_passphrase,omitempty" jsonschema:"可选：私钥口令（加密落盘，审计脱敏，永不回传）。"`
	PasswordFromVault      string             `json:"password_from_vault,omitempty" jsonschema:"可选：从凭据库引用密码（格式 vaultId 或 vaultId.field，AI 无需接触明文）。"`
	KeyPassphraseFromVault string             `json:"key_passphrase_from_vault,omitempty" jsonschema:"可选：从凭据库引用私钥口令（格式 vaultId 或 vaultId.field）。"`
	Tags                   []string           `json:"tags,omitempty" jsonschema:"可选：标签数组（如 [\"prod\", \"web\"]）。"`
	Proxy                  *ImportServerProxy `json:"proxy,omitempty" jsonschema:"可选：服务器级出站代理配置。"`
}

// ImportServersArgs import_servers 工具入参。
type ImportServersArgs struct {
	Servers    []ImportServerItem `json:"servers" jsonschema:"必填：待导入服务器数组（1～100 条）。"`
	OnConflict *string            `json:"on_conflict,omitempty" jsonschema:"可选：别名已存在时的策略：skip（默认，跳过不覆盖）/ overwrite（覆盖连接信息，强制保留原 AI 策略与 sudo 设置）/ error（遇冲突整批拒绝）。"`
	Intent     *string            `json:"intent,omitempty" jsonschema:"必填：一句话说明本次导入服务器的目的（用于人工审批展示）。"`
}

// ImportDatabaseItem 单条待导入数据库。
// 安全护栏：不接受 aiPolicy / aiAllowlist / aiPermissions / readOnly，避免 AI 自我提权。
type ImportDatabaseItem struct {
	Alias             string   `json:"alias" jsonschema:"必填：数据库唯一别名（如 orders-mysql）。"`
	Name              string   `json:"name,omitempty" jsonschema:"可选：显示名称。"`
	Engine            string   `json:"engine" jsonschema:"必填：引擎类型，支持 mysql / postgres / redis / sqlite。"`
	Host              string   `json:"host,omitempty" jsonschema:"主机 IP 或域名（mysql / postgres / redis 必填；sqlite 可空）。"`
	Port              int      `json:"port,omitempty" jsonschema:"可选：端口（留空按引擎默认：mysql 3306 / postgres 5432 / redis 6379）。"`
	User              string   `json:"user,omitempty" jsonschema:"用户名（mysql / postgres 必填；redis / sqlite 可空）。"`
	Password          string   `json:"password,omitempty" jsonschema:"可选：数据库密码（加密落盘，审计脱敏，永不回传）。"`
	PasswordFromVault string   `json:"password_from_vault,omitempty" jsonschema:"可选：从凭据库引用密码（格式 vaultId 或 vaultId.field，AI 无需接触明文）。"`
	Database          string   `json:"database,omitempty" jsonschema:"默认库名（mysql / postgres 可选；redis 可填库号；sqlite 必填本地文件路径）。"`
	SSLMode           string   `json:"ssl_mode,omitempty" jsonschema:"可选：PostgreSQL SSL 模式（disable / prefer / require）。"`
	Tags              []string `json:"tags,omitempty" jsonschema:"可选：标签数组。"`
}

// ImportDatabasesArgs import_databases 工具入参。
type ImportDatabasesArgs struct {
	Databases  []ImportDatabaseItem `json:"databases" jsonschema:"必填：待导入数据库数组（1～100 条）。"`
	OnConflict *string              `json:"on_conflict,omitempty" jsonschema:"可选：别名已存在时的策略：skip（默认，跳过不覆盖）/ overwrite（覆盖连接信息，强制保留原 AI 策略与 SQL/Redis 权限）/ error（遇冲突整批拒绝）。"`
	Intent     *string              `json:"intent,omitempty" jsonschema:"必填：一句话说明本次导入数据库的目的（用于人工审批展示）。"`
}

func (s *Service) registerImportTools() {
	addTool(s, "import_servers",
		"批量或单条导入服务器到 T-Nexus（参数：servers 数组 1～100 条，每条必填 alias/host/user，可选 port/name/os/key_file/password/key_passphrase/password_from_vault/key_passphrase_from_vault/tags/proxy；on_conflict=skip|overwrite|error；必填 intent）。改动型必须经人工审批；密码加密落盘且审计自动脱敏；不接受 aiPolicy/allowSudo（新建固定为 approval 且禁 sudo，覆盖强制保留原策略）。",
		nil, s.previewImportServers, s.handleImportServers)

	addTool(s, "import_databases",
		"批量或单条导入数据库到 T-Nexus（参数：databases 数组 1～100 条，每条必填 alias/engine，mysql/postgres 必填 host/user，redis 必填 host，sqlite 必填 database 文件路径，可选 port/name/password/password_from_vault/ssl_mode/tags；on_conflict=skip|overwrite|error；必填 intent）。改动型必须经人工审批；密码加密落盘且审计自动脱敏；不接受 aiPolicy/aiPermissions（新建固定为 approval 且无写权限，覆盖强制保留原策略与权限）。",
		nil, s.previewImportDatabases, s.handleImportDatabases)
}

func normalizeImportConflict(raw *string) (string, error) {
	mode := "skip"
	if raw != nil && strings.TrimSpace(*raw) != "" {
		mode = strings.ToLower(strings.TrimSpace(*raw))
	}
	switch mode {
	case "skip", "overwrite", "error":
		return mode, nil
	default:
		return "", wrapErr("[denied]", "on_conflict 仅支持 skip / overwrite / error")
	}
}

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// resolveVaultSecretRef 解析 "vaultId" 或 "vaultId.field" 为明文（仅在进程内加密落盘前短暂使用）。
func (s *Service) resolveVaultSecretRef(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", nil
	}
	if s.vault == nil {
		return "", wrapErr("[denied]", "凭据库未初始化，无法解析引用 "+ref)
	}
	id, field := ref, ""
	if i := strings.IndexByte(ref, '.'); i >= 0 {
		id = strings.TrimSpace(ref[:i])
		field = strings.TrimSpace(ref[i+1:])
	}
	if id == "" {
		return "", wrapErr("[denied]", "无效的凭据引用："+ref)
	}
	return s.vault.RevealField(id, field)
}

// validateImportArgs 在进入人工审批前执行结构、权限与冲突预校验，避免无效请求污染审批队列。
func (s *Service) validateImportArgs(ctx context.Context, tool string, params any) error {
	switch tool {
	case "import_servers":
		a, ok := params.(ImportServersArgs)
		if !ok {
			return nil
		}
		_, err := s.planImportServers(ctx, a, false)
		return err
	case "import_databases":
		a, ok := params.(ImportDatabasesArgs)
		if !ok {
			return nil
		}
		_, err := s.planImportDatabases(ctx, a, false)
		return err
	default:
		return nil
	}
}

type plannedServerImport struct {
	alias     string
	action    string // created | updated | skipped
	record    Server
	overwrite bool
}

type serverImportPlan struct {
	mode    string
	entries []plannedServerImport
}

func (s *Service) planImportServers(ctx context.Context, a ImportServersArgs, resolveSecrets bool) (serverImportPlan, error) {
	mode, err := normalizeImportConflict(a.OnConflict)
	if err != nil {
		return serverImportPlan{}, err
	}
	if len(a.Servers) == 0 {
		return serverImportPlan{}, wrapErr("[denied]", "servers 不能为空，请至少提供 1 台服务器")
	}
	if len(a.Servers) > maxImportBatch {
		return serverImportPlan{}, wrapErr("[denied]", fmt.Sprintf("单次最多导入 %d 台服务器（当前 %d 台）", maxImportBatch, len(a.Servers)))
	}

	existing := s.listServerRecords()
	byAlias := make(map[string]Server, len(existing))
	for _, srv := range existing {
		byAlias[srv.Alias] = srv
	}
	tok, hasTok := s.activeToken(ctx)

	seenBatch := make(map[string]bool, len(a.Servers))
	entries := make([]plannedServerImport, 0, len(a.Servers))

	for idx, it := range a.Servers {
		alias := strings.TrimSpace(it.Alias)
		if alias == "" {
			return serverImportPlan{}, wrapErr("[denied]", fmt.Sprintf("第 %d 台服务器缺少 alias", idx+1))
		}
		if seenBatch[alias] {
			return serverImportPlan{}, wrapErr("[denied]", "请求内存在重复服务器别名："+alias)
		}
		seenBatch[alias] = true

		host := strings.TrimSpace(it.Host)
		user := strings.TrimSpace(it.User)
		if host == "" || user == "" {
			return serverImportPlan{}, wrapErr("[denied]", fmt.Sprintf("服务器 %s 必须填写 host 与 user", alias))
		}
		port := it.Port
		if port < 0 || port > 65535 {
			return serverImportPlan{}, wrapErr("[denied]", fmt.Sprintf("服务器 %s 端口无效（需 1～65535）", alias))
		}
		if port == 0 {
			port = 22
		}

		var proxyCfg proxysettings.Settings
		if it.Proxy != nil {
			pmode := strings.ToLower(strings.TrimSpace(it.Proxy.Mode))
			if pmode == "" && (strings.TrimSpace(it.Proxy.Host) != "" || it.Proxy.Port > 0) {
				pmode = netproxy.ModeManual
			}
			if pmode != "" && pmode != netproxy.ModeNone && pmode != netproxy.ModeManual {
				return serverImportPlan{}, wrapErr("[denied]", fmt.Sprintf("服务器 %s 的 proxy.mode 仅支持 none / manual", alias))
			}
			if pmode == netproxy.ModeManual {
				ptype := strings.ToLower(strings.TrimSpace(it.Proxy.Type))
				if ptype == "" {
					ptype = netproxy.TypeHTTP
				}
				if ptype != netproxy.TypeHTTP && ptype != netproxy.TypeSOCKS {
					return serverImportPlan{}, wrapErr("[denied]", fmt.Sprintf("服务器 %s 的 proxy.type 仅支持 http / socks", alias))
				}
				if strings.TrimSpace(it.Proxy.Host) == "" || it.Proxy.Port <= 0 || it.Proxy.Port > 65535 {
					return serverImportPlan{}, wrapErr("[denied]", fmt.Sprintf("服务器 %s 启用手动代理时必须填写有效的 proxy.host 与 proxy.port", alias))
				}
				proxyCfg = proxysettings.Settings{
					Mode:     netproxy.ModeManual,
					Type:     ptype,
					Host:     strings.TrimSpace(it.Proxy.Host),
					Port:     it.Proxy.Port,
					User:     strings.TrimSpace(it.Proxy.User),
					Password: it.Proxy.Password,
				}
			} else if pmode == netproxy.ModeNone {
				proxyCfg = proxysettings.Settings{Mode: netproxy.ModeNone}
			}
		}

		prev, exists := byAlias[alias]
		if exists {
			if mode == "error" {
				return serverImportPlan{}, wrapErr("[denied]", "服务器别名已存在（on_conflict=error）："+alias)
			}
			if mode == "skip" {
				entries = append(entries, plannedServerImport{
					alias:  alias,
					action: "skipped",
					record: prev,
				})
				continue
			}
			// overwrite 模式下，受限 Token 不得覆盖自己不可见的既有服务器
			if hasTok && !tok.SeesServer(alias) {
				return serverImportPlan{}, wrapErr("[denied]", "当前 Token 不可见服务器 "+alias+"，禁止覆盖")
			}
		}

		password := it.Password
		if strings.TrimSpace(it.PasswordFromVault) != "" {
			if resolveSecrets {
				val, rerr := s.resolveVaultSecretRef(it.PasswordFromVault)
				if rerr != nil {
					return serverImportPlan{}, rerr
				}
				password = val
			} else if _, rerr := s.resolveVaultSecretRef(it.PasswordFromVault); rerr != nil {
				return serverImportPlan{}, rerr
			}
		}
		keyPass := it.KeyPassphrase
		if strings.TrimSpace(it.KeyPassphraseFromVault) != "" {
			if resolveSecrets {
				val, rerr := s.resolveVaultSecretRef(it.KeyPassphraseFromVault)
				if rerr != nil {
					return serverImportPlan{}, rerr
				}
				keyPass = val
			} else if _, rerr := s.resolveVaultSecretRef(it.KeyPassphraseFromVault); rerr != nil {
				return serverImportPlan{}, rerr
			}
		}

		rec := Server{
			Alias:         alias,
			Name:          strings.TrimSpace(it.Name),
			Host:          host,
			Port:          port,
			User:          user,
			OS:            strings.TrimSpace(it.OS),
			KeyFile:       strings.TrimSpace(it.KeyFile),
			Password:      password,
			KeyPassphrase: keyPass,
			Tags:          normalizeTags(it.Tags),
			Proxy:         proxyCfg,
			// 安全护栏：新建固定为 approval 且禁 sudo
			AIPolicy:    policy.Approval,
			AIAllowSudo: false,
		}
		action := "created"
		if exists {
			action = "updated"
			// 覆盖时强制保留既有 AI 策略、白名单与 sudo 授权，防止 AI 提权
			rec.AIPolicy = prev.AIPolicy
			rec.AIAllowlist = append([]string(nil), prev.AIAllowlist...)
			rec.AIAllowSudo = prev.AIAllowSudo
			if rec.Name == "" {
				rec.Name = prev.Name
			}
			if rec.KeyFile == "" {
				rec.KeyFile = prev.KeyFile
			}
		}
		entries = append(entries, plannedServerImport{
			alias:     alias,
			action:    action,
			record:    rec,
			overwrite: exists,
		})
	}
	return serverImportPlan{mode: mode, entries: entries}, nil
}

func (s *Service) handleImportServers(ctx context.Context, a ImportServersArgs) (any, error) {
	plan, err := s.planImportServers(ctx, a, true)
	if err != nil {
		return nil, err
	}
	list := s.listServerRecords()
	created, updated, skipped := 0, 0, 0
	var touched []string
	results := make([]map[string]any, 0, len(plan.entries))

	for _, entry := range plan.entries {
		if entry.action == "skipped" {
			skipped++
			pub := publicServer(entry.record)
			results = append(results, map[string]any{
				"alias":       pub.Alias,
				"action":      "skipped",
				"host":        pub.Host,
				"port":        pub.Port,
				"user":        pub.User,
				"hasPassword": pub.HasPassword,
				"aiPolicy":    normalizePolicy(pub.AIPolicy),
				"tags":        nonNilStrings(pub.Tags),
			})
			continue
		}
		sp, perr := servers.PrepareSave(entry.record, list)
		if perr != nil {
			return nil, perr
		}
		list = sp.List
		touched = append(touched, sp.Record.Alias)
		if entry.action == "created" {
			created++
		} else {
			updated++
		}
		pub := publicServer(sp.Record)
		results = append(results, map[string]any{
			"alias":       pub.Alias,
			"action":      entry.action,
			"host":        pub.Host,
			"port":        pub.Port,
			"user":        pub.User,
			"hasPassword": pub.HasPassword,
			"aiPolicy":    normalizePolicy(pub.AIPolicy),
			"tags":        nonNilStrings(pub.Tags),
		})
	}

	if created > 0 || updated > 0 {
		if err := s.writeServers(list); err != nil {
			return nil, err
		}
		for _, alias := range touched {
			s.dropOwnedSSH(alias)
		}
		if s.emit != nil {
			s.emit("servers:changed", map[string]any{"created": created, "updated": updated})
			s.emit("mcp:status-changed", s.GetStatus())
		}
	}

	return map[string]any{
		"ok":         true,
		"onConflict": plan.mode,
		"created":    created,
		"updated":    updated,
		"skipped":    skipped,
		"total":      len(results),
		"items":      results,
		"note":       "新建服务器默认 AI 策略为 approval 且关闭 sudo；如需调整策略档位或 sudo 权限请在 T-Nexus 界面修改。",
	}, nil
}

type plannedDatabaseImport struct {
	alias     string
	action    string // created | updated | skipped
	record    Database
	overwrite bool
}

type databaseImportPlan struct {
	mode    string
	entries []plannedDatabaseImport
}

func filterPermsForEngine(perms []string, engine string) []string {
	norm := database.NormalizePermissions(perms)
	isRedis := database.NormalizeEngine(engine) == "redis"
	var out []string
	for _, p := range norm {
		pIsRedis := strings.HasPrefix(p, "redis_")
		if isRedis == pIsRedis {
			out = append(out, p)
		}
	}
	return out
}

func (s *Service) planImportDatabases(ctx context.Context, a ImportDatabasesArgs, resolveSecrets bool) (databaseImportPlan, error) {
	mode, err := normalizeImportConflict(a.OnConflict)
	if err != nil {
		return databaseImportPlan{}, err
	}
	if len(a.Databases) == 0 {
		return databaseImportPlan{}, wrapErr("[denied]", "databases 不能为空，请至少提供 1 个数据库")
	}
	if len(a.Databases) > maxImportBatch {
		return databaseImportPlan{}, wrapErr("[denied]", fmt.Sprintf("单次最多导入 %d 个数据库（当前 %d 个）", maxImportBatch, len(a.Databases)))
	}

	existing := s.listDatabaseRecords()
	byLowerAlias := make(map[string]Database, len(existing))
	for _, db := range existing {
		byLowerAlias[strings.ToLower(db.Alias)] = db
	}
	tok, hasTok := s.activeToken(ctx)

	seenBatch := make(map[string]bool, len(a.Databases))
	entries := make([]plannedDatabaseImport, 0, len(a.Databases))

	for idx, it := range a.Databases {
		alias := strings.TrimSpace(it.Alias)
		if alias == "" {
			return databaseImportPlan{}, wrapErr("[denied]", fmt.Sprintf("第 %d 个数据库缺少 alias", idx+1))
		}
		lowerAlias := strings.ToLower(alias)
		if seenBatch[lowerAlias] {
			return databaseImportPlan{}, wrapErr("[denied]", "请求内存在重复数据库别名："+alias)
		}
		seenBatch[lowerAlias] = true

		eng := database.NormalizeEngine(it.Engine)
		switch eng {
		case "mysql", "postgres", "redis", "sqlite":
		default:
			return databaseImportPlan{}, wrapErr("[denied]", fmt.Sprintf("数据库 %s 的 engine 仅支持 mysql / postgres / redis / sqlite", alias))
		}
		host := strings.TrimSpace(it.Host)
		user := strings.TrimSpace(it.User)
		dbName := strings.TrimSpace(it.Database)
		switch eng {
		case "sqlite":
			if dbName == "" {
				dbName = host
			}
			if dbName == "" {
				return databaseImportPlan{}, wrapErr("[denied]", fmt.Sprintf("SQLite 数据库 %s 必须填写 database 文件路径", alias))
			}
			host = dbName
		case "redis":
			if host == "" {
				return databaseImportPlan{}, wrapErr("[denied]", fmt.Sprintf("Redis 数据库 %s 必须填写 host", alias))
			}
		default:
			if host == "" || user == "" {
				return databaseImportPlan{}, wrapErr("[denied]", fmt.Sprintf("数据库 %s 必须填写 host 与 user", alias))
			}
		}
		port := it.Port
		if port < 0 || port > 65535 {
			return databaseImportPlan{}, wrapErr("[denied]", fmt.Sprintf("数据库 %s 端口无效（需 1～65535）", alias))
		}
		if port == 0 {
			port = database.DefaultPort(eng)
		}

		prev, exists := byLowerAlias[lowerAlias]
		if exists {
			if mode == "error" {
				return databaseImportPlan{}, wrapErr("[denied]", "数据库别名已存在（on_conflict=error）："+prev.Alias)
			}
			if mode == "skip" {
				entries = append(entries, plannedDatabaseImport{
					alias:  prev.Alias,
					action: "skipped",
					record: prev,
				})
				continue
			}
			if hasTok && !tok.SeesDatabase(prev.Alias) {
				return databaseImportPlan{}, wrapErr("[denied]", "当前 Token 不可见数据库 "+prev.Alias+"，禁止覆盖")
			}
		}

		password := it.Password
		if strings.TrimSpace(it.PasswordFromVault) != "" {
			if resolveSecrets {
				val, rerr := s.resolveVaultSecretRef(it.PasswordFromVault)
				if rerr != nil {
					return databaseImportPlan{}, rerr
				}
				password = val
			} else if _, rerr := s.resolveVaultSecretRef(it.PasswordFromVault); rerr != nil {
				return databaseImportPlan{}, rerr
			}
		}

		targetAlias := alias
		if exists {
			// 数据库别名大小写不敏感匹配：覆盖时沿用原大小写，确保 PrepareSave 命中既有条目
			targetAlias = prev.Alias
		}
		rec := Database{
			Alias:    targetAlias,
			Name:     strings.TrimSpace(it.Name),
			Engine:   eng,
			Host:     host,
			Port:     port,
			User:     user,
			DBName:   dbName,
			SSLMode:  strings.TrimSpace(it.SSLMode),
			Password: password,
			Tags:     normalizeTags(it.Tags),
			// 安全护栏：新建固定为 approval 且无写权限（与界面新建一致，需人在界面授权）
			AIPolicy:      policy.Approval,
			AIPermissions: nil,
			ReadOnly:      true,
		}
		action := "created"
		if exists {
			action = "updated"
			// 覆盖时强制保留既有 AI 策略、白名单与按新引擎过滤后的权限，防止 AI 提权
			rec.AIPolicy = prev.AIPolicy
			rec.AIAllowlist = append([]string(nil), prev.AIAllowlist...)
			rec.AIPermissions = filterPermsForEngine(prev.AIPermissions, eng)
			rec.ReadOnly = !database.HasWritePermission(rec.AIPermissions)
			if rec.Name == "" {
				rec.Name = prev.Name
			}
			if len(rec.Tags) == 0 && len(prev.Tags) > 0 {
				rec.Tags = append([]string(nil), prev.Tags...)
			}
			if rec.SSLMode == "" && prev.SSLMode != "" && eng == database.NormalizeEngine(prev.Engine) {
				rec.SSLMode = prev.SSLMode
			}
		}
		entries = append(entries, plannedDatabaseImport{
			alias:     targetAlias,
			action:    action,
			record:    rec,
			overwrite: exists,
		})
	}
	return databaseImportPlan{mode: mode, entries: entries}, nil
}

func (s *Service) handleImportDatabases(ctx context.Context, a ImportDatabasesArgs) (any, error) {
	plan, err := s.planImportDatabases(ctx, a, true)
	if err != nil {
		return nil, err
	}
	list := s.listDatabaseRecords()
	created, updated, skipped := 0, 0, 0
	var touched []string
	results := make([]map[string]any, 0, len(plan.entries))

	for _, entry := range plan.entries {
		if entry.action == "skipped" {
			skipped++
			pub := publicDatabase(entry.record)
			results = append(results, map[string]any{
				"alias":       pub.Alias,
				"action":      "skipped",
				"engine":      pub.Engine,
				"host":        pub.Host,
				"port":        pub.Port,
				"user":        pub.User,
				"database":    pub.DBName,
				"hasPassword": pub.HasPassword,
				"aiPolicy":    normalizePolicy(pub.AIPolicy),
				"readOnly":    pub.ReadOnly,
				"tags":        nonNilStrings(pub.Tags),
			})
			continue
		}
		dp, perr := database.PrepareSave(entry.record, list)
		if perr != nil {
			return nil, perr
		}
		list = dp.List
		touched = append(touched, dp.Record.Alias)
		if entry.action == "created" {
			created++
		} else {
			updated++
		}
		pub := publicDatabase(dp.Record)
		results = append(results, map[string]any{
			"alias":       pub.Alias,
			"action":      entry.action,
			"engine":      pub.Engine,
			"host":        pub.Host,
			"port":        pub.Port,
			"user":        pub.User,
			"database":    pub.DBName,
			"hasPassword": pub.HasPassword,
			"aiPolicy":    normalizePolicy(pub.AIPolicy),
			"readOnly":    pub.ReadOnly,
			"tags":        nonNilStrings(pub.Tags),
		})
	}

	if created > 0 || updated > 0 {
		if err := s.writeDatabases(list); err != nil {
			return nil, err
		}
		for _, alias := range touched {
			s.dropOwnedDB(alias)
		}
		if s.emit != nil {
			s.emit("databases:changed", map[string]any{"created": created, "updated": updated})
			s.emit("mcp:status-changed", s.GetStatus())
		}
	}

	return map[string]any{
		"ok":         true,
		"onConflict": plan.mode,
		"created":    created,
		"updated":    updated,
		"skipped":    skipped,
		"total":      len(results),
		"items":      results,
		"note":       "新建数据库默认 AI 策略为 approval 且未勾选 SQL/Redis 权限；如需开放查询或写权限请在 T-Nexus 界面「数据库 → 权限」中开启。",
	}, nil
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func (s *Service) previewImportServers(a ImportServersArgs) string {
	mode := "skip"
	if a.OnConflict != nil && strings.TrimSpace(*a.OnConflict) != "" {
		mode = strings.ToLower(strings.TrimSpace(*a.OnConflict))
	}
	existing := map[string]bool{}
	for _, srv := range s.listServerRecords() {
		existing[srv.Alias] = true
	}
	nCreate, nUpdate, nSkip := 0, 0, 0
	const maxShow = 6
	shown := make([]string, 0, maxShow)
	for _, it := range a.Servers {
		alias := strings.TrimSpace(it.Alias)
		port := it.Port
		if port <= 0 {
			port = 22
		}
		tag := "新建"
		if existing[alias] {
			if mode == "overwrite" {
				nUpdate++
				tag = "覆盖"
			} else {
				nSkip++
				tag = "跳过"
			}
		} else {
			nCreate++
		}
		if len(shown) < maxShow {
			shown = append(shown, fmt.Sprintf("%s[%s] (%s@%s:%d)", alias, tag, strings.TrimSpace(it.User), strings.TrimSpace(it.Host), port))
		}
	}
	summary := fmt.Sprintf("导入 %d 台服务器（新建 %d / 覆盖 %d / 跳过 %d）：%s",
		len(a.Servers), nCreate, nUpdate, nSkip, strings.Join(shown, "、"))
	if len(a.Servers) > maxShow {
		summary += fmt.Sprintf(" 等共 %d 台", len(a.Servers))
	}
	return summary
}

func (s *Service) previewImportDatabases(a ImportDatabasesArgs) string {
	mode := "skip"
	if a.OnConflict != nil && strings.TrimSpace(*a.OnConflict) != "" {
		mode = strings.ToLower(strings.TrimSpace(*a.OnConflict))
	}
	existing := map[string]bool{}
	for _, db := range s.listDatabaseRecords() {
		existing[strings.ToLower(db.Alias)] = true
	}
	nCreate, nUpdate, nSkip := 0, 0, 0
	const maxShow = 6
	shown := make([]string, 0, maxShow)
	for _, it := range a.Databases {
		alias := strings.TrimSpace(it.Alias)
		eng := database.NormalizeEngine(it.Engine)
		port := it.Port
		if port <= 0 {
			port = database.DefaultPort(eng)
		}
		tag := "新建"
		if existing[strings.ToLower(alias)] {
			if mode == "overwrite" {
				nUpdate++
				tag = "覆盖"
			} else {
				nSkip++
				tag = "跳过"
			}
		} else {
			nCreate++
		}
		if len(shown) < maxShow {
			if eng == "sqlite" {
				target := strings.TrimSpace(it.Database)
				if target == "" {
					target = strings.TrimSpace(it.Host)
				}
				shown = append(shown, fmt.Sprintf("%s[%s] (sqlite %s)", alias, tag, target))
			} else {
				ep := fmt.Sprintf("%s:%d", strings.TrimSpace(it.Host), port)
				if dbn := strings.TrimSpace(it.Database); dbn != "" {
					ep += "/" + dbn
				}
				if u := strings.TrimSpace(it.User); u != "" {
					ep = u + "@" + ep
				}
				shown = append(shown, fmt.Sprintf("%s[%s] (%s %s)", alias, tag, eng, ep))
			}
		}
	}
	summary := fmt.Sprintf("导入 %d 个数据库（新建 %d / 覆盖 %d / 跳过 %d）：%s",
		len(a.Databases), nCreate, nUpdate, nSkip, strings.Join(shown, "、"))
	if len(a.Databases) > maxShow {
		summary += fmt.Sprintf(" 等共 %d 个", len(a.Databases))
	}
	return summary
}
