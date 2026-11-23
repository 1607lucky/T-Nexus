# 02 · 技术架构

## 1. 技术选型

| 层 | 技术 | 说明 |
|----|------|------|
| 桌面壳 | **Go 1.23+ + Wails v2** | 本机进程、系统托盘/窗口、原生审批弹窗 |
| UI | **Vue 3 + Element Plus** | 凭证、策略、审批、审计；**不内嵌交互终端** |
| 持久化 | YAML / JSON（`~/.t-nexus/`） | 结构同时打 `yaml` + `json` tag |
| 加密 | AES-GCM + 系统钥匙串 | 敏感字段加密落盘；主密钥由 OS 钥匙串保管（不可用时落盘兜底，恢复后自动迁回） |
| 远程 | `golang.org/x/crypto/ssh` + SFTP | SSH/SFTP 会话与执行 |
| 数据库 | 官方/社区 Go driver | MySQL / PostgreSQL / Redis / SQLite |
| Agent 出口 | **MCP Server**（`go-sdk`；Cursor→HTTP，CLI→stdio） | Streamable HTTP + stdio |

产品名：`T-Nexus`  
Go module 建议：`TNexus` 或 `github.com/<org>/T-Nexus`（实现时定稿）。

## 2. 逻辑架构

```mermaid
flowchart TB
  subgraph Editors["AI 客户端"]
    Cursor["Cursor（HTTP）"]
    CLI["Claude / Codex / OpenCode（stdio）"]
  end

  subgraph App["T-Nexus 桌面进程"]
    UI["Vue：凭证 / 策略 / 审批 / 审计"]
    AppLayer["app：Wails 编排"]
    MCP["mcp：工具注册与调用入口"]
    Policy["policy：档位 / 黑名单 / 可见域"]
    Approval["approval：队列与人审"]
    Governor["governance：限流 / 配额 / 审批记忆"]
    Notify["notify：通知中心"]
    Audit["audit：结构化日志"]
    Vault["vault：加密凭据"]
    Skills["skills：SKILL.md 库"]
    ConnSSH["connector/ssh"]
    ConnDB["connector/db"]
  end

  Cursor -->|Streamable HTTP + Bearer| MCP
  CLI -->|"--mcp-stdio + TOKEN env"| MCP
  UI --> AppLayer
  MCP --> Policy
  Policy --> Governor
  Policy -->|需审批| Approval
  Approval --> UI
  Governor --> Notify
  MCP --> Vault
  MCP --> Skills
  MCP --> ConnSSH
  MCP --> ConnDB
  MCP --> Audit
  ConnSSH --> Vault
  ConnDB --> Vault
```

### 调用链（一次改动型 MCP）

1. Agent 经 HTTP Bearer 或 stdio Token 调用工具（如 `ssh_exec` / `db_exec`），改动型填 `intent`。  
2. Token 作用域 → 速率/日配额（`ratelimit.go`）→ 全局 `aiMode` → 目标 `aiPolicy` / 黑名单。  
3. 需审批则弹窗（默认 300s 超时拒绝）；非高危同类操作可命中限时审批记忆（`approval_memory.go`）直接放行。  
4. 通过后执行；长任务按客户端 `progressToken` 推 `notifications/progress`。  
5. 结果经 Redactor；审计落盘（无明文秘密）并实时推送到界面；拦截/审批积压/流水线失败写入通知中心。

## 3. 建议目录结构

策略 / 审批 / Token / 脱敏 / 工具注册都落在 `mcp/` 包内；数据库 connector 与 SSH 可并列扩展，不必拆成过多顶层包。

```text
T-Nexus/
├── main.go                 # 优先处理 --mcp-stdio；再启 Wails
├── app/
│   ├── mcp.go              # Wails：Status/Settings/Token/Approve
│   └── mcp_ops.go          # Wails：工具目录/审计统计/通知/用量/调度
├── mcp/                    # ★ HTTP+stdio、gate、vault、skills、audit…
│   ├── server.go           # Streamable HTTP、Instructions、Snippets
│   ├── stdio.go            # RunStdio / HasStdioFlag
│   ├── tokens.go           # scoped Token（SHA256）
│   ├── policy.go / security.go
│   ├── toolmeta.go         # 工具中文名 / annotations / 人侧目录
│   ├── resources.go        # MCP Resources：技能目录与正文
│   ├── progress.go         # 长任务 notifications/progress 上报
│   ├── gate.go             # 档位判定 + 限流 + 审批记忆
│   ├── approval_memory.go  # 限时审批记忆
│   ├── ratelimit.go        # 每分钟速率 + 日配额
│   ├── notify.go           # 应用内通知（铃铛 + 抽屉）
│   ├── tools_*.go          # ssh / sftp / vault / db / pipeline
│   ├── pipeline_schedule.go# cron 定时调度（仅人可设）
│   ├── clients.go / cursor.go
│   └── dir.go              # ~/.t-nexus/mcp/
├── crypto/
├── connector/              # 可选：从 mcp 调用的 SSH/DB 执行层（或暂留 mcp 内）
│   ├── ssh/
│   └── db/
├── define/
├── data/
├── frontend/src/           # McpAccessView、McpApprovalDialog、凭证/库管理（无 xterm）
└── docs/
```


## 4. 配置与数据目录

```text
~/.t-nexus/
├── …                         # 服务器/数据库业务配置（产品自有）
└── mcp/
    ├── settings.yaml         # enabled、autoStart、httpPort、bindLan、aiMode…
    ├── tokens.yaml           # 只存 hash；含 servers / databases / cidrs
    ├── vault.yaml            # 服务凭据（无 MCP 明文出口）
    ├── sensitive_vault.yaml  # 出口脱敏被动捕获（可选）
    ├── audit.jsonl
    ├── notifications.yaml    # 通知中心（保留最近 200 条，含已读标记）
    ├── usage.yaml            # 每 Token 每日调用计数（日配额判定）
    ├── runtime.json          # 端口/PID；不落 Token 明文
    ├── pipelines.enc         # 流水线定义（加密；含人工设置的 schedule）
    ├── pipeline_guards.enc   # 流水线完整性基线（加密；检测平台外改动、记录 AI 运行授权）
    ├── pipeline_runs.enc     # 流水线运行记录（加密）
    ├── pipeline_runs.yaml    # 运行历史（保留最近 30 条）
    ├── skills-user/
    └── experience/
```

约定：

- 列表展示字段明文可存；**密码与密钥只在加密段**。  
- 用户可见错误中文；代码标识英文。

## 5. MCP 进程模型

| 模式 | 客户端 | 说明 |
|------|--------|------|
| **桌面 HTTP** | Cursor | `AutoStart`/`Enabled` 后 `StartHTTP`；审批在主窗口；`runtime.json` 供探测 |
| **stdio sidecar** | Claude Code / Codex / OpenCode | `T-Nexus --mcp-stdio`；`TNEXUS_TOKEN`；审批/连接池仍依赖桌面时需保持 UI 开启 |

详细 JSON 片段与一键接入见 [04-mcp-spec.md](04-mcp-spec.md)。

## 6. 前端页面（人用，精简）

1. **MCP 接入** — 开关、端口、局域网、一键装客户端、Token 签发/作用域、片段复制；护栏与配额；AI 可用工具目录（对齐 `McpAccessView`）  
2. **服务器 / 数据库** — 凭证 CRUD、测连、单机/单库 `aiPolicy`  
3. **Vault** — 服务凭据元数据；敏感库转正（可选）  
4. **审批** — 队列弹窗（`McpApprovalDialog`）  
5. **审计** — 筛选、导出、保留策略；统计聚合与实时追加  
6. **Skills** — 内置/用户目录  
7. **流水线** — 列表选择后进入画布式编辑（阶段串行、阶段内任务并行），运行历史、实时状态、定时调度与并发上限
8. **通知中心** — 右上铃铛 + 抽屉，汇总审批积压/超时、危险拦截、流水线失败、限流（`NotificationCenter`）  

**不做**：xterm、分屏、广播。

## 7. 事件约定（Wails）

- `mcp:status-changed`  
- 审批相关：`approval:requested` / `approval:resolved`  
- 审计：`audit:appended`（新记录，界面按时间增量插入）  
- 通知：`notify:new`（铃铛角标与抽屉）  
- 流水线：`pipeline:changed` / `pipeline:run`  
- `config:changed`
