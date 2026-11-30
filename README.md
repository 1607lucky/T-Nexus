# T-Nexus

**AI Agent 操作枢纽** —— 为人机协作运维打造的本机 MCP 躯干。

> 人只做三件事：**登记凭证 · 配置权限 · 审批操作**。  
> AI 通过 MCP 安全地操作服务器与数据库，**永远拿不到密码明文**。

---

## 定位

| 维度 | T-Nexus |
|:--|:--|
| 核心用户 | AI Agent（经 MCP 操作） |
| 人的职责 | 登记凭证、配置权限、审批操作 |
| 交互终端 | **不提供**给人用的交互 Shell |
| 能力出口 | **MCP 一等公民** + Skills 库 + 服务器/数据库工具面 |
| 技术底座 | Go + Wails v2 + Vue 3 |
| MCP 接入 | Cursor→HTTP；CLI→`--mcp-stdio`（见 docs/04） |

T-Nexus 不是又一个 SSH 客户端，而是本机 **AI Agent 操作枢纽**：加密凭据 + 策略引擎 + 审批队列 + 审计 + MCP，并覆盖**数据库 MCP**。

---

## 文档索引

| 文档 | 内容 |
|------|------|
| [docs/01-overview.md](docs/01-overview.md) | 产品愿景、角色分工、设计原则 |
| [docs/02-architecture.md](docs/02-architecture.md) | 技术架构、目录规划 |
| [docs/03-security.md](docs/03-security.md) | 凭据安全、脱敏、策略、审批、审计 |
| [docs/04-mcp-spec.md](docs/04-mcp-spec.md) | MCP 接入方式、服务器 MCP、数据库 MCP |
| [docs/05-skills.md](docs/05-skills.md) | Skills 库设计与工作流 |
| [docs/06-roadmap.md](docs/06-roadmap.md) | 分阶段实施路线 |

---

## 技术架构

| 层 | 技术选型 | 职责 |
|:---|:---|:---|
| 桌面壳 | **Go 1.23+** · [Wails v2](https://wails.io) | 原生窗口、MCP HTTP、审批弹窗 |
| 人用 UI | **Vue 3** · Element Plus · Vite | 左轨导航 + 凭证 / 策略 / 审批 / 审计 / 外观（主题令牌） |
| Agent 出口 | `mcp/` · Streamable HTTP + `--mcp-stdio` | 工具面、策略、Token、Skills |
| 数据层 | YAML · `~/.t-nexus/` | 服务器、数据库、Vault、审计 |

---

## 平台支持

| 平台 | 状态 | 构建产物 |
|:---|:---:|:---|
| Windows | ✅ | `T-Nexus.exe` / NSIS 安装包 |
| macOS | ✅ | `T-Nexus.app` |
| Linux | ✅ | `T-Nexus` 可执行文件 |

构建产物位于 `build/bin/`（由 `wails build` 产出）。

---

## 快速启航

### 开发者：本地构建

**环境要求：** Go `1.23+` · Node.js `16+`（推荐 20）· [Wails CLI v2](https://wails.io/docs/gettingstarted/installation)

若本机 Go 安装在自定义路径（例如 `~/sdk/go1.23.0`），请先加入 `PATH`：

```bash
export PATH="$HOME/sdk/go1.23.0/bin:$PATH"
export GOROOT="$HOME/sdk/go1.23.0"
```

```bash
# 安装 Wails CLI（与 go.mod 的 wails v2.11.0 对齐；勿用 @latest，以免要求更高 Go）
go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0

# 克隆 & 依赖
git clone <本仓库地址>
cd T-Nexus
cd frontend && npm install && cd ..
go mod tidy

# 开发（热重载）/ 发布构建
wails dev
wails build
```

也可使用脚本 / Make（内部同样调用 `wails`）：

```bash
./dev.sh          # 等同 wails dev
./build.sh        # 等同 wails build（先 npm install）
make dev
make build
```

版本号不需要手改：脚本按 `APP_VERSION` > 最近的 git tag（如 `v0.2.0`）> `wails.json` 的顺序解析，
自动同步 `wails.json`、前端 `package.json` 并通过 ldflags 注入程序；发布只需打 tag，`make version` 可随时查看解析结果。
直接用 `wails build` 不经过脚本时版本为 `v0.0.0-dev`，需要正确版本号的构建请用 `./build.sh` / `make build`。

构建产物位于 `build/bin/`（macOS 为 `T-Nexus.app`）。

### GitHub 流水线发版（macOS arm64 + Windows amd64）

推送 `v*` tag 后，Actions 会构建并发布到 GitHub Releases（DMG / EXE）。推荐：

```bash
# 默认推到 origin；若 GitHub 远程叫 github：REMOTE=github ./tools/bump-tag.sh
./tools/bump-tag.sh            # 在最新 v* 上 patch +1，打 tag 并推送
./tools/bump-tag.sh v0.2.13    # 指定版本
```

本地手动打包装仍可用 `scripts/release-dmg.sh` / `scripts/release-windows.ps1`（OSS 升级清单路径不变）。

stdio MCP 旁路：

```bash
# macOS 打包后：
./build/bin/T-Nexus.app/Contents/MacOS/T-Nexus --mcp-stdio
# 其它平台二进制：
./build/bin/T-Nexus --mcp-stdio
```

### 全局数据目录

```text
~/.t-nexus/
└── mcp/
    ├── settings.yaml     # MCP 开关、端口、aiMode…
    ├── tokens.yaml       # scoped Token（仅 SHA256）
    ├── servers.yaml      # 服务器元数据
    ├── audit.jsonl       # 审计
    └── runtime.json      # 运行中 HTTP 端口（不落 Token 明文）
```

可用环境变量 `TNEXUS_CONFIG_HOME` 覆盖根目录。

---

## 项目结构

```text
T-Nexus/
├── app/              # Wails 绑定：MCP / 凭证 / 审批 API
├── mcp/              # MCP Server、策略、Token、审批、审计
├── data/             # 配置主目录
├── frontend/         # Vue 3 UI（wailsjs/ 为绑定）
├── docs/             # 产品与设计文档
├── main.go           # 入口（优先处理 --mcp-stdio）
├── wails.json
├── dev.sh            # wails dev
└── build.sh          # wails build
```

---

## 常用命令

```bash
wails dev                          # 开发模式（热重载）
wails build                        # 发布构建
go test ./...                      # 运行测试
go fmt ./... && go vet ./...       # 格式化 & 静态检查
```

---

## 当前能力

| 能力 | 状态 |
|------|------|
| Streamable HTTP（默认端口 **18766**）+ Bearer Token | ✅ |
| `--mcp-stdio` + `TNEXUS_TOKEN` | ✅ |
| 一键写入 `~/.cursor/mcp.json` | ✅ |
| 策略五档 / 改动型一律审批 / 强制 intent / 审计 | ✅ |
| 服务器 MCP（SSH 只读/执行/SFTP/Vault） | ✅ |
| 数据库 MCP（MySQL / PostgreSQL / Redis / SQLite） | ✅ |
| Skills：`evaluate_skills` + `get_skill` + 用户技能 CRUD | ✅ |
| 加密配置备份导出 / 导入 / 本机自动备份 | ✅ |
| SSH 出站代理（HTTP / SOCKS5） | ✅ |

详见 [docs/06-roadmap.md](docs/06-roadmap.md)。

---

## 故障排除

| 现象 | 排查建议 |
|:---|:---|
| Wails 构建失败 | 更新/对齐 Wails CLI：`go install github.com/wailsapp/wails/v2/cmd/wails@v2.11.0`；确认 Go / Node 版本满足要求 |
| `wails: command not found` | 确认 `$HOME/go/bin` 在 `PATH` 中 |
| 依赖下载超时 | 可设 `export GOPROXY=https://goproxy.cn,direct` |
| MCP 连不上 | UI 中启用 HTTP；检查端口 18766；Token 是否过期/作用域；Cursor 中重载 MCP |
| 工具列表仍有 `list_skills` | 已并入 `evaluate_skills`；请重启 T-Nexus 并在 Cursor 重载 MCP |

---

## 许可

[MIT](LICENSE)