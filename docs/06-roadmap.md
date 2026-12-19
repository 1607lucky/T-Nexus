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

**目标**：可运行的 Wails 空壳 + MCP 接入层 + Vault/策略/审批骨架。

| 项 | 说明 | 状态 |
|----|------|------|
| 工程脚手架 | Go module、Wails、Vue3；`go-sdk` | ✅ |
| `main --mcp-stdio` | stdio 早退路径 | ✅ |
| `mcp/` | HTTP（Cursor）+ Token（SHA256）+ Snippets/一键 Cursor | ✅ |
| `~/.t-nexus/mcp/` | settings / tokens / runtime / audit / servers | ✅ |
| 策略五档 + 全局 aiMode | `disabled/readonly/approval/allowlist/trusted` | ✅ |
| 审批弹窗 | UI 队列 + 超时拒绝 | ✅ |
| 示范工具 | `nexus_ping` / `list_servers` / `evaluate_skills` / `demo_mutate` | ✅ |

**出口标准**：Cursor 用 HTTP + Bearer 连上；人能签发 scoped Token；`demo_mutate` 可走审批。 → **已满足**

---

## P1 · 服务器 MCP

**目标**：服务器相关 MCP 的可用子集 + Skills 三件套。

| 批次 | 工具 | 状态 |
|------|------|------|
| 1.1 发现/只读 | `list_servers`, `system_info`, `disk_usage`, `port_check`, `service_status`, `tail_log` | ✅ |
| 1.2 文件只读 | `sftp_list`, `sftp_read` | ✅ |
| 1.3 执行 | `ssh_exec`（+ 策略分类）, `ssh_exec_script`, `ssh_exec_multi` | ✅ |
| 1.4 写入 | `sftp_write`（含 vault 占位）, `sftp_upload` | ✅ |
| 1.5 Vault | `list_installed_services`, `save_credential`, `write_from_vault`, `install_with_secret` | ✅ |
| 1.6 Skills | `evaluate_skills`, `get_skill` + 内置/用户技能 | ✅ |

可落地：SSH Dial、Host Key、代理、AES 凭据模型。 → **已落地（含 SSH 出站代理）**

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

**出口标准**：只读摸库无需人盯；带 WHERE 的 DML 走审批；DROP 默认 blocked；结果集截断且脱敏。 → **已满足**

---

## P3 · 体验与扩展

| 项 | 说明 | 状态 |
|----|------|------|
| MCP 一键配置 | UI 复制 Cursor/Claude 配置片段 | ✅ |
| 审批体验 | 风险色、预览高亮、倒计时、拒因批注、超时可配 | ✅ |
| 主密钥 | OS Keychain 派生（S2 已落地） | ✅ |
| 无头模式 | `TNEXUS_AI_MODE` 环境变量覆盖 | ✅ |
| 备份/导出 | 加密配置 zip 导出/导入（含远程审核等）、提醒、本机/S3 自动备份与 S3 一键恢复、独立备份页 | ✅ |
| 多引擎 | Redis、SQLite（同 `db_*` 工具面）+ 数据库 SSH 隧道 | ✅ |
| SSH 出站代理与跳板机 | HTTP CONNECT / SOCKS5（设置页）+ 服务器跳板机（ProxyJump） | ✅ |
| 内置 AI | 多模型档案切换、流式工具调用、Token 用量统计、会话 Markdown 导出 | ✅ |
| 流水线进阶 | 失败阶段续跑（Resume）、数据库任务节点（`db`）、定时与补跑 | ✅ |
| Vault 到期提醒 | 凭据到期日管理与通知中心提前 14 天提醒 | ✅ |
| 后续迁移 | `deploy_*` / `web_*` / runbook | 按需延后；发布类场景先用流水线模板 + 人工卡点 |
| mcp 拆包 | 域逻辑进子包、`Service` 作门面；见 [08-engineering.md](08-engineering.md) | ✅ |

---

## P3.1 · 治理与可观测 ✅

| 项 | 说明 | 状态 |
|----|------|------|
| 工具 annotations | 只读 / 破坏性 / 幂等提示 + 中文 `title`，客户端二次确认更准确 | ✅ |
| 工具目录页 | 「MCP 接入」查看 AI 可用工具面、风险档与作用域 | ✅ |
| 审计实时流 | `audit:appended` 推送到界面，不再手动刷新 | ✅ |
| 审计统计 | 按天数聚合总调用 / 放行 / 审批 / 拒绝 / 平均耗时，附高频工具、拒绝原因、每日趋势 | ✅ |
| Token 用量 | 累计调用、今日次数、最后使用；`usage.yaml` 支撑日配额 | ✅ |
| 审批限时记忆 | 非高危同类操作在有效期内免问；按操作哈希匹配，不保留明文，高危及流水线不写入 | ✅ |
| 速率与配额 | 每 Token 每分钟上限 + 每日调用上限，超限 `[blocked]` 并通知 | ✅ |
| 通知中心 | 审批积压/超时、危险拦截、流水线失败、限流；铃铛角标 + 抽屉，按 key 节流 | ✅ |
| 流水线定时 | cron（五段式，周 0-7）+ 时区 + 触发预览；只能人设，AI 改定义即停用 | ✅ |
| 并发约束 | 同一流水线互斥（界面 / AI / 定时一致）+ 全局并发上限 | ✅ |
| MCP Resources | `tnexus://skills` / `tnexus://skills/{name}`，客户端原生浏览技能 | ✅ |
| 长任务进度 | `notifications/progress` 阶段上报 + 2s 心跳兜底 | ✅ |
| 开机自启 | 设置页一键注册登录自启（macOS 13+ 走系统登录项 SMAppService，会触发「登录项已添加」通知并在系统设置里可见；老系统退回 LaunchAgent；Windows HKCU Run / Linux autostart），定时任务不再依赖记得手动打开应用 | ✅ |
| 单实例保护 | 同一用户只跑一个桌面实例：Windows 用命名互斥量 `Local\T-Nexus.SingleInstance`（重复启动会激活已有窗口），macOS/Linux 用配置目录 `app.lock` 的 flock；自动更新重启留 3 秒重试窗口，避免旧进程未退净导致新版本起不来；调试可用 `TNEXUS_ALLOW_MULTI=1` 关闭 | ✅ |

实现细节见 [04-mcp-spec.md §6](04-mcp-spec.md)；单测见 `mcp/governance_test.go`。

---

## P4 · 远程审核（Web） ✅

| 项 | 说明 | 状态 |
|----|------|------|
| 多用户登录 | 账号密码 + WebAuthn；独立会话，与 MCP Token 分离 | ✅ |
| 远程审批 | 列表/详情/放行拒绝；同类批量；与桌面同一 ApprovalHub | ✅ |
| 流水线卡点 | 远程确认 continue/reject（含变量） | ✅ |
| Webhook 通知 | 待审批/卡点时 POST 用户配置的通知地址；桌面可测推 | ✅ |
| 只读态势 | 概览 + 审计摘要；本机锁定时只读、不可放行 | ✅ |
| 自助与会话 | Web 改通知/改密；会话吊销；桌面可踢下线 | ✅ |
| 实时推送 | SSE + 轮询兜底 | ✅ |
| 反代友好 | 独立端口；文档含 Nginx 示例 | ✅ |

详见 [07-web-console.md](07-web-console.md)。

---

## 明确延后 / 不做

| 项 | 说明 |
|----|------|
| 交互式 xterm 主界面 | 产品非目标 |
| 内置公网穿透 / 云中继 | 由用户自备反向代理 |

---

## 建议实现顺序（开发周视角）

1. 文档评审签字（本周）  
2. P0 脚手架与 Vault/审批竖切（示范工具跑通）  
3. P1 只读服务器 MCP → 执行/写入 → Vault  
4. P2 数据库只读 → 数据库写入与黑名单  
5. P3 打磨与可选迁移  

每阶段结束更新本文勾选状态，并回写 [04-mcp-spec.md](04-mcp-spec.md) 与实现差异。
