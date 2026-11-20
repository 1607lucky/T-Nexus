package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

var toolDescriptions = map[string]string{}

func toolDescription(name string) string {
	return toolDescriptions[name]
}

// lenientInputSchema 由 Go 结构体推断入参 schema，但放开两处严格校验：
//  1. 去掉 additionalProperties=false：允许客户端多传字段（旧版客户端缓存了旧
//     schema 时会带已下线的字段），多出来的字段在解码时被忽略，不再直接拒绝；
//  2. 去掉 required：缺字段时不让 SDK 抛出协议级 -32602/-32603，交给工具自己返回
//     可读的中文错误。
//
// schema 本身仍然描述类型与字段说明，对 AI 客户端依旧有指导作用。
func lenientInputSchema[In any]() *jsonschema.Schema {
	rt := reflect.TypeFor[In]()
	if rt.Kind() == reflect.Pointer {
		rt = rt.Elem()
	}
	schema, err := jsonschema.ForType(rt, &jsonschema.ForOptions{})
	if err != nil {
		panic(fmt.Errorf("推断 %s 入参 schema 失败: %w", rt, err))
	}
	relaxSchema(schema)
	return schema
}

// relaxSchema 递归去掉「多余字段即报错」与「必填」两类限制。
func relaxSchema(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	s.Required = nil
	// additionalProperties=false 在 jsonschema-go 里表现为 {not:{}}，置空即「允许任意多余字段」
	s.AdditionalProperties = nil
	for _, p := range s.Properties {
		relaxSchema(p)
	}
	relaxSchema(s.Items)
	for _, sub := range s.ItemsArray {
		relaxSchema(sub)
	}
	for _, sub := range s.PrefixItems {
		relaxSchema(sub)
	}
	for _, sub := range s.AnyOf {
		relaxSchema(sub)
	}
	for _, sub := range s.AllOf {
		relaxSchema(sub)
	}
	for _, sub := range s.OneOf {
		relaxSchema(sub)
	}
	relaxSchema(s.Not)
}

// decodeArgs 解析入参；失败时返回中文可读错误，避免客户端只看到协议层内部错误。
func decodeArgs[In any](raw json.RawMessage, in *In) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, in); err != nil {
		return fmt.Errorf("入参格式不正确（请对照工具参数的 JSON 类型提交）：%v", err)
	}
	return nil
}

func addTool[In any](s *Service, name, desc string, serverOf func(In) string, previewOf func(In) string, h func(context.Context, In) (any, error)) {
	toolDescriptions[name] = desc
	// 用底层 AddTool 而不是泛型 AddTool：泛型版本会在进 handler 前用 schema 严格校验入参，
	// 不通过就直接返回 JSON-RPC 协议错误（客户端只看到 -32602/-32603 内部错误，无法修正）。
	s.mcp.AddTool(&mcpsdk.Tool{Name: name, Description: desc, InputSchema: lenientInputSchema[In](), Annotations: toolAnnotations(name)},
		func(ctx context.Context, req *mcpsdk.CallToolRequest) (*mcpsdk.CallToolResult, error) {
			in, res := decodeToolArgs[In](req)
			if res != nil {
				return res, nil
			}
			// 客户端带了 progressToken 才建上报器，否则各上报点全是空操作
			ctx = withProgress(ctx, newProgressReporter(req))
			return runTool(s, ctx, name, in, serverOf, previewOf, h)
		})
}

// decodeToolArgs 解析请求参数；参数不可解析时返回可直接回给客户端的错误结果。
func decodeToolArgs[In any](req *mcpsdk.CallToolRequest) (In, *mcpsdk.CallToolResult) {
	var in In
	var raw json.RawMessage
	if req != nil && req.Params != nil {
		raw = req.Params.Arguments
	}
	if err := decodeArgs[In](raw, &in); err != nil {
		res, _ := toolErrRes(err)
		return in, res
	}
	return in, nil
}

// runTool 执行 gate → 业务 handler → 审计；内部 panic 也转成可读错误，不再冒出协议级内部错误。
func runTool[In any](s *Service, ctx context.Context, name string, in In, serverOf func(In) string, previewOf func(In) string, h func(context.Context, In) (any, error)) (res *mcpsdk.CallToolResult, err error) {
	ctx, _ = withSensCollect(ctx)
	// 长任务兜底心跳：超过 2 秒还没返回就周期性推进度，客户端不至于空转
	defer startProgressHeartbeat(ctx)()
	start := time.Now()
	server := ""
	preview := name
	if serverOf != nil {
		server = serverOf(in)
	}
	if previewOf != nil {
		preview = previewOf(in)
	}
	defer func() {
		if r := recover(); r != nil {
			e := fmt.Errorf("工具 %s 内部错误：%v", name, r)
			s.record(ctx, name, server, in, e.Error(), "error", "", start, e)
			res, err = toolErrRes(e)
		}
	}()
	// 调用计数：用于识别僵尸 Token 与用量观察（被拒绝的调用也计入）
	if tok, ok := s.activeToken(ctx); ok && tok.ID != "" {
		s.tokens.TouchUsed(tok.ID)
	}
	viaApproval, reason, err := s.gate(ctx, name, server, preview, in)
	if err != nil {
		s.record(ctx, name, server, in, err.Error(), classifyDecision(err.Error()), reason, start, err)
		return toolErrRes(err)
	}
	out, err := h(ctx, in)
	if err != nil {
		s.record(ctx, name, server, in, err.Error(), classifyDecision(err.Error()), reason, start, err)
		return toolErrRes(err)
	}
	text := ""
	if str, ok := out.(string); ok {
		text = str
	} else {
		text = mustJSON(out)
	}
	decision := "auto"
	if viaApproval {
		decision = "approved"
	}
	s.record(ctx, name, server, in, text, decision, reason, start, nil)
	if str, ok := out.(string); ok {
		return textOKRes(str)
	}
	return jsonOKRes(out)
}

func (s *Service) registerTools() {
	addTool(s, "nexus_ping",
		"探测 T-Nexus MCP 是否在线（元工具）。返回产品名、版本与当前时间。",
		nil, nil, func(ctx context.Context, _ EmptyArgs) (any, error) {
			return map[string]any{
				"ok":      true,
				"name":    "t-nexus",
				"version": appVersion(),
				"time":    time.Now().Format(time.RFC3339),
			}, nil
		})

	addTool(s, "list_servers",
		"列出 T-Nexus 中已配置的服务器（只返回别名/主机/端口/用户名/标签/AI 策略档位，绝不含任何凭据）。支持 query/tag/policy 过滤与 limit/offset 分页（默认 50 条，上限 200）；total 是命中总数，hasMore 为 true 时用 offset 翻页或收窄条件。所有需要 server 参数的工具，server 用这里返回的 alias。",
		nil, nil, func(ctx context.Context, a ListServersArgs) (any, error) {
			return s.listServers(ctx, a)
		})

	addTool(s, "evaluate_skills",
		"【循序披露·第1层】技能发现（唯一入口）。prompt 留空：返回全部技能短目录；填写任务：按触发词匹配，最多 limit 条（默认5）。均无正文。再 get_skill(outline→full)。",
		nil, nil, func(ctx context.Context, a EvaluateSkillsArgs) (any, error) {
			prompt := ""
			if a.Prompt != nil {
				prompt = strings.TrimSpace(*a.Prompt)
			}
			if prompt == "" {
				list := s.knowledge.ListSkillsCatalog()
				if list == nil {
					list = []map[string]any{}
				}
				return map[string]any{
					"mode":   "catalog",
					"skills": list,
					"hint":   "有任务时带 prompt 调用本工具做匹配；选 1～2 个后 get_skill(detail=outline)，必要时再 detail=full",
				}, nil
			}
			limit := 5
			if a.Limit != nil && *a.Limit > 0 {
				limit = int(*a.Limit)
			}
			hits := s.knowledge.EvaluateLimit(prompt, limit)
			if hits == nil {
				hits = []SkillHit{}
			}
			slim := make([]map[string]any, 0, len(hits))
			for _, h := range hits {
				slim = append(slim, map[string]any{
					"name":        h.Name,
					"source":      h.Source,
					"description": h.Description,
					"hitCount":    h.HitCount,
				})
			}
			return map[string]any{
				"mode":   "match",
				"skills": slim,
				"hint":   "选中后 get_skill(name, detail=outline)；确认相关再 detail=full",
			}, nil
		})

	addTool(s, "get_skill",
		"【循序披露·第2/3层】读取单个技能。detail 默认 outline（frontmatter+标题提纲）；确认需要后再 detail=full 拉全文。每次只拉一个，禁止批量 full。",
		nil, func(a GetSkillArgs) string { return a.Name },
		func(ctx context.Context, a GetSkillArgs) (any, error) {
			detail := "outline"
			if a.Detail != nil && strings.TrimSpace(*a.Detail) != "" {
				detail = *a.Detail
			}
			return s.knowledge.GetSkillDetail(a.Name, detail)
		})

	addTool(s, "save_skill",
		"新增或覆盖用户技能（写入 ~/.t-nexus/mcp/skills-user/<name>.md）。不可覆盖内置技能名；可改已有用户技能。改动型请填 intent。",
		nil, func(a SaveSkillArgs) string { return a.Name },
		func(ctx context.Context, a SaveSkillArgs) (any, error) {
			existed := s.knowledge.UserSkillExists(a.Name)
			if err := s.knowledge.SaveUserSkill(a.Name, a.Body); err != nil {
				return nil, err
			}
			action := "created"
			if existed {
				action = "updated"
			}
			return map[string]any{"name": a.Name, "source": "user", "action": action, "ok": true}, nil
		})

	addTool(s, "delete_skill",
		"删除用户技能（仅 skills-user；内置不可删）。改动型请填 intent。",
		nil, func(a DeleteSkillArgs) string { return a.Name },
		func(ctx context.Context, a DeleteSkillArgs) (any, error) {
			if err := s.knowledge.DeleteUserSkill(a.Name); err != nil {
				return nil, err
			}
			return map[string]any{"name": a.Name, "deleted": true}, nil
		})

	addTool(s, "system_info",
		"返回服务器的系统信息（内核 + 主机名 + uptime）。只读工具：readonly 及以上档位直接放行。",
		func(a ServerOnly) string { return a.Server }, nil, s.handleSystemInfo)

	addTool(s, "disk_usage",
		"查看服务器磁盘使用（df -hT）。可选 path。只读工具。",
		func(a DiskUsageArgs) string { return a.Server },
		func(a DiskUsageArgs) string {
			if a.Path != nil {
				return *a.Path
			}
			return ""
		}, s.handleDiskUsage)

	addTool(s, "port_check",
		"检查指定端口是否在监听。返回 stdout 非空 = 在监听。只读工具。",
		func(a PortCheckArgs) string { return a.Server }, nil, s.handlePortCheck)

	addTool(s, "service_status",
		"查看 systemd 服务状态（systemctl status）。只读工具。",
		func(a ServiceStatusArgs) string { return a.Server },
		func(a ServiceStatusArgs) string { return a.Service }, s.handleServiceStatus)

	addTool(s, "tail_log",
		"查看远端文件末尾若干行。lines 默认 200，最多 5000。只读工具。",
		func(a TailLogArgs) string { return a.Server },
		func(a TailLogArgs) string { return a.Path }, s.handleTailLog)

	addTool(s, "sftp_list",
		"列远端目录（SFTP）。只读工具。",
		func(a SftpListArgs) string { return a.Server },
		func(a SftpListArgs) string {
			if a.Path != nil {
				return *a.Path
			}
			return ""
		}, s.handleSftpList)

	addTool(s, "sftp_read",
		"读远端小文件（SFTP）。utf-8 直接返回；非 utf-8 为 base64。默认 256 KiB，最高 4 MiB。只读工具。",
		func(a SftpReadArgs) string { return a.Server },
		func(a SftpReadArgs) string { return a.Path }, s.handleSftpRead)

	addTool(s, "ssh_exec",
		"在指定服务器上执行一条 shell 命令。command 可含 {{vault:id}} 占位（本机替换，出口强制脱敏）。改动型请填 intent。",
		func(a SshExecArgs) string { return a.Server },
		func(a SshExecArgs) string { return a.Command },
		s.handleSSHExec)

	addTool(s, "ssh_exec_multi",
		"在多台服务器上并发执行同一条 shell 命令（1～50 台，并发上限 10）。每台按各自 AI 策略独立裁决；顶层只拦致命/危险黑名单。返回 {results, summary}。",
		func(a SshExecMultiArgs) string {
			if len(a.Servers) == 0 {
				return ""
			}
			return a.Servers[0]
		},
		func(a SshExecMultiArgs) string { return a.Command },
		s.handleSSHExecMulti)

	addTool(s, "ssh_exec_script",
		"在指定服务器上执行多行脚本（bash/sh/python3/python，默认 bash）。策略按原始脚本明文判定。",
		func(a SshExecScriptArgs) string { return a.Server },
		func(a SshExecScriptArgs) string { return a.Script },
		s.handleSSHExecScript)

	addTool(s, "sftp_write",
		"写（覆盖创建）远端小文本文件（SFTP）。content 可含 {{vault:id}} / {{vault:id.field}}。敏感路径黑名单任何档位都拦。",
		func(a SftpWriteArgs) string { return a.Server },
		func(a SftpWriteArgs) string { return a.Path }, s.handleSftpWrite)

	addTool(s, "sftp_upload",
		"把本机一个文件上传到远端。改动型：按服务器档位走策略 + 敏感路径黑名单。",
		func(a SftpUploadArgs) string { return a.Server },
		func(a SftpUploadArgs) string { return a.RemotePath }, s.handleSftpUpload)

	addTool(s, "list_installed_services",
		"列出已装服务凭据元数据（不含字段值）。必须传 server / id / label / kind 之一。",
		func(a ListInstalledArgs) string {
			if a.Server != nil {
				return *a.Server
			}
			return ""
		}, nil, s.handleListInstalledServices)

	addTool(s, "save_credential",
		"登记或更新服务凭据。传 vaultId 则更新已有条目（敏感字段可只改部分，未传的密文保留）；新建须提供敏感字段。优先 fieldsFromVault（AI 不见明文）；或 fields + secretFields。",
		func(a SaveCredentialArgs) string { return a.Server },
		func(a SaveCredentialArgs) string { return a.Kind + " " + a.Label }, s.handleSaveCredential)

	addTool(s, "delete_installed_service",
		"删除一条服务凭据登记（仅本机，不动远端）。",
		nil, func(a DeleteInstalledArgs) string { return a.VaultID },
		func(ctx context.Context, a DeleteInstalledArgs) (any, error) {
			if err := s.vault.Delete(a.VaultID); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true, "id": a.VaultID}, nil
		})

	addTool(s, "write_from_vault",
		"把服务凭据某一字段明文写入远端文件。AI 只传 vaultId/field/path，全程不见明文。",
		func(a WriteFromVaultArgs) string { return a.Server },
		func(a WriteFromVaultArgs) string { return a.Path + " ← " + a.VaultID },
		s.handleWriteFromVault)

	addTool(s, "install_with_secret",
		"进程内生成密钥并执行安装脚本（占位 {{字段名}}），AI 不见明文；结果入库并返回 vault_id。",
		func(a InstallWithSecretArgs) string { return a.Server },
		func(a InstallWithSecretArgs) string { return a.InstallScript },
		s.handleInstallWithSecret)

	addTool(s, "list_databases",
		"列出已登记数据库（别名/引擎/主机/只读标记/AI 策略，绝不含密码）。支持 query/tag/engine/policy 过滤与 limit/offset 分页（默认 50 条，上限 200）；total 是命中总数，hasMore 为 true 时用 offset 翻页或收窄条件。db 参数用这里返回的 alias。",
		nil, nil, s.handleListDatabases)

	addTool(s, "db_ping",
		"探测数据库连通性并返回版本摘要。只读工具。",
		func(a DbOnlyArgs) string { return a.DB }, nil, s.handleDbPing)

	addTool(s, "db_schemas",
		"列出 schema（MySQL 为 database 名）。只读工具。",
		func(a DbOnlyArgs) string { return a.DB }, nil, s.handleDbSchemas)

	addTool(s, "db_tables",
		"列出指定 schema 下的表。只读工具。",
		func(a DbTablesArgs) string { return a.DB },
		func(a DbTablesArgs) string {
			if a.Schema != nil {
				return *a.Schema
			}
			return ""
		}, s.handleDbTables)

	addTool(s, "db_describe",
		"描述表字段（information_schema）。只读工具。",
		func(a DbDescribeArgs) string { return a.DB },
		func(a DbDescribeArgs) string { return a.Table }, s.handleDbDescribe)

	addTool(s, "db_query",
		"执行只读 SQL（SELECT/WITH/SHOW/DESCRIBE/EXPLAIN）。默认 max_rows=200，结果脱敏。",
		func(a DbQueryArgs) string { return a.DB },
		func(a DbQueryArgs) string { return a.SQL }, s.handleDbQuery)

	addTool(s, "db_explain",
		"查看执行计划；若未以 EXPLAIN 开头则自动加前缀。只读工具。",
		func(a DbQueryArgs) string { return a.DB },
		func(a DbQueryArgs) string { return a.SQL }, s.handleDbExplain)

	addTool(s, "db_slow_queries",
		"拉取数据库慢查询样本（只读）。MySQL 读 performance_schema；Postgres 读 pg_stat_statements；未开启时返回说明，可改用 db_explain。",
		func(a DbSlowQueriesArgs) string { return a.DB },
		func(a DbSlowQueriesArgs) string {
			if a.MinMs != nil {
				return fmt.Sprintf("slow>=%dms", *a.MinMs)
			}
			return "slow queries"
		}, s.handleDbSlowQueries)

	addTool(s, "db_index_advice",
		"针对一张表给出索引相关只读建议（列/现有索引/常见缺索引信号）。不执行 DDL；真正加索引需人工。",
		func(a DbIndexAdviceArgs) string { return a.DB },
		func(a DbIndexAdviceArgs) string { return a.Table }, s.handleDbIndexAdvice)

	addTool(s, "db_exec",
		"执行写语句（INSERT/UPDATE/DELETE 等）。必填 intent；无 WHERE 的 UPDATE/DELETE 强制审批；DROP/TRUNCATE 永久拦截。",
		func(a DbExecArgs) string { return a.DB },
		func(a DbExecArgs) string { return a.SQL }, s.handleDbExec)

	addTool(s, "demo_mutate",
		"演示用改动型工具：不执行真实 SSH，仅走策略/审批/审计全链路。",
		func(a DemoMutateArgs) string { return a.Server },
		func(a DemoMutateArgs) string { return a.Action },
		func(ctx context.Context, a DemoMutateArgs) (any, error) {
			return map[string]any{
				"ok":     true,
				"server": a.Server,
				"action": a.Action,
				"note":   "演示成功：未执行任何远端命令",
			}, nil
		})

	s.registerPipelineTools()
	s.registerS3Tools()
}

func (s *Service) listServers(ctx context.Context, a ListServersArgs) (any, error) {
	tok, hasTok := s.activeToken(ctx)
	policyWant := ""
	if a.Policy != nil {
		policyWant = normalizePolicy(*a.Policy)
	}
	query := optString(a.Query)
	tagWant := optString(a.Tag)
	var out []map[string]any
	for _, srv := range s.listServerRecords() {
		policy := normalizePolicy(srv.AIPolicy)
		if policy == PolicyDisabled {
			continue
		}
		if hasTok && !tok.SeesServer(srv.Alias) {
			continue
		}
		if policyWant != "" && policy != policyWant {
			continue
		}
		if !hasTag(srv.Tags, tagWant) {
			continue
		}
		if !matchKeywords(query, srv.Alias, srv.Name, srv.Host, srv.User, srv.OS, strings.Join(srv.Tags, " ")) {
			continue
		}
		port := srv.Port
		if port <= 0 {
			port = 22
		}
		tags := srv.Tags
		if tags == nil {
			tags = []string{}
		}
		out = append(out, map[string]any{
			"alias":     srv.Alias,
			"host":      srv.Host,
			"port":      port,
			"user":      srv.User,
			"os":        srv.OS,
			"aiPolicy":  policy,
			"allowSudo": srv.AIAllowSudo,
			"tags":      tags,
		})
	}
	limit, offset := pageWindow(a.Limit, a.Offset)
	return pageList(out, limit, offset), nil
}
