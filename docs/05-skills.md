# 05 · Skills 库

## 1. 定位

Skills 是给 Agent 的**可检索操作手册**：何时用哪类 MCP、如何避免踩安全红线、某类任务的标准步骤。  
T-Nexus 把 Skills 提升为一等能力：内置库 + 用户扩展目录 + MCP 元工具拉取。

人维护 Skills 内容与启用状态；AI 在任务前 `evaluate_skills` → `get_skill`，而不是臆造危险流程。

## 2. 目录与格式

```text
# 内置（随应用分发）
<app>/skills/
  ssh-readonly-probe/SKILL.md
  install-with-secret/SKILL.md
  db-readonly-explore/SKILL.md
  db-safe-dml/SKILL.md
  ...

# 用户（可覆盖同名或追加）
~/.t-nexus/mcp/skills-user/
  my-company-runbook/SKILL.md
```

### SKILL.md 建议结构

```markdown
---
name: db-readonly-explore
description: 在授权数据库上做只读摸底
triggers:
  - 查表结构
  - 看看有哪些库
  - schema
source: builtin
risk: low
---

# 数据库只读摸底

## 何时使用
...

## 步骤
1. list_databases
2. db_ping
3. db_schemas / db_tables / db_describe
4. db_query 带 LIMIT

## 禁止
- 使用 db_exec
- 要求用户粘贴密码
```

Frontmatter 字段：

| 字段 | 说明 |
|------|------|
| `name` | 与目录名一致；仅 `[A-Za-z0-9._-]` |
| `description` | 短描述（`evaluate_skills` 目录/匹配展示） |
| `triggers` | 触发词列表（`evaluate_skills` 命中） |
| `source` | `builtin` / `user` |
| `risk` | `low` / `medium` / `high`（提示用） |

## 3. MCP 工作流（循序披露）

```text
用户任务
  → evaluate_skills(prompt)     # 第1层：匹配摘要（默认最多 5 条）；prompt 留空则返回短目录
  → 选 1～2 个 name
  → get_skill(name, outline)    # 第2层：frontmatter + 标题提纲
  → 确认相关后
  → get_skill(name, full)       # 第3层：完整正文（每次一个）
  → 按手册调用业务 MCP
```

规则：

- 技能发现只保留 `evaluate_skills` 一个入口（不再提供 `list_skills`）。  
- 禁止对多个技能连续 `detail=full` 灌进上下文。  
- `evaluate_skills` / `get_skill(outline)` **不操作**服务器或数据库。  
- `save_skill` / `delete_skill`：可维护用户技能；不可改写/删除内置名。  
- 单技能正文上限 64 KiB。

## 4. 首期内置 Skills 清单（建议）

| name | 用途 |
|------|------|
| `server-first-contact` | 新机器：list → system_info → disk/port |
| `ssh-change-with-approval` | 改动型 ssh_exec：intent、少而准、忌破坏命令 |
| `sftp-config-with-vault` | 配置文件用 vault 占位写入 |
| `install-with-secret` | 禁止自造密码；走 install_with_secret |
| `db-readonly-explore` | 只读摸库标准路径 |
| `db-safe-dml` | DML 必须 WHERE、看 rows affected、填 intent |
| `windows-vs-linux` | 按 os 选命令 |
| `redacted-means-ok` | 解释 REDACTED，勿索要明文 |

## 5. 与 FlashShell Skills 的关系

若 FlashShell 侧已有 Skills 目录与触发逻辑，T-Nexus 应：

- 保持元工具三件套同名同语义；  
- 迁移通用 Skills，删除「依赖人交互终端」的篇章；  
- 新增数据库专用 Skills。

## 6. 人在 UI 中的操作

- 浏览内置 / 用户 Skills  
- 新建 / 编辑 / 删除用户 Skills（与 MCP `save_skill` / `delete_skill` 同一目录）  
- 内置 Skills 只读

人**不需要**通过 Shell 教 AI 一步步敲命令；把正确流程写进 Skills，审批高危步骤即可。
