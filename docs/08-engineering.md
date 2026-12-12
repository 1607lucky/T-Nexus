# 08 · 工程化约定

> 与 [AGENTS.md](../AGENTS.md) 互补：本文管「怎么拆、怎么检、怎么发」，产品规则仍以 AGENTS 为准。

## 1. 包边界

目标：消化 `mcp` 上帝包。`Service` 仍作对外门面；域逻辑进子包，门面只做委托。

| 包 | 状态 | 说明 |
|----|------|------|
| `mcp/paging` | ✅ | 列表分页与关键词过滤 |
| `mcp/policy` | ✅ | 策略档位纯函数 |
| `mcp/webstatic` | ✅ | 远程审核静态页 embed |
| `mcp/storekit` | ✅ | 配置目录 / 原子写 / 加密落盘 / 路径与传输上限 |
| `mcp/s3` | ✅ | 对象存储客户端；`mcp/s3_facade.go` 委托 |
| `app/vaultguard` | ✅ | 锁定时拒绝的 Wails 方法清单 |
| `mcp/pipeline` | ✅ | 定义 / cron / 补偿 / 调度 / 基线 / 卡点 / 运行落盘 / 阶段编排 / 远程任务 / 审批预览 / 运行助手 / Normalize / RetryAttempts / YAML 文档 / **UpsertInList·RemoveFromList** / 阶段循环与任务回写 |
| `mcp/sshpool` | ✅ | SSH 客户端缓存池 + `WithRetry`（拨号回调由 mcp 提供） |
| `mcp/web` | ✅ | 设置 / 通知 / SSE hub / 会话用户 / 通行密钥·推送 / 路由表 / 审计行 / **全部 HTTP handler（含 SSE，Host）** |
| `mcp/builtinai` | ✅ | 设置 / 客户端 / 会话 / Runtime / 助手叶子 / **`RunChat`（`AgentHost`）** / **`CallLocalTool` 内存 MCP** |
| `mcp/approve` | ✅ | 审批队列 Hub / 记忆 / intent 解析 / 批量决议；`Pipeline` 预览以 `any` 承载；`mcp/approval_facade.go` 委托 |
| `mcp/audit` | ✅ | 审计 jsonl 落盘 / 查询筛选 / 导出 / 轮转归档 / 统计 / **参数脱敏**；`mcp/audit_facade.go` 委托 |
| `mcp/token` | ✅ | 作用域令牌签发与 CIDR 校验 / 可见范围；`mcp/token_facade.go` 委托 |
| `mcp/sensitive` | ✅ | 出口脱敏规则（内置+用户）/ 捕获库 / 假阳性；`mcp/sensitive_facade.go` 委托 |
| `mcp/vault` | ✅ | 服务凭据库加解密落盘；`mcp/vault_facade.go` 委托 |
| `mcp/knowledge` | ✅ | 内置/用户技能、匹配评估、导入导出 / **技能市场策展与 URL 安装** |
| `mcp/backup` | ✅ | 配置 zip 导出/导入、命名 / **自动备份目标校验·本机列表与裁剪**；S3 上传编排仍在 mcp |
| `mcp/database` | ✅ | 登记 YAML / 引擎归一 / 公开视图 / 指纹·DSN / AI 权限 / 连接池（`Pool`+`ConnHost`）/ 工具硬拦截 / **`PrepareSave`**；连接池·Token 副作用仍在 mcp |
| `mcp/proxysettings` | ✅ | 出站代理配置加解密与公开视图 |
| `mcp/servers` | ✅ | 服务器登记 YAML / 公开视图 / SSH 凭据与代理拨号 / **`PrepareSave`**；SSH 池与引用重命名仍在 mcp |
| `mcp/security` | ✅ | 出站白名单判定 / **`CheckOutbound`**、严重命令审批提示、读后照抄缓冲；自定义危险词仍挂 Service |
| `mcp/ratelimit` | ✅ | Token 日配额用量与滑动窗口限流 / **`Check` 判定**；通知节流仍挂 Service |
| `mcp/toolschema` | ✅ | MCP 工具入参 schema 放宽与解码 |
| `mcp/mcpserver` | ✅ | MCP Server 工作流说明文案 |
| `mcp/notify` | ✅ | 应用内通知落盘与列表；节流推送仍挂 Service（`notify_facade.go`） |
| `mcp/settings` | ✅ | 全局设置 YAML 读写与默认值；运行时应用仍在 mcp |
| `mcp/gate` | ✅ | Verdict / Needs、工具分类、AI 模式 / AssessRisk / 主机硬拦截 / 审批动因 / 准入叶子 / 审批结果映射；DB 硬拦截在 `database`；Service 串配额与 Hub |
| `mcp/guidance` | ✅ | 客户端操作规则正文、状态检测与文件写入；接入编排仍在 mcp |
| `mcp/clients` | ✅ | Cursor / Claude / Qoder 配置路径、JSON 读写、接入探测；Install/Uninstall 编排仍在 mcp |

原则：

1. 先抽**无 Service 字段依赖**的叶子（上表 ✅ 包）。
2. 强耦合域：类型、纯逻辑与存储进子包，运行时经 facade 委托；禁止子包 import `mcp`（防环）。
3. 对外类型用别名稳定 API：`type S3Storage = s3.S3Storage`。
4. 叶子域与可抽纯逻辑已收口。仍挂 `Service` 的主要是：生命周期（HTTP/stdio/janitor）、工具注册与 `runTool`/`gate` 编排、SSH/DB/S3 连接副作用、Web Host。
5. **刻意不做**：把 `tools_*.go` 整包迁出、再开一轮「全面掏空 Service」——需造大 Host，收益有限。
6. 新代码优先直接 import 子包；`*_facade.go` 只保留对外 API 别名与编排，避免继续堆同名转发。

## 2. 本地与 CI

| 命令 | 用途 |
|------|------|
| `make check` | 对齐 CI go-check：gofmt / vet / build / race 测 / 工具契约 / webstatic |
| `make test` | 同 CI 范围的 `-race` 单测（不含 `app` GUI） |
| `make docs-check` | `scripts/check-mcp-tools.sh` |
| `make webstatic-check` | embed 必备文件 |
| `make frontend-lint` | 前端 ESLint |
| `make frontend-size` | 前端单文件体积护栏（> 800 行失败） |
| `./dev.sh` | **只读**版本号，不写回 json |
| `./build.sh` / `package-dmg.sh` | 发布路径，`--apply` 同步版本 |

## 3. 前端绑定

- 唯一允许 `import` wailsjs 的地方：`frontend/src/api/bindings.js`
- 组件只调 `api/app` 或领域模块（`servers` / `databases` / `s3`）
- Wails 生成物在 `frontend/wailsjs/`；改 Go 导出后由 `wails generate/dev` 刷新，不要手改生成文件后当源码长期维护

### 3.1 页面体积与拆分（强制）

一个页面文件一旦同时承担「模板 + 状态机 + 交互细节 + 样式」，改一处就要读两千行，评审、测试、回滚都不可控。
因此前端按体积设硬上限，由 `scripts/check-file-size.sh` 把关：

| 行数 | 结果 |
|------|------|
| ≤ 600 | 正常 |
| 600 ~ 800 | 警告：PR 里写明后续拆分计划 |
| > 800 | 失败：必须先拆再提交 |

拆分按**职责**切，不按代码顺序切：

| 层 | 位置 | 放什么 |
|----|------|--------|
| 纯逻辑 | `frontend/src/utils/*.js`（配 `*.test.js`） | 事件归因、消息归并、格式转换等无副作用函数；用 Vitest 覆盖 |
| 有状态逻辑 | `frontend/src/composables/use*.js` | 一组相关的 ref + 动作（如会话列表、流式缓冲、待发队列） |
| 展示 | `frontend/src/components/<域>/*.vue` | 只吃 props、只发 emit，不直接调 `api/app` |
| 页面 | `frontend/src/views/*.vue` | 只做装配：接 composables、串事件、摆布局 |

参照实现：`BuiltinAIView.vue`（原 2681 行 → 715 行 → 458 行）拆成 `components/builtin-ai/`（11 个展示组件）
+ `composables/useBuiltinAI*.js`（9 个状态模块）+ `utils/builtinAiEvents|Messages|Page.js`（纯逻辑，82 条单测）。

同类拆法（页面壳只装配，判断进 utils 并配单测）：

| 页面 | 原行数 | 现行数 | 纯逻辑（单测） | 有状态 | 展示 |
|------|--------|--------|----------------|--------|------|
| `BackupView.vue` | 686 | 107 | `utils/backupDigest.js`（34） | `useBackupSettings` | `components/backup/` |
| `AuditView.vue` | 679 | 154 | `utils/auditDigest.js`（60） | `useAuditLog`（统计 / 列表两支） | `components/audit/` |
| `BuiltinAIView.vue` | 721 | 458 | `utils/builtinAiPage.js`（42） | `useBuiltinAIPage` | `components/builtin-ai/` |

工具层同样按职责拆，入口文件只做 re-export / 策略选择：

- `utils/themePresets.js`（774 → 40 行）→ `utils/theme/`：`accents` / `terminal`（数据）、`colorMix`（纯算术）、`fonts`、`accent`（落 DOM）、`terminalTheme`
- `utils/sqlPreview.js`（772 → 65 行）→ `utils/preview/`：`escape`、`sql`、`shell`；入口只按「DB 工具 + 像不像 SQL」选形态（46 条单测）

同一规则也适用于「同一段样式抄第二遍」：Markdown 排版这类会被多页复用的呈现，统一放
`frontend/src/styles/markdown.css` + `components/ui/MarkdownBody.vue`，业务页不再各写一份 `:deep()`。

```bash
sh scripts/check-file-size.sh   # 本地先跑，CI 同样会拦
```

## 4. 远程审核静态页

见 `mcp/webstatic/README.md`。产物入库供 `go:embed`；改完跑 `make webstatic-check`。

## 5. 文档契约

新增 / 改名 MCP 工具后必须回写 [04-mcp-spec.md](04-mcp-spec.md)，否则 `make docs-check` / CI 失败。

## 6. 拆包辅助

- `scripts/split-mcp-domain.py`：叶子域迁移动（注意迁完后手写 facade，勿被脚本空白覆盖）
- 新域测试：需要加密落盘时用 `TNEXUS_FORCE_FILE_KEYRING` + `crypto.InitVault`
