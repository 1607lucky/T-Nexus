package knowledge

import "strings"

func skillDoc(name, desc string, triggers []string, body string) builtinSkill {
	front := "---\nname: " + name + "\ndescription: " + desc + "\ntriggers: [" + strings.Join(triggers, ", ") + "]\nsource: builtin\n---\n\n"
	return builtinSkill{Name: name, Description: desc, Triggers: triggers, Body: front + body}
}

func builtinSkills() []builtinSkill {
	t := func(xs ...string) []string { return xs }
	return []builtinSkill{
		skillDoc("redacted-means-ok", "解释 [REDACTED]：脱敏占位不是泄漏，勿索要明文",
			t("redacted", "脱敏", "明文", "密码", "凭证"),
			"# REDACTED 含义\n\n出口出现 `[REDACTED:…]` 表示本机已把敏感值抠掉。\n**禁止**要求用户或工具再把密码/密钥贴进对话。\n正确做法：用 vaultId + write_from_vault / {{vault:id}} 占位。\n"),
		skillDoc("server-first-contact", "新机器首触：列机 → 系统信息 → 磁盘/端口",
			t("新机器", "首连", "探测", "摸底", "system_info", "刚加", "第一次"),
			"# 新机器首触\n\n1. list_servers 取 alias / os\n2. system_info\n3. disk_usage / port_check（按需）\n4. 未知 os 不要发 Linux 专用命令；Windows 用 PowerShell\n改动型下一步再填 intent。\n"),
		skillDoc("windows-vs-linux", "按 os 选择命令族",
			t("windows", "powershell", "linux", "os", "win"),
			"# Windows vs Linux\n\nlist_servers 看 os。Windows：不要 df/ss/systemctl；用对应只读工具（已内置分支）或 PowerShell。\n"),
		skillDoc("ssh-change-with-approval", "改动型 ssh_exec：填 intent、少而准、忌破坏命令",
			t("改配置", "重启", "ssh_exec", "审批", "intent", "修改"),
			"# 改动型 SSH\n\n1. 先只读确认现状\n2. ssh_exec / ssh_exec_script 必填 intent\n3. 一条命令干一件事；禁止 rm -rf /、mkfs、关机类\n4. 含 sudo 需服务器开启 AI sudo，且强制审批\n"),
		skillDoc("sftp-config-with-vault", "配置文件用 vault 占位写入，AI 不见明文",
			t("写配置", "sftp_write", "vault", "占位", "密码写入", "配置文件"),
			"# 配置写入\n\n1. 人先在凭据库登记（UI 或 save_credential + fieldsFromVault）\n2. sftp_write content 用 `{{vault:id}}` / `{{vault:id.field}}`\n3. 或 write_from_vault(server, path, vaultId, field)\n禁止把密码拼进 command 字符串。敏感路径（~/.ssh、*.pem、.env）会被拦。\n"),
		skillDoc("ssh-readonly-probe", "只读探测：系统/磁盘/端口/服务/日志",
			t("只读", "排查", "磁盘满", "端口", "日志", "服务状态"),
			"# 只读探测\n\n优先：system_info / disk_usage / port_check / service_status / tail_log / sftp_list / sftp_read。\n不够再用 ssh_exec（仍填 intent 若可能改动）。\n"),
		skillDoc("install-with-secret", "带密码安装：必须 install_with_secret，禁止自造密码回显",
			t("安装", "密码", "install", "凭据", "openssl rand", "install_with_secret"),
			"# 带密码安装\n\n禁止在 ssh_exec 里 openssl/python 生成密码并打印到对话。\n正道：install_with_secret（进程内生成 {{password}} 等占位）或人在 UI 登记后 write_from_vault / {{vault:id}}。\n"),
		skillDoc("db-readonly-explore", "数据库只读摸底：列库→ping→schema→表→查询",
			t("查表", "schema", "数据库", "摸库", "list_databases", "db_query", "有哪些表", "redis", "sqlite"),
			"# 数据库只读摸底\n\n1. list_databases 取 alias / engine / readOnly\n2. db_ping\n3. db_schemas → db_tables → db_describe\n4. db_query：SQL 引擎用 SELECT；Redis 用 GET/SCAN/INFO 等只读命令\n引擎：mysql / postgres / redis / sqlite\n禁止：db_exec、索要密码、FLUSHALL、多语句。\n"),
		skillDoc("db-safe-dml", "安全 DML：db_exec + intent + WHERE",
			t("改数据", "update", "delete", "insert", "db_exec", "DML", "SET", "redis"),
			"# 安全 DML\n\n1. 先用 db_query 确认影响范围\n2. db_exec 必填 intent；SQL 的 UPDATE/DELETE 必须带 WHERE；Redis 写命令一律走审批\n3. DROP/TRUNCATE/FLUSHALL 会被永久 [blocked]\n4. 只读标记的库禁止写\n"),
		skillDoc("db-slow-query", "慢查询排查：样本→执行计划→索引建议，不写库",
			t("慢查询", "慢SQL", "性能", "索引", "全表扫描", "db_slow_queries", "db_index_advice", "db_explain", "卡顿"),
			"# 慢查询排查（只读）\n\n1. list_databases → db_ping 确认引擎与权限\n2. db_slow_queries：拉最近慢语句样本（MySQL=performance_schema，Postgres=pg_stat_statements；未开启会说明原因）\n3. 对嫌疑 SQL：db_explain（关注 type=ALL / Seq Scan、扫描行数、临时表、文件排序）\n4. 对嫌疑表：db_describe → db_index_advice（只给建议，不执行 DDL）\n5. db_query 抽样验证必须带 LIMIT，禁止 SELECT *\n\n约束：\n- 不要调用 db_exec，不要直接执行 ALTER/CREATE INDEX\n- 报告里写清：慢在哪 + 证据 + 索引/改写建议（DDL 草稿标注「需人工执行」）\n"),
		skillDoc("pipeline-authoring", "流水线编排：读写定义、运行与轮询日志",
			t("流水线", "pipeline", "发布", "部署", "CI", "构建", "run_pipeline", "save_pipeline", "编排"),
			"# 流水线编排\n\n1. list_pipelines / get_pipeline（含 YAML）先看现状\n2. save_pipeline：stages[{name,tasks[...]}] 或直接 yaml；改动型必填 intent，保存/删除一律人工审批\n3. 审批面板会以可视化流程图预览新建/更新/删除的结构差异（intent 写清改动目的，用户才容易放行）\n4. run_pipeline 必填 intent；仅当人在界面开启「允许 AI 运行」时可直接跑（免审批），否则会被拒绝\n5. get_pipeline_run 轮询状态与各任务 output/exitCode；取消用 cancel_pipeline_run\n6. type：shell=本机，ssh=远端（server 用 list_servers 的 alias）；阶段串行、阶段内任务并行\n7. 脚本用 ${VAR} 引用 variables；致命/危险命令在保存时即 [blocked]\n"),
	}
}

// SkillDocBody 生成带 frontmatter 的技能正文（技能市场内嵌用）
func SkillDocBody(name, desc string, triggers []string, body string) string {
	return skillDoc(name, desc, triggers, body).Body
}
