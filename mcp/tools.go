package mcp

import (
	"context"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

var toolDescriptions = map[string]string{}

func toolDescription(name string) string {
	return toolDescriptions[name]
}

func addTool[In any](s *Service, name, desc string, serverOf func(In) string, previewOf func(In) string, h func(context.Context, In) (any, error)) {
	toolDescriptions[name] = desc
	mcpsdk.AddTool(s.mcp, &mcpsdk.Tool{Name: name, Description: desc},
		func(ctx context.Context, _ *mcpsdk.CallToolRequest, in In) (*mcpsdk.CallToolResult, any, error) {
			ctx, _ = withSensCollect(ctx)
			start := time.Now()
			server := ""
			preview := name
			if serverOf != nil {
				server = serverOf(in)
			}
			if previewOf != nil {
				preview = previewOf(in)
			}
			viaApproval, reason, err := s.gate(ctx, name, server, preview, in)
			if err != nil {
				s.record(ctx, name, server, in, err.Error(), classifyDecision(err.Error()), reason, start, err)
				return toolErr(err)
			}
			out, err := h(ctx, in)
			if err != nil {
				s.record(ctx, name, server, in, err.Error(), classifyDecision(err.Error()), reason, start, err)
				return toolErr(err)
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
				return textOK(str)
			}
			return jsonOK(out)
		})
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
		"列出 T-Nexus 中已配置的服务器（只返回别名/主机/端口/用户名/标签/AI 策略档位，绝不含任何凭据）。所有需要 server 参数的工具，server 用这里返回的 alias。",
		nil, nil, func(ctx context.Context, _ EmptyArgs) (any, error) {
			return s.listServers(ctx)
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
		"登记服务凭据。敏感值优先 fieldsFromVault（AI 不见明文）；或 fields + secretFields。",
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
		"列出已登记数据库（别名/引擎/主机/只读标记/AI 策略，绝不含密码）。db 参数用这里返回的 alias。",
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
}

func (s *Service) listServers(ctx context.Context) (any, error) {
	tok, hasTok := s.activeToken(ctx)
	var out []map[string]any
	for _, srv := range s.listServerRecords() {
		if normalizePolicy(srv.AIPolicy) == PolicyDisabled {
			continue
		}
		if hasTok && !tok.SeesServer(srv.Alias) {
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
			"aiPolicy":  normalizePolicy(srv.AIPolicy),
			"allowSudo": srv.AIAllowSudo,
			"tags":      tags,
		})
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, nil
}
