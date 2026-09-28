# 04 · MCP 规范

> 基于 `github.com/modelcontextprotocol/go-sdk`：Streamable HTTP + `--mcp-stdio` + scoped Token。  
> 工具面覆盖服务器 MCP 与数据库 MCP。

---

## 1. 接入方式

### 1.1 双通道

T-Nexus 同时支持两种 MCP 传输，**按客户端分流**（不是二选一产品策略）：

| 通道 | 适用客户端 | 机制 |
|------|------------|------|
| **Streamable HTTP** | **Cursor**（推荐） | 桌面应用内 `StartHTTP()`，默认 `http://127.0.0.1:<port>/mcp` |
| **stdio** | Claude Code / Codex / OpenCode | 可执行文件带 `--mcp-stdio`，独立进程跑 MCP |

要点：

- Cursor **走 HTTP**：审批弹窗、SSH 连接池在**已打开的桌面应用**里；stdio 是旁路进程，缺 UI/连接池。  
- 若桌面 HTTP 已在跑，stdio 启动会 stderr 提示：Cursor 请用 HTTP。  
- `main` 入口优先检测 `--mcp-stdio` / `-mcp-stdio`，命中则 `RunStdio()` 后退出，不启 Wails UI。  
- HTTP 默认仅绑 `127.0.0.1`；可选 `bindLan` → `0.0.0.0`（需 Token + CIDR 约束）。  
- 默认端口 **18766**。  
- 健康检查：`GET /health`（本机可匿名；开局域网时同样过鉴权）。

```text
                    ┌─ Cursor ──────────► Streamable HTTP :port/mcp
 AI 客户端 ─────────┤                      Authorization: Bearer <token>
                    └─ Claude/Codex/… ──► 可执行文件 --mcp-stdio
                                           env: TNEXUS_TOKEN
```

### 1.2 Scoped Token（鉴权与可见域）

| 项 | 约定 |
|----|------|
| 落盘 | `~/.t-nexus/mcp/tokens.yaml`，只存 **SHA256**，明文签发时返回一次 |
| HTTP | `Authorization: Bearer <plain>` 或 `?token=` |
| stdio | 环境变量 `TNEXUS_TOKEN` |
| 作用域 | `servers[]` / `databases[]`（空=全部可见）、`cidrs[]`（空默认本机） |
| 中间件 | 每次调用从磁盘对齐最新作用域 |
| UI | 签发 / 更新作用域 / 撤销；一键写入客户端配置 |

Token 不可见目标 → `[denied]`（如「该 Token 不可见服务器 xxx」）。

### 1.3 一键接入与手动片段

| 客户端 | 配置落点 | 写入形态 |
|--------|----------|----------|
| Cursor | `~/.cursor/mcp.json` → `mcpServers.t-nexus` | **HTTP**：`url` + `headers.Authorization` |
| Claude Code | `~/.claude.json` | **stdio**：`command` + `args: ["--mcp-stdio"]` + `env` |
| Codex | `~/.codex/config.toml` | **stdio** TOML |
| OpenCode | `~/.config/opencode/opencode.json` 等 | **stdio** |

手动片段（占位 Token，人对齐 UI「复制后替换」）：

**Cursor / HTTP（推荐日常）：**

```json
{
  "mcpServers": {
    "t-nexus": {
      "url": "http://127.0.0.1:18766/mcp",
      "headers": {
        "Authorization": "Bearer <在接入时复制的 Token>"
      }
    }
  }
}
```

**CLI / stdio：**

```json
{
  "mcpServers": {
    "t-nexus": {
      "command": "/path/to/T-Nexus",
      "args": ["--mcp-stdio"],
      "env": {
        "TNEXUS_TOKEN": "<在接入时复制的 Token>",
        "TNEXUS_RPC_PORT": "18766"
      }
    }
  }
}
```

另提供 Guidance：向 Claude/Codex/OpenCode 规则文件注入操作指引；Cursor 提供「复制规则」预览。

### 1.4 SDK 与服务声明

| 项 | 约定 |
|----|------|
| Go SDK | `github.com/modelcontextprotocol/go-sdk/mcp` |
| Implementation.Name | `t-nexus` |
| ServerOptions.Instructions | 中文工作流说明（见下） |
| 工具注册 | `mcpsdk.AddTool`；错误用文本 Content + 前缀 |

### 1.5 Agent 工作流（Instructions）

写入 MCP `Instructions`：

1. 永远先 `list_servers` / `list_databases`，参数只用返回的 **alias**。  
2. 看清 `os` / 引擎：Windows 用 PowerShell/cmd；未知先 `system_info` / `db_ping`。  
3. 只读优先；改动型填 `intent`（给人审批看，不参与策略判定）。  
4. 不会则 `evaluate_skills` → `get_skill`。  
5. 带密码安装走 `install_with_secret`（或等价），禁止 `ssh_exec` 自造并回显密码。  
6. 出口 `[REDACTED:…]` 是脱敏成功，不是故障。

错误前缀：

| 前缀 | 含义 |
|------|------|
| `[denied]` | 策略拒绝 / 用户拒绝 / 凭据锁定 / 审批超时拒绝 |
| `[blocked]` | 致命或危险黑名单 |
| `[approval]` | 进入审批（等待中） |
| `[cancelled]` | 审批取消 |
| `[timeout]` | 执行超时 |
| `[notfound]` | 别名/工具不存在 |

### 1.6 桌面侧配套（人用）

| 能力 | 说明 |
|------|------|
| 接入面板 | 开关、端口、Token、一键接入、片段复制（`McpAccessView`） |
| 审批弹窗 | 仅审批，无终端（`McpApprovalDialog`） |
| Wails API | `GetMCPStatus` / `SaveMCPSettings` / Token CRUD / Approve… |
| 事件 | `mcp:status-changed`、审批事件 |
| 运行时文件 | `~/.t-nexus/mcp/runtime.json`（端口/PID，**不落 Token 明文**） |
| 设置 | `settings.yaml`：`enabled` / `autoStart` / `httpPort` / `bindLan` / `aiMode` / 审批超时 / 审计保留等 |
| 自动启动 | `AutoStart` 为真才拉 HTTP；否则忽略历史 `enabled` |

推荐日常：「开着桌面 + Cursor HTTP」；人界面不提供交互 Shell。

---

## 2. 首期范围

| 域 | 状态 | 说明 |
|----|------|------|
| 接入层（HTTP/stdio/Token/一键） | **P0** | `mcp/server.go`、`stdio.go`、`tokens.go`、`clients.go` |
| 服务器 MCP | **P1** | SSH / SFTP / Vault 相关工具 |
| 数据库 MCP | **P2** | 策略/Token/审批同模型 |
| 部署 / Web / 应用商店 | 后续 | 按需扩展 |
| Skills 元工具 | **P1** | `evaluate_skills` / `get_skill`（循序披露） |

工具名、入参名、返回 JSON 形态保持稳定（例如 `list_servers` 返回 JSON 数组）。数据库域为独立契约。

---

## 3. 服务器 MCP

工具风险分类（`toolKinds`）：

- **meta**：`list_servers`、`get_skill`、`evaluate_skills`、`recall_experience`、`list_installed_services`…  
- **readonly**：`system_info`、`disk_usage`、`port_check`、`service_status`、`tail_log`、`sftp_list`、`sftp_read`、`cert_list`…  
- **mutating**：`ssh_exec*`、`sftp_write`/`upload`、Vault/安装类…  

### 3.1 发现与只读

| 工具 | 作用 | kind |
|------|------|------|
| `list_servers` | 列 alias、os 等（受 Token + 单机 `aiPolicy!=disabled` 过滤） | meta |
| `system_info` | 系统概要 | readonly |
| `disk_usage` | 磁盘 | readonly |
| `port_check` | 端口 | readonly |
| `service_status` | 服务状态 | readonly |
| `tail_log` | 日志尾 | readonly |
| `cert_list` | 证书列表 | readonly |
| `sftp_list` / `sftp_read` | 列目录 / 读小文件 | readonly |

### 3.2 执行与写入

| 工具 | 作用 | kind |
|------|------|------|
| `ssh_exec` | 单命令，默认约 30s | mutating |
| `ssh_exec_script` / `ssh_exec_multi` | 脚本 / 多机 | mutating |
| `sftp_write` | 小文本；支持 `{{vault:…}}` | mutating |
| `sftp_upload` | 本机文件上传 | mutating |

参数：`server` 用 alias；超时字段名如 `timeout_secs`；改动型带 `intent`。

### 3.3 Vault / 机密路径

| 工具 | 作用 |
|------|------|
| `list_installed_services` | 元数据（无字段值） |
| `save_credential` / `delete_installed_service` | 登记 / 删除 |
| `install_with_secret` | 进程内生成密钥，AI 不见明文 |
| `write_from_vault` | Vault 渲染写入远端 |

首期可不做：`deploy_*`、`web_*`、`install_app`、`run_runbook`（后续按需扩展）。

---

## 4. 数据库 MCP（新增）

### 4.1 设计要点

- AI 只用 **`db` 别名**；连接在进程内用 Vault 解密。  
- Token 增加 `databases[]` 可见域（空=全部）。  
- 单库 `aiPolicy` 与服务器同五档（见 [03-security.md](03-security.md)）。  
- `db_query` 默认 `max_rows` / 语句超时；结果脱敏。

### 4.2 工具列表（首期）

| 工具 | 作用 | kind（建议） |
|------|------|--------------|
| `list_databases` | 列别名、engine、host、只读标记等 | meta |
| `db_ping` | 连通性 | readonly |
| `db_schemas` / `db_tables` / `db_describe` | 结构摸底 | readonly |
| `db_query` | 只读 SQL（SELECT/WITH/EXPLAIN…） | readonly |
| `db_explain` | 执行计划 | readonly |
| `db_exec` | DML / 显式写 | mutating |

参数草案：

```text
db_query:  db, sql, max_rows?, timeout_secs?, params?
db_exec:   db, sql, intent, params?, timeout_secs?, max_rows_affected?
```

### 4.3 SQL 策略

| 模式 | 处理 |
|------|------|
| SELECT/WITH/SHOW/DESCRIBE/EXPLAIN | `db_query`；按档位 |
| INSERT/UPDATE/DELETE（带 WHERE） | `db_exec` + **一律审批**（与档位无关；readonly/disabled 则拒绝） |
| DELETE/UPDATE 无 WHERE | 升级审批或 blocked |
| DROP DATABASE/SCHEMA、TRUNCATE、FLUSHALL | **致命黑名单** `[blocked]` |
| 多语句 | 默认拒绝或逐条过闸 |

引擎首期：MySQL、PostgreSQL、Redis、SQLite。

Redis：`db_query` 接受只读命令（GET/SCAN/INFO…）；`db_exec` 写命令强制审批；FLUSHALL/FLUSHDB/CONFIG 等永久 `[blocked]`。  
SQLite：`database` 字段为本地文件路径；结构探查走 `sqlite_master` / `PRAGMA table_info`。

---

## 5. 元工具（Skills）

| 工具 | kind |
|------|------|
| `evaluate_skills` / `get_skill` | meta |
| `recall_experience`（可选） | meta |

详见 [05-skills.md](05-skills.md)。用户 Skills 目录：`~/.t-nexus/mcp/skills-user/`。

---

## 6. 契约与版本

- 服务器域：工具名、参数名、返回形态保持稳定——例如 `list_servers` 返回 **JSON 数组**，不要包成 `{ "servers": [...] }`。  
- 数据库域：T-Nexus 自有契约，变更走 `apiVersion` / 文档。  
- 文档与实现不一致时以代码 schema 为准，并回写本文。

---

## 7. 非目标

- 任何返回 password / private_key 明文的 MCP 工具  
- 把交互式 PTY 暴露给模型  
- Cursor 强制改用 stdio（日常推荐 HTTP）  
