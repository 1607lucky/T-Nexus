# 03 · 安全模型

> 核心承诺：**AI 永远拿不到密码与密钥明文**；人通过策略与审批控制爆炸半径。

## 1. 威胁模型（简）

| 威胁 | 缓解 |
|------|------|
| 模型把密码写进对话/日志 | 工具结果脱敏；禁止「读密」类工具 |
| Agent 误删库 / 误 rm -rf | 黑名单 + 档位 + 改动审批 |
| Prompt 注入诱导导出 Vault | Vault API 不对 MCP 提供 plaintext getter |
| 本机恶意进程读配置文件 | 加密落盘；后续 OS Keychain 加固主密钥 |
| 审批疲劳乱点通过 | intent 必填建议、风险等级着色、批量限制 |

**不声称防御**：本机 root 级攻击者、已拿到用户解锁会话的完整磁盘镜像（需额外全盘加密）。

## 2. 凭据分层

```text
┌─ 元数据（可对 AI 可见）─────────────────────────────┐
│  alias / id / host / port / user / engine / labels   │
│  vaultId / kind / installPath（无字段值）              │
└──────────────────────────────────────────────────────┘
┌─ 机密（仅 T-Nexus 进程内解密）───────────────────────┐
│  password / private key / passphrase / DB secret     │
│  连接时注入 connector；响应中替换为 [REDACTED:…]     │
└──────────────────────────────────────────────────────┘
```

### 服务器凭证

对齐 FlashShell：

- 落盘：`encrypted_data`（或等价 blob）含密码/密钥材料。  
- 列表：`list_host` / `list_port` / `list_user` 等展示字段。  
- MCP：`list_servers` 只返回 alias、os、标签等，**无密码**。  
- 连接：`connector/ssh` 在内存中解密后 Dial，结束后不缓存明文到磁盘。

### 数据库凭证

同等机制，单独实体：

| 字段类 | 示例 | MCP 可见 |
|--------|------|----------|
| 元数据 | alias、engine、host、port、dbName、user、sslMode | 是 |
| 机密 | password、证书私钥、特殊 DSN 片段 | 否 |
| 引用 | `db` 别名或 `vaultId` | 是（仅 id） |

### 服务凭据 Vault（应用级）

对齐 FlashShell `list_installed_services` / `write_from_vault` / `install_with_secret` 语义：

- AI 可列 **元数据**，不可列字段值。  
- 写远端文件 / 配置时用 `{{vault:id}}` / `{{vault:id.field}}`，本机渲染。  
- 需要「生成密码并安装」时：AI 只传生成规范 + 带占位符脚本；真值进程内生成并入库。

## 3. 脱敏（Redaction）

所有离开进程的通道（MCP 响应、审计副本给 UI 的「可分享摘要」、错误信息）经过 Redactor：

- 已知密钥材料、本次会话注入的密码。  
- 常见模式：连接串 `password=`、`PWD=`、私钥头尾。  
- 占位格式：`[REDACTED:password]`、`[REDACTED:vault:vs_xxx]` 等。  

**约定**：Agent 提示词中应写明「见到 REDACTED 是正常现象，不要要求用户粘贴真密码」。

## 4. 策略引擎（对齐 FlashShell `mcp/policy.go` + `security.go`）

### 4.1 单机 / 单库档位（`aiPolicy`）

FlashShell 以**每台机器**的 `AIPolicy` 为准（未写 = `disabled`）。T-Nexus 服务器与数据库实体沿用同一套枚举：

| 档位 | 行为 |
|------|------|
| `disabled` | 该目标不对 AI 开放（`list_*` 不可见或调用 `[denied]`） |
| `readonly` | 只放行 meta/readonly；mutating → `[denied]` |
| `approval` | 非元工具一律人工审批 |
| `allowlist` | **只读**命中白名单则 auto，否则审批；**改动型一律审批** |
| `trusted` | **只读**自动放行；**改动型一律审批**（仍拦致命黑名单 / sudo 开关等） |

工具 kind：`meta` | `readonly` | `mutating`。

**产品硬规则**：凡 `mutating`（修改/插入/删除、`ssh_exec` / `db_exec` / `sftp_write` 等），不论档位与全局 `armed`，一律人工审批；`readonly`/`disabled` 对改动仍是拒绝或不可见。

推荐：新机/新库默认 `approval` 或 `readonly`；熟环境可用 `trusted`/`allowlist` 加速只读探测。

### 4.2 全局 AI 模式（凌驾单机档位）

| 模式 | 含义 |
|------|------|
| `normal` | 按各目标 `aiPolicy` |
| `armed` | 限时统一放行**只读**（仍拦致命黑名单；**改动型仍强制审批**） |
| `emergency` | 紧急停止：拒绝所有非元工具 |

另：`EmergencyStop`、审批超时（默认 300s，超时自动拒绝）、出站 Host 白名单、自定义危险命令正则（升级审批而非永久拦）。

### 4.3 服务器侧补充闸门（FlashShell 已有）

- **致命黑名单** → 任意档位 `[blocked]`（如 `rm -rf /`、`mkfs`、`DROP DATABASE`、`FLUSHALL`…）  
- **普通危险黑名单** / **敏感路径** → `[blocked]`  
- **严重操作**（关机等）→ 强制审批  
- **sudo**：机器未开 `AIAllowSudo` → `[denied]`；开启则强制审批  
- **凭据库锁定**（`crypto.IsLocked`）→ `[denied]`  

### 4.4 数据库工具（T-Nexus 扩展）

| 类别 | 示例 | 在 `readonly` | 在 `approval` |
|------|------|---------------|---------------|
| meta/readonly | `list_databases`、`db_query`（只读 SQL） | 放行（行数/超时限制） | 可要求审批（产品可选：只读仍自动） |
| mutating | `db_exec` | 拒绝 | 审批 |
| 致命 SQL | DROP DATABASE、TRUNCATE、FLUSHALL | `[blocked]` | `[blocked]` |

SQL 分类失败 → 按高风险（需审批或拒绝）。

### 4.5 Token 可见域

- HTTP/stdio Token：`servers[]`、`databases[]`（空=全部）、`cidrs[]`（默认本机）。  
- 不可见 → `[denied]`。  

## 5. 审批流

```text
Agent 调用（HTTP Bearer 或 stdio TOKEN）
        │
        ▼
  Token 作用域 → 全局 aiMode → 目标 aiPolicy / 黑名单 / sudo…
        │
        ├─ 自动放行 → 执行 → 脱敏 → 审计
        └─ 需审批 → UI 弹窗（默认 300s，超时拒绝）
                 ├─ 允许 → 执行
                 └─ 拒绝/取消 → [denied] / [cancelled]
```

规则：

- `intent`：给人看；**不参与**策略判定。  
- 审批卡片不展示解密密码。  
- 前缀见 [04-mcp-spec.md](04-mcp-spec.md)（含 `[cancelled]`）。

## 6. 审计

每条 MCP 调用至少记录：

- 时间、工具名、server/db 别名、参数摘要（已脱敏）  
- 策略结果、审批结果、执行耗时、退出码/错误前缀  
- 可选：调用方标识（编辑器 MCP session id）  

保留期与本地路径可配；支持人在 UI 检索。审计文件本身不得含明文秘密。

## 7. 安全开发约束（实现清单）

- [ ] MCP schema 中不出现 `password` 入参（除「人在 GUI 保存」路径）。  
- [ ] 禁止 `ssh_exec` 返回中带有本次注入的 sudo/登录密码。  
- [ ] `db_query` 默认 `max_rows` / `statement_timeout`。  
- [ ] 单测：Redactor、SQL 分类、黑名单、Vault 占位渲染。  
- [ ] 禁止在日志里 `fmt` 打印 DSN 全文。  

## 8. 与 FlashShell 的一致性

T-Nexus 安全与接入语义对齐 FlashShell 仓库内 `mcp/` 包（非臆测）：

- 传输：Cursor → Streamable HTTP；CLI → `--mcp-stdio`  
- Token：只存 SHA256；HTTP Bearer / 环境变量  
- 档位：`disabled|readonly|approval|allowlist|trusted`  
- 全局：`normal|armed|emergency`  
- 错误前缀与 `[REDACTED:…]`  
- 数据目录形态：`~/.…/mcp/{settings,tokens,vault,audit,runtime}`  

差异仅在产品职责：T-Nexus 无人用交互 Shell，并扩展数据库 MCP / Token.`databases`。
