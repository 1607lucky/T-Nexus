# 07 · 远程审核（Web 控制台）

## 目标

在桌面枢纽保持唯一执行与凭据平面的前提下，提供手机/浏览器可访问的 Web 控制台，完成：

- 多用户登录（账号密码 + WebAuthn）
- 远程审批（与桌面同一队列）
- 流水线人工卡点
- 待办 Webhook 通知

公网访问由用户自备反向代理（如 Nginx），产品不内置穿透。

## 边界

| 允许 | 禁止 |
|------|------|
| 审批评审 / 放行拒绝 | 解密凭据、直接 SSH/DB |
| 流水线卡点确认 | 用 MCP Token 登录 Web |
| 配置个人通知地址 | 在 Web 改服务器/库凭据与策略档位 |

## 端口与路径

- 默认独立端口 **18767**（可改）
- 静态页：`/`
- API 前缀：`/api/web/...`
- 与 MCP `:18766` 分离

## 鉴权

1. 密码：bcrypt 哈希落盘
2. WebAuthn：需配置对外可访问的来源主机（反代域名）作为 RP ID
3. 会话：Cookie `tnexus_web_session`（HttpOnly）

## Webhook

待审批入队或流水线进入卡点时，对启用通知的用户 POST JSON：

```json
{
  "type": "approval_queued" | "pipeline_gate",
  "title": "短标题",
  "body": "短摘要",
  "url": "打开控制台的深链（若已配置对外地址）",
  "at": "RFC3339"
}
```

不包含命令全文与密钥。

若配置了签名密钥（Web「通知」页），推送体会额外带上 `timestamp`（秒）与 `sign`（HMAC-SHA256，算法与常见协作机器人签名校验一致）。密钥加密落盘，接口只返回是否已配置。

「协作机器人」格式示例（含签名时）：

```json
{
  "timestamp": "1710000000",
  "sign": "…",
  "msg_type": "text",
  "content": { "text": "标题\\n正文\\n深链" }
}
```

## 桌面配置

侧栏「远程审核」：

1. 启用服务、端口、是否允许局域网；可选填写**监听 IP**（留空：关=仅本机 `127.0.0.1`，开=全部网卡；填具体 IP 则只绑该地址）
2. 填写对外访问地址（反代后的 https 根地址）以便深链与通行密钥
3. 新建多用户；每人可配置通知地址与审批/卡点开关
4. 「测试通知」向该用户地址 POST 一条 `type=test` 的 JSON

## Web 能力

登录后可：

- 概览：待审/卡点计数、今日摘要、近 7 日统计与趋势、超时钉、失败流水线、最近审计；入口到审计/历史/运行
- 审批：排序（剩余时间/风险）、列表同类批量、滑动放行/拒绝、审批历史
- 卡点：确认/拒绝（含变量）+ 所属运行阶段只读上下文
- 审计页：分页与决策/关键词筛选（无导出）
- 流水线运行：只读列表与阶段摘要
- 通行密钥：可发现凭证（登录免填用户名、进入登录页可自动唤起）；登记/列出/删除；桌面可开「强制通行密钥」
- 通知：自测推送；通用 JSON / 协作机器人格式；可选签名密钥（推送附带 timestamp/sign）
- 改密后踢掉其它会话；登录失败次数与锁定提示
- 状态条（本机锁定/实时连接/同步时间）；断线横幅；SSE + 轮询兜底

界面与桌面同源设计令牌（品牌标、色板、圆角），手机优先；深链进入审批/卡点详情。

## Nginx 反代示例

公网访问由用户自备 HTTPS 反代。示例（Web 默认本机 `18767`）：

```nginx
server {
  listen 443 ssl http2;
  server_name review.example.com;

  # ssl_certificate / ssl_certificate_key …

  location / {
    proxy_pass http://127.0.0.1:18767;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header Connection "";
    # SSE：关闭缓冲，避免实时推送卡住
    proxy_buffering off;
    proxy_read_timeout 3600s;
  }
}
```

桌面「对外访问地址」填 `https://review.example.com`（与浏览器来源一致，通行密钥与通知深链依赖它）。
