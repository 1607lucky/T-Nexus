# 02 · 技术架构

## 1. 技术选型（对齐 FlashShell）

| 层 | 技术 | 说明 |
|----|------|------|
| 桌面壳 | **Go 1.23+ + Wails v2** | 本机进程、系统托盘/窗口、原生审批弹窗 |
| UI | **Vue 3 + Element Plus** | 凭证、策略、审批、审计；**不内嵌交互终端** |
| 持久化 | YAML / JSON（`~/.t-nexus/`） | 结构同时打 `yaml` + `json` tag |
| 加密 | AES-GCM（同 FlashShell `crypto` 思路） | 敏感字段加密落盘；后续可升级为 OS Keychain 派生主密钥 |
| 远程 | `golang.org/x/crypto/ssh` + SFTP | 复用 FlashShell `machine` 层经验，按需裁剪 |
| 数据库 | 官方/社区 Go driver | MySQL / PostgreSQL / Redis / SQLite |
| Agent 出口 | **MCP Server**（`go-sdk`；Cursor→HTTP，CLI→stdio） | 与 FlashShell `mcp/` **同一接入范式** |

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
  Policy -->|需审批| Approval
  Approval --> UI
  MCP --> Vault
  MCP --> Skills
  MCP --> ConnSSH
  MCP --> ConnDB
  MCP --> Audit
  ConnSSH --> Vault
  ConnDB --> Vault
```

> 参考实现：FlashShell `mcp/server.go`（HTTP）、`mcp/stdio.go`（`--mcp-stdio`）、`mcp/tokens.go`、`mcp/clients.go` / `cursor.go`（一键写入 `~/.cursor/mcp.json` 等）。

### 调用链（一次改动型 MCP）

1. Agent 经 HTTP Bearer 或 stdio Token 调用工具（如 `ssh_exec` / `db_exec`），改动型填 `intent`。  
2. Token 作用域 → 全局 `aiMode` → 目标 `aiPolicy` / 黑名单（FlashShell `gate`）。  
3. 需审批则弹窗（默认 300s 超时拒绝）；通过后执行。  
4. 结果经 Redactor；审计落盘（无明文秘密）。

## 3. 建议目录结构

**优先对齐 FlashShell：策略 / 审批 / Token / 脱敏 / 工具注册都落在 `mcp/` 包内**（已验证可维护），数据库 connector 与 SSH 可并列扩展；不必拆成过多顶层包。

```text
T-Nexus/
├── main.go                 # 优先处理 --mcp-stdio；再启 Wails
├── app/
│   └── mcp.go              # Wails：Status/Settings/Token/Approve（对齐 FlashShell app/mcp.go）
├── mcp/                    # ★ 对齐 FlashShell mcp/：HTTP+stdio、gate、vault、skills、audit…
│   ├── server.go           # Streamable HTTP、Instructions、Snippets
│   ├── stdio.go            # RunStdio / HasStdioFlag
│   ├── tokens.go           # scoped Token（SHA256）
│   ├── policy.go / security.go
│   ├── tools_*.go          # ssh / sftp / vault / db（新增）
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

### 与 FlashShell 目录对照

| FlashShell | T-Nexus | 关系 |
|------------|---------|------|
| `mcp/` 整包 | `mcp/` | **接入与安全语义照搬**；裁掉 deploy/web 或后置；**新增 db 工具** |
| `app/mcp.go` + `McpAccessView.vue` | 同名职责 | 人只做接入/Token/审批 |
| `machine/` | `connector/ssh` 或 mcp 内调用 | 无交互 PTY 主路径 |
| `crypto/` + Machine 加密 | 同 + DB 凭证实体 | AI 不触密 |
| 任务 YAML / xterm Shell UI | **不做** | 产品非目标 |

## 4. 配置与数据目录

对齐 FlashShell `~/.flashshell/mcp/` 布局：

```text
~/.t-nexus/
├── …                         # 服务器/数据库业务配置（产品自有）
└── mcp/
    ├── settings.yaml         # enabled、autoStart、httpPort、bindLan、aiMode…
    ├── tokens.yaml           # 只存 hash；含 servers / databases / cidrs
    ├── vault.yaml            # 服务凭据（无 MCP 明文出口）
    ├── sensitive_vault.yaml  # 出口脱敏被动捕获（可选）
    ├── audit.jsonl
    ├── runtime.json          # 端口/PID；不落 Token 明文
    ├── skills-user/
    └── experience/
```

约定：

- 列表展示字段明文可存；**密码与密钥只在加密段**。  
- 用户可见错误中文；代码标识英文。

## 5. MCP 进程模型（与 FlashShell 一致）

| 模式 | 客户端 | 说明 |
|------|--------|------|
| **桌面 HTTP** | Cursor | `AutoStart`/`Enabled` 后 `StartHTTP`；审批在主窗口；`runtime.json` 供探测 |
| **stdio sidecar** | Claude Code / Codex / OpenCode | `T-Nexus --mcp-stdio`；`TNEXUS_TOKEN`；审批/连接池仍依赖桌面时需保持 UI 开启 |

详细 JSON 片段与一键接入见 [04-mcp-spec.md](04-mcp-spec.md)。

## 6. 前端页面（人用，精简）

1. **MCP 接入** — 开关、端口、局域网、一键装客户端、Token 签发/作用域、片段复制（对齐 `McpAccessView`）  
2. **服务器 / 数据库** — 凭证 CRUD、测连、单机/单库 `aiPolicy`  
3. **Vault** — 服务凭据元数据；敏感库转正（可选）  
4. **审批** — 队列弹窗（`McpApprovalDialog`）  
5. **审计** — 筛选、导出、保留策略  
6. **Skills** — 内置/用户目录  

**不做**：xterm、分屏、广播、任务流水线主 UI。

## 7. 事件约定（Wails）

- `mcp:status-changed`  
- 审批相关：`approval:requested` / `approval:resolved`（或与 FlashShell 现用事件名对齐实现时再钉死）  
- `config:changed`  

## 8. 从 FlashShell 可复用清单

| 能力 | 源码 | T-Nexus |
|------|------|---------|
| MCP HTTP + stdio + Token + 一键接入 | `mcp/server.go`、`stdio.go`、`tokens.go`、`clients.go`、`cursor.go` | **直接对齐** |
| 策略档位 / 黑名单 / 全局 aiMode | `mcp/policy.go`、`security.go` | 同；扩展到 db |
| 审批队列与超时 | `mcp` approvals | 同 |
| Vault / REDACTED | `mcp/vault*.go`、`redact.go` | 同 |
| SSH 执行与共享连接 | `mcp` + `machine` + `app` SetSSHShare | 可简化无 Shell 池 |
| 服务器工具面 | `mcp/tools_ssh.go` 等 | P1 子集 |
| 数据库工具 | — | **新建** `tools_db.go` |

Shell 会话池、xterm、任务 Step Runner：**非首期依赖**。
