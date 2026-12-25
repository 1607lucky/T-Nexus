# T-Nexus Agent 约定

本文档是**跨 AI 编辑器**的项目约定权威来源（Cursor / Codex / Claude Code / Copilot / Windsurf / 其它会读 `AGENTS.md` 的工具均应遵循）。改代码前先读本文件。

## 规则维护（强制）

- **以后新增或修改的项目规则，必须写入本文件（`AGENTS.md`）**，不能只写在某一编辑器私有目录（如仅 `.cursor/rules/`、仅 `.github/copilot-instructions.md`、仅 `CLAUDE.md`）。
- 若某编辑器需要本地镜像（例如 Cursor 的 `.cursor/rules/*.mdc`），只允许放**简短摘要 + 指向本文件**，完整条文以 `AGENTS.md` 为准，避免多处全文拷贝后漂移。
- 用户口头约定「写进规则 / 所有 AI 都要遵守」时：默认更新 `AGENTS.md`；需要 Cursor 常驻提醒时可同步加一条指向本文件的 alwaysApply 规则。

## 工程化（摘要）

- 日常自检：`make check`（对齐 CI 的 gofmt/vet/build/race + 工具文档契约 + webstatic）。
- 开发：`./dev.sh` **不写回**版本文件；发布/打包才 `--apply`。
- 包拆分与绑定约定见 [`docs/08-engineering.md`](docs/08-engineering.md)。
- 前端只通过 `frontend/src/api/bindings.js` 触达 wailsjs；勿在组件里直接生成目录。

## 前端体积与拆分（强制）

页面文件不是「能跑就行」的容器。单个 `.vue` / `.js` 超过 600 行说明它在承担多个改动理由，
超过 800 行直接视为不合格——`sh scripts/check-file-size.sh` 会拦（CI 同规则）。

- **拆分按职责，不按代码顺序**：纯函数进 `frontend/src/utils/`（配 `*.test.js`）；一组相关的
  ref + 动作进 `frontend/src/composables/use*.js`；只吃 props / 只发 emit 的进
  `frontend/src/components/<域>/`；`views/*.vue` 只做装配。
- **纯逻辑必须可测**：事件归因、消息归并、格式转换这类判断抽成无副作用函数，用 Vitest 覆盖，
  不要靠「点一遍页面」验证。
- **展示组件不碰 `api/app`**：数据从 composable 或页面传下去，组件只负责渲染与发事件。
- **样式不抄第二份**：多页复用的排版（如 Markdown）收口到 `styles/` + 共用组件，禁止各页复制 `:deep()`。
- 参照实现：`BuiltinAIView.vue`（2681 → 715 → 458 行）＋ `components/builtin-ai/`、`composables/useBuiltinAI*.js`、
  `utils/builtinAi*.js`；同批拆完的还有 `AuditView` / `BackupView` / `themePresets` / `sqlPreview`，
  细节与规模对照见 [`docs/08-engineering.md`](docs/08-engineering.md) §3.1。

## 前端视觉与动效（设计工程约定 · 对齐 T-Nexus IDE）

UI 工艺与交互质量是一等需求，与功能同等重要。动效不是装饰，是「让界面确认听见了操作」。改视觉或交互样式前先读本节。

### 视觉设计体系（JetBrains New UI）

- **双主题色板唯一来源**：桌面端在 `frontend/src/styles/design-system.css`、远程审核控制台在 `mcp/webstatic/dist/tokens.css` 统一维护 JetBrains New UI Dark / Light 双色板：
  - **Dark**：主工作区 `#1e1f22`、侧栏/卡片 `#2b2d30`、悬停 `#393b40`、选中 `#43454a`、强调色 `#3574f0`、文字 `#dfe1e5` / `#a8abb0` / `#787c80`、语义色 `#57965c` / `#db5c5c` / `#d6ae58`。
  - **Light**：主工作区 `#ffffff`、侧栏/卡片 `#f7f8fa`、悬停 `#e9ebee`、选中 `#dde0e4`、强调色 `#3574f0`、文字 `#1f2328` / `#5c616e` / `#8c919c`。
- **默认主题**：默认跟随系统（`system`）+ 默认海蓝强调色（`blue` / `#3574f0`），桌面与远程审核控制台保持一致；窗口底色与首屏防闪脚本同步对齐 `#1e1f22` / `#ffffff`。
- **纯平克制**：主工作区与侧栏保持实色与 1px 清晰边界，不堆砌氛围光晕、背景网格与多余浮层投影；统一 `6px` 透明轨道细滚动条；数值/端口/时间统一使用等宽字体与 `tabular-nums`。

### 控件与输入安全

- **禁止丑陋原生表单控件**：禁止使用原生 `<select>`（统一用 Element Plus `el-select` / 分段器）；禁止暴露 `<input type="number">` 原生上下微调箭头（通过 CSS 隐藏 spin-button 或改用数值输入组件）。
- **CJK / IME 输入法组合态守卫**：所有响应 `Enter` 提交/确认/重命名/跳转的 `@keydown.enter` 处理器必须守卫 `if (e.isComposing || e.keyCode === 229) return`，避免中文/日文/韩文选词回车误触发。
- **诚实禁用态**：运行中或条件不满足而不可编辑的控件必须明确 `disabled` 并附带清晰提示说明原因。
- **评审输出格式**：UI / 交互审查统一输出单张 Markdown 表格（`Before | After | Why`），每行一个问题。

### 动效预算与物理反馈

- **令牌唯一来源**：缓动/时长只在 `frontend/src/styles/design-system.css` 的 `--ease-*` / `--dur-*` 定义，业务样式与组件（含 Element Plus 桥接）只引用，不另写 `cubic-bezier` 或裸 `0.15s`。
- **曲线语义**：进入/出现用 `--ease-out`，退出/消失用 `--ease-in`，屏幕内位移用 `--ease-in-out`，抽屉用 `--ease-drawer`。禁止在进入动画上用 `ease-in`（起手慢，界面发木）。
- **时长**：按下反馈 `--dur-press`；悬停/小气泡 `--dur-fast`；弹窗与抽屉 `--dur` / `--dur-drawer`。通用 UI 动效 < 300ms，退出要比进入更快。
- **只动 `transform` / `opacity`**：禁止过渡 `width` / `height` / `top` / `margin` / `all`；需要表达体量用 `scale`，需要位移用 `translate`。
- **不做 `scale(0)`**：从 `scale(0.96~0.98)` + `opacity: 0` 起，任何东西都不会凭空出现。
- **高频动作不加动效**：切页、命令面板开合、列表键盘高亮一律即时，不加淡入/延迟。
- **按下必须有反馈**：可点元素 `:active { transform: scale(0.97~0.99) }`（禁用/加载态除外）。
- **弹层 origin 跟随触发器**，弹窗（Dialog / MessageBox）保持居中。
- **`prefers-reduced-motion: reduce`** 下保留透明度与颜色过渡，去掉位移与缩放。
- Element Plus 的弹层/按钮动效统一在 `frontend/src/styles/design-bridge.css` 覆写，不在业务页里补丁式改。

## 内置 AI（OpenAI 兼容协议）

- T-Nexus 支持配置 **OpenAI 兼容** 的 `baseURL` / API Key / 模型，启用后提供本机「内置 AI」对话。
- **边界**：内置 AI 是相对外部编辑器 MCP（Cursor / Claude 等）的**增量**，不替换 HTTP/stdio 主通道；两边可同时用。
- 工具调用走与 MCP **同一套**策略、审批、脱敏；不另造特权通道。审批/审计来源记为「内置 AI」。
- API Key 必须加密落盘；对话审计只记 model 与 baseURL **主机名**（不记完整 Key）。
- 实现入口：`mcp/builtinai/`（设置、兼容客户端、`RunChat`/`AgentHost`）、`mcp/builtin_ai_facade.go`、`mcp/builtin_agent.go`；界面「内置 AI」。

## 远程审核（Web 控制台）

- 桌面进程仍是**唯一执行与凭据平面**；Web 只做人审与只读态势，**不**解密 Vault、不直接 SSH/连库。
- 与 MCP Agent 通道分离：独立端口与会话，**禁止**用 MCP Bearer Token 登录 Web。
- 能力：多用户账号密码 + WebAuthn；审批队列（含同类批量）；流水线人工卡点；只读态势/审计摘要；待办时 **Webhook** 推送到用户配置的通知地址（文案写「通知地址」，不绑某一家推送服务）；SSE 实时推送；Web 自助改通知/改密与会话吊销。本机锁定时 Web 可看队列，放行/卡点须桌面解锁。
- 公网暴露由用户自备反向代理（见 `docs/07-web-console.md` Nginx 示例）；产品可绑本机或局域网。审计来源记为「远程审核」。
- 实现入口：`mcp/web/`（设置、通知、通行密钥、推送、路由与全部 HTTP handler 含 SSE）、`mcp/web_facade.go`、`mcp/web_*.go`、`mcp/webstatic/`；桌面「远程审核」设置页。SSH 池：`mcp/sshpool`（含 WithRetry）。

## 用户可见文案（产品中性 · 强制）

界面、Tooltip、Toast、对话框、空态、页头说明、表单标签、输入框 placeholder、帮助说明等**用户可见文案**：

- **短、中性、产品向**：一句话能说清就不要堆协议名、厂商名、实现细节。
- **禁止厂商/云口吻**：不要在 UI 里写某家云、某款编辑器、某协议商品名当卖点（例：勿把「OpenAI」「ChatGPT」「Claude」写进页头/空态/设置说明）。技术配置可用中性说法，如「兼容 /v1」「接口地址」「模型」「API Key」。
- **禁止平台名与底层 API**：见下方「跨平台」条文（`Mac` / `Windows` / `caffeinate` 等）。
- 代码注释、本文件、提交说明可以谈厂商与平台；**产品 UI 不可以**。

```
❌ 配置 OpenAI 兼容协议模型后，可在本机直接对话…
❌ 请先填写 OpenAI 兼容接口
✅ 本机对话助手 · 工具调用走策略与审批
✅ 尚未启用。请先到「模型设置」配置接口并开启。
```

## 跨平台（macOS + Windows）

T-Nexus 是 Go + Wails 桌面应用，**正式产品面同时覆盖 macOS 与 Windows**。

### 实现

- 涉及「防睡眠、开机自启、托盘/菜单、路径、文件对话框、快捷键、主题、更新安装」等 **OS 能力**时：
  - **两边都要实现**（可用 `//go:build darwin` / `windows` 分文件，不得只交付一边）。
  - 非目标平台用 stub 返回可读中文错误，禁止 silent no-op 假装成功。
- 持久化开关语义跨平台一致（例：`preventSleep` 开启即阻止空闲睡眠，退出应用解除，设置可落盘恢复）。
- 改同类能力时同步改 darwin + windows + stub + UI，不要只修当前开发机系统。

防睡眠实现参考（**仅代码内部**，勿写入用户文案）：

| 平台 | 文件 |
|---|---|
| macOS | `app/prevent_sleep_darwin.go`（caffeinate） |
| Windows | `app/prevent_sleep_windows.go`（SetThreadExecutionState） |
| 其它 | `app/prevent_sleep_stub.go` |
| API | `GetPreventSleep` / `SetPreventSleep` |

### 用户可见文案（跨平台部分）

除上文「用户可见文案（产品中性）」外，跨平台相关文案还须：

- **禁止**出现：`Mac` / `macOS` / `Windows` / `Win` / `Darwin`，以及 `caffeinate`、`SetThreadExecutionState` 等实现细节。
- **使用中性说法**：如「系统」「本机」「空闲睡眠」「退出应用后自动解除」。
- 错误提示同样中性：写「当前系统暂不支持防止睡眠」，不要点名某一边平台。

```
❌ 开启后阻止 Mac 空闲睡眠（caffeinate）
❌ macOS: … / Windows: …
✅ 开启后阻止系统空闲睡眠，避免定时或长时间流水线被打断；退出应用后自动解除
```

### 禁止与自检

- 禁止「先做一边、另一边以后再说」却合入可发布代码。
- 禁止共用文件里直接调单平台 API 却不加 build tag。
- 禁止用户文案点名平台或底层 API。
- 自检：另一边 OS 上会不会失效/谎报成功？文案去掉平台名后用户是否仍能看懂？
