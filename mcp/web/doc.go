// Package web 远程审核域：设置、通知、SSE、会话/用户、通行密钥适配与推送存储、
// JSON/登录锁、路由表、审计行，以及经 Host 注入的几乎全部 HTTP handler
// （含 login/me/sessions/approvals/gates/authn/push/overview/audit/notify/pipeline-runs）。
//
// 审批/卡点/推送投递等业务实现仍由 mcp.Service 作为 Host 提供。
package web
