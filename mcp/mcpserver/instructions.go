// Package mcpserver MCP 服务端说明文案等与协议相关的静态叶子。
package mcpserver

// Instructions 写入 MCP Server 的系统工作流说明（产品中性、无厂商卖点）。
const Instructions = `你正连接到 T-Nexus（本机 AI Agent 操作枢纽）的 MCP。策略引擎 + 审批队列 + 审计；你永远拿不到凭据明文。

工作流：
1. 先 nexus_ping 确认连通；再 list_servers / list_databases，参数只用返回的 alias。需要把服务器或数据库批量/单条录入 T-Nexus 时，用 import_servers / import_databases（改动型必填 intent、走人工审批；新建固定为 approval 安全默认档，不接受策略/权限提权字段）。
2. 看清 os / 引擎：Windows 用 PowerShell/cmd；数据库先 db_ping。
3. 服务器只读：system_info / disk_usage / port_check / service_status / tail_log / sftp_list / sftp_read。
4. 数据库只读：db_schemas / db_tables / db_describe / db_query / db_explain / db_slow_queries / db_index_advice（默认限行）。
5. 执行：ssh_exec（默认 30s）/ ssh_exec_script / ssh_exec_multi（多机并发）；写库用 db_exec。**改动型必须填 intent**，否则 [denied]。
6. 写文件：sftp_write（可含 {{vault:id}}）或 sftp_upload；写凭据明文用 write_from_vault。
7. 技能循序披露：evaluate_skills（prompt 空=短目录；有 prompt=匹配摘要）→ get_skill(outline) → 必要时 get_skill(full)。禁止批量拉全文。沉淀用 save_skill（不可改内置名），删除用 delete_skill。
8. 流水线：list_pipelines → get_pipeline（含 YAML）→ save_pipeline（结构化 stages 或 yaml，改动型需 intent，保存/删除仍须审批）→ run_pipeline（改动型需 intent，返回 run_id）→ get_pipeline_run 轮询；取消用 cancel_pipeline_run（止损，免审批）。阶段串行、阶段内任务并行。「是否允许 AI 运行」（allowAIRun）**只能由人在界面开启**：开启后 run_pipeline 免审批；save_pipeline 不接受该参数、也会忽略 yaml 里的该字段，且保存成功即关闭该授权（更新已有流水线也会关掉，AI 改过就要人重新确认），新建一律关闭；不要试图通过改 yaml 打开它，被拒绝时请让用户在界面开启。脚本/环境变量可用 {{vault:id}} 引用凭据，执行时本机解密、输出强制脱敏。**不要绕过平台直接改配置目录里的流水线文件（已加密为 pipelines.enc / pipeline_guards.enc）**：平台会比对完整性基线，被外部改过的流水线会被标记并要求人工确认，改动前后还会写审计；要改就用 save_pipeline。
9. 装带密码的服务必须 install_with_secret 或 write_from_vault，不要 ssh_exec 自造并回显密码（用 install_app 时用 install_with_secret）。
10. 错误前缀：[denied] 策略拒；[blocked] 危险黑名单；[approval]/[cancelled] 审批；[timeout] 超时；[notfound] 别名/技能/凭据不存在。
11. 出口可能出现 [REDACTED:xxx]，这是脱敏占位，不是泄漏。`
