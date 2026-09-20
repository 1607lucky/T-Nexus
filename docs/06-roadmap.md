# 06 · 实施路线图

## 阶段总览

```text
文档对齐（当前）
    → P0 躯干
    → P1 服务器 MCP + Skills 元工具
    → P2 数据库 MCP
    → P3 体验与扩展
```

---

## 当前：文档先行 ✅

- [x] 产品愿景与角色（[01](01-overview.md)）  
- [x] 技术架构（[02](02-architecture.md)）  
- [x] 安全模型（[03](03-security.md)）  
- [x] MCP 规范（[04](04-mcp-spec.md)）  
- [x] Skills 设计（[05](05-skills.md)）  
- [x] 路线图（本文）  

**出口标准**：相关方认可「人只做凭证/权限/审批」与「AI 不触密」；MCP 首期范围无歧义。

---

## P0 · 枢纽躯干

**目标**：可运行的 Wails 空壳 + 对齐 FlashShell 的 MCP 接入层 + Vault/策略/审批骨架。

| 项 | 说明 | 状态 |
|----|------|------|
| 工程脚手架 | Go module、Wails、Vue3；`go-sdk` | ✅ |
| `main --mcp-stdio` | 与 FlashShell 相同早退路径 | ✅ |
| `mcp/` | HTTP（Cursor）+ Token（SHA256）+ Snippets/一键 Cursor | ✅ |
| `~/.t-nexus/mcp/` | settings / tokens / runtime / audit / servers | ✅ |
| 策略五档 + 全局 aiMode | `disabled/readonly/approval/allowlist/trusted` | ✅ |
| 审批弹窗 | UI 队列 + 超时拒绝 | ✅ |
| 示范工具 | `nexus_ping` / `list_servers` / `evaluate_skills` / `demo_mutate` | ✅ |

**出口标准**：Cursor 用 HTTP + Bearer 连上；人能签发 scoped Token；`demo_mutate` 可走审批。 → **已满足（待你本机点一次 UI 验收）**

---

## P1 · 服务器 MCP

**目标**：FlashShell 服务器相关 MCP 的可用子集 + Skills 三件套。

| 批次 | 工具 | 状态 |
|------|------|------|
| 1.1 发现/只读 | `list_servers`, `system_info`, `disk_usage`, `port_check`, `service_status`, `tail_log` | ✅ |
| 1.2 文件只读 | `sftp_list`, `sftp_read` | ✅ |
| 1.3 执行 | `ssh_exec`（+ 策略分类）, `ssh_exec_script`, `ssh_exec_multi` | ✅ |
| 1.4 写入 | `sftp_write`（含 vault 占位）, `sftp_upload` | ✅ |
| 1.5 Vault | `list_installed_services`, `save_credential`, `write_from_vault`, `install_with_secret` | ✅ |
| 1.6 Skills | `evaluate_skills`, `get_skill` + 内置/用户技能 | ✅ |

可移植 FlashShell：SSH Dial、Host Key、代理、AES 凭据模型。 → **已落地（含 SSH 出站代理）**

**出口标准**：Cursor 内 Agent 仅用 alias 完成「列机 → 探测 →（审批后）改一个配置文件」；全程无密码明文进模型上下文。
---

## P2 · 数据库 MCP

**目标**：MySQL + PostgreSQL 受控访问，安全与服务器域同级。

| 批次 | 内容 |
|------|------|
| 2.1 GUI | 数据库凭证 CRUD、测连、只读账号标记 | ✅ |
| 2.2 只读工具 | `list_databases`, `db_ping`, `db_schemas`, `db_tables`, `db_describe`, `db_query`, `db_explain` | ✅ |
| 2.3 写工具 | `db_exec` + SQL 分类 + 行数影响上限 | ✅ |
| 2.4 策略 | 库级档位、DROP/TRUNCATE 黑名单、可见域 | ✅ |
| 2.5 Skills | `db-readonly-explore`, `db-safe-dml` 等 | ✅ |

**出口标准**：只读摸库无需人盯；带 WHERE 的 DML 走审批；DROP 默认 blocked；结果集截断且脱敏。 → **实现已满足（待本机连真实库验收）**

---

## P3 · 体验与扩展

| 项 | 说明 | 状态 |
|----|------|------|
| MCP 一键配置 | UI 复制 Cursor/Claude 配置片段 | ✅ |
| 审批体验 | 风险色、预览高亮、倒计时、拒因批注、超时可配 | ✅ |
| 主密钥 | OS Keychain 派生（S2 已落地） | ✅ |
| 无头模式 | `TNEXUS_AI_MODE` 环境变量覆盖 | ✅ |
| 备份/导出 | 加密配置 zip 导出 + 导入恢复（不解密、默认不含审计） | ✅ |
| 多引擎 | Redis、SQLite（同 `db_*` 工具面） | ✅ |
| SSH 出站代理 | HTTP CONNECT / SOCKS5（设置页） | ✅ |
| 从 FlashShell 迁移 | `deploy_*` / `web_*` / runbook | 按需延后 |

---

## 明确延后 / 不做

| 项 | 说明 |
|----|------|
| 交互式 xterm 主界面 | 产品非目标 |
| YAML 任务流水线（FlashShell 任务模式） | 用 Skills/受控脚本替代；有强需求再议 |
| 云端多人审批 | 首期本机单人 |

---

## 建议实现顺序（开发周视角）

1. 文档评审签字（本周）  
2. P0 脚手架与 Vault/审批竖切（示范工具跑通）  
3. P1 只读服务器 MCP → 执行/写入 → Vault  
4. P2 数据库只读 → 数据库写入与黑名单  
5. P3 打磨与可选迁移  

每阶段结束更新本文勾选状态，并回写 [04-mcp-spec.md](04-mcp-spec.md) 与实现差异。
