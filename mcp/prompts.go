package mcp

import (
	"context"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// PromptCatalogEntry 提示词模板目录项（供「MCP 接入」页展示，客户端也会自行拉取）
type PromptCatalogEntry struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Arguments   []string `json:"arguments"`
}

// promptDef 一条提示词模板：正文里的 {{arg}} 由客户端传入的参数替换
type promptDef struct {
	name     string
	title    string
	desc     string
	args     []*mcpsdk.PromptArgument
	required []string
	body     string
}

// promptDefs 内置提示词。
// 它们只做「把任务说清楚」，具体命令仍由模型按当前策略走工具与审批，
// 因此不需要单独的权限判定，也不会绕过审批闸门。
var promptDefs = []promptDef{
	{
		name:  "server-health-check",
		title: "服务器健康巡检",
		desc:  "对一台服务器做只读健康巡检：系统信息、磁盘、服务状态与最近错误日志。",
		args: []*mcpsdk.PromptArgument{
			{Name: "server", Title: "服务器别名", Description: "取自 list_servers 返回的 alias", Required: true},
			{Name: "focus", Title: "巡检重点", Description: "可选，例如 nginx / mysql / 磁盘 / 内存"},
		},
		required: []string{"server"},
		body: `你是 T-Nexus 的运维助手。请对服务器 {{server}} 做一次只读健康巡检（重点：{{focus}}），按顺序执行：

1. system_info：系统、内核、运行时长、负载
2. disk_usage：重点看 / 与数据盘剩余空间（低于 15% 视为风险）
3. service_status：确认关注的服务是否在运行、端口是否监听
4. 需要时用 tail_log 看最近 100 行错误日志

约束：
- 全程只读，不要执行任何写入、重启或清理命令
- 命令失败按原样报告，不要补写推测的输出
- 需要具体排查手法时先 evaluate_skills 匹配技能，再 get_skill 读正文

输出：结论（健康 / 有风险 / 异常）+ 关键指标列表 + 按优先级排序的建议动作（注明哪一步需要人工审批）。`,
	},
	{
		name:  "service-outage-triage",
		title: "服务故障排查",
		desc:  "按「先定位、再验证、后给方案」排查线上服务故障，全程只读。",
		args: []*mcpsdk.PromptArgument{
			{Name: "server", Title: "服务器别名", Description: "故障所在的服务器", Required: true},
			{Name: "symptom", Title: "故障现象", Description: "例如 502、响应慢、进程反复重启", Required: true},
			{Name: "service", Title: "服务名", Description: "可选，例如 nginx / mysqld / docker"},
		},
		required: []string{"server", "symptom"},
		body: `服务器 {{server}} 报告故障：{{symptom}}（服务：{{service}}）。请按「先定位、再验证、最后给方案」排查：

1. system_info / disk_usage：先排除资源耗尽（内存、磁盘、负载）
2. service_status：确认进程与端口状态
3. tail_log：抓最近错误（先 100 行，必要时扩大范围）
4. 需要时用 sftp_read 读取配置文件核对

约束：
- 只读排查；任何重启、改配置、回滚都必须先说明影响面并等待人工审批
- 不要把猜测当结论：每条判断都要附上命令与关键输出作为证据

输出：根因假设（含证据与置信度）+ 下一步验证命令 + 修复建议（标注风险等级与回滚方式）。`,
	},
	{
		name:  "slow-query-investigate",
		title: "数据库慢查询排查",
		desc:  "对一个数据库做只读性能分析：执行计划、索引与采样，不执行写操作。",
		args: []*mcpsdk.PromptArgument{
			{Name: "db", Title: "数据库别名", Description: "取自 list_databases 返回的 alias", Required: true},
			{Name: "symptom", Title: "问题描述", Description: "可选，例如某条查询变慢、列表页超时"},
			{Name: "table", Title: "相关表", Description: "可选，已知的疑似表名"},
		},
		required: []string{"db"},
		body: `数据库 {{db}} 出现性能问题：{{symptom}}（疑似表：{{table}}）。请做只读分析：

1. list_databases 确认引擎、只读标记与 AI 权限
2. db_ping → db_schemas → db_tables → db_describe 建立结构认知
3. db_slow_queries 拉慢语句样本（未开启 performance_schema / pg_stat_statements 时按返回说明改用手工 SQL）
4. 对嫌疑 SQL：db_explain（关注全表扫描、扫描行数、回表、临时表与文件排序）
5. 对嫌疑表：db_index_advice 给出索引建议（只读，不执行 DDL）
6. db_query 采样验证（必须带 LIMIT，禁止 SELECT *，默认 max_rows=200）

约束：
- 只读：不要调用 db_exec，不要建议未经确认的 DDL 直接执行
- 结果里可能含业务数据，报告时不要粘贴敏感字段原文
- Redis 场景用 GET/SCAN/INFO 一类只读命令

输出：慢在哪（扫描行数 / 缺索引 / 回表 / 锁等待）+ 证据 + 索引或改写建议（附 DDL 草稿，标注需人工执行）。`,
	},
	{
		name:  "release-preflight",
		title: "流水线发布前检查",
		desc:  "发布前跑一遍预检：定义、变量、目标可达性与最近运行结果。",
		args: []*mcpsdk.PromptArgument{
			{Name: "pipeline", Title: "流水线别名", Description: "取自 list_pipelines 返回的标识", Required: true},
		},
		required: []string{"pipeline"},
		body: `发布前检查流水线 {{pipeline}}：

1. get_pipeline：确认阶段、任务、变量与超时设置
2. preflight_pipeline：跑预检，逐条解释未通过项
3. list_pipeline_runs（limit=5）：看最近结果与失败原因
4. 对目标服务器用 port_check 确认端口可达（可并发，但别刷屏）

约束：
- 不要直接触发 run_pipeline，除非我明确要求
- 预检失败时不要绕过：说明阻塞项与修复顺序

输出：可以发布 / 有阻塞项（逐条列出）+ 风险提示 + 回滚或降级建议。`,
	},
	{
		name:  "safe-change",
		title: "受控变更",
		desc:  "把一次变更拆成最小步骤，标注风险与回滚，写入动作走审批。",
		args: []*mcpsdk.PromptArgument{
			{Name: "server", Title: "服务器别名", Description: "变更目标服务器", Required: true},
			{Name: "change", Title: "变更内容", Description: "例如升级版本、调整 nginx 配置", Required: true},
		},
		required: []string{"server", "change"},
		body: `我需要在服务器 {{server}} 上做变更：{{change}}。

请先把变更拆成最小步骤，并逐步标注风险：

- 每步注明：只读 / 写入 / 危险，以及是否可回滚
- 涉及文件改动时先给备份命令（带时间戳），再给改动命令
- 写入类操作会走审批：执行前把命令原文、影响面、回滚方式一并展示
- 未经我确认，不要执行 rm、chmod、重启、清空目录这类命令

输出：步骤表（命令 + 风险 + 回滚）+ 验证方式 + 失败时的止损动作。`,
	},
}

// registerPrompts 把内置提示词注册为 MCP Prompts。
// 与 Resources 一样只读：提示词只产出文本，不触碰远端状态。
func (s *Service) registerPrompts() {
	for _, d := range promptDefs {
		def := d // 闭包捕获
		s.mcp.AddPrompt(&mcpsdk.Prompt{
			Name:        def.name,
			Title:       def.title,
			Description: def.desc,
			Arguments:   def.args,
		}, func(ctx context.Context, req *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
			args := map[string]string{}
			if req != nil && req.Params != nil && req.Params.Arguments != nil {
				args = req.Params.Arguments
			}
			for _, key := range def.required {
				if strings.TrimSpace(args[key]) == "" {
					return nil, wrapErr("", "缺少必填参数 "+key+"（提示词 "+def.name+"）")
				}
			}
			return &mcpsdk.GetPromptResult{
				Description: def.desc,
				Messages: []*mcpsdk.PromptMessage{{
					Role:    "user",
					Content: &mcpsdk.TextContent{Text: renderPrompt(def, args)},
				}},
			}, nil
		})
	}
}

// renderPrompt 用客户端参数替换正文里的 {{key}}；未提供的参数写成「未提供」
func renderPrompt(def promptDef, args map[string]string) string {
	out := def.body
	for _, a := range def.args {
		val := strings.TrimSpace(args[a.Name])
		if val == "" {
			val = "未提供"
		}
		out = strings.ReplaceAll(out, "{{"+a.Name+"}}", val)
	}
	return out
}

// PromptCatalog 提示词目录（给界面展示用，顺序与注册顺序一致）
func (s *Service) PromptCatalog() []PromptCatalogEntry {
	out := make([]PromptCatalogEntry, 0, len(promptDefs))
	for _, d := range promptDefs {
		names := make([]string, 0, len(d.args))
		for _, a := range d.args {
			names = append(names, a.Name)
		}
		out = append(out, PromptCatalogEntry{
			Name:        d.name,
			Title:       d.title,
			Description: d.desc,
			Arguments:   names,
		})
	}
	return out
}
