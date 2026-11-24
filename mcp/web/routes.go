package web

import "net/http"

// Routes 远程审核 HTTP 路由表（handler 由 mcp.Service 注入）
type Routes struct {
	Health              http.HandlerFunc
	Login               http.HandlerFunc
	Logout              http.HandlerFunc
	Me                  http.HandlerFunc
	NotifyTest          http.HandlerFunc
	NotifyLog           http.HandlerFunc
	PushVAPID           http.HandlerFunc
	PushSubscribe       http.HandlerFunc
	PushTest            http.HandlerFunc
	Overview            http.HandlerFunc
	Audit               http.HandlerFunc
	Events              http.HandlerFunc
	Sessions            http.HandlerFunc
	SessionItem         http.HandlerFunc
	Approvals           http.HandlerFunc
	ApprovalItem        http.HandlerFunc
	Gates               http.HandlerFunc
	GateItem            http.HandlerFunc
	PipelineRuns        http.HandlerFunc
	PipelineRunItem     http.HandlerFunc
	AuthnCredentials    http.HandlerFunc
	AuthnCredentialItem http.HandlerFunc
	AuthnRegBegin       http.HandlerFunc
	AuthnRegFinish      http.HandlerFunc
	AuthnLoginBegin     http.HandlerFunc
	AuthnLoginFinish    http.HandlerFunc
	Static              http.Handler
}

// Mount 将 API 与静态页挂到 mux
func Mount(mux *http.ServeMux, r Routes) {
	mux.HandleFunc("/api/web/health", r.Health)
	mux.HandleFunc("/api/web/login", r.Login)
	mux.HandleFunc("/api/web/logout", r.Logout)
	mux.HandleFunc("/api/web/me", r.Me)
	mux.HandleFunc("/api/web/me/notify-test", r.NotifyTest)
	mux.HandleFunc("/api/web/me/notify-log", r.NotifyLog)
	mux.HandleFunc("/api/web/push/vapid", r.PushVAPID)
	mux.HandleFunc("/api/web/push/subscribe", r.PushSubscribe)
	mux.HandleFunc("/api/web/push/test", r.PushTest)
	mux.HandleFunc("/api/web/overview", r.Overview)
	mux.HandleFunc("/api/web/audit", r.Audit)
	mux.HandleFunc("/api/web/events", r.Events)
	mux.HandleFunc("/api/web/sessions", r.Sessions)
	mux.HandleFunc("/api/web/sessions/", r.SessionItem)
	mux.HandleFunc("/api/web/approvals", r.Approvals)
	mux.HandleFunc("/api/web/approvals/", r.ApprovalItem)
	mux.HandleFunc("/api/web/gates", r.Gates)
	mux.HandleFunc("/api/web/gates/", r.GateItem)
	mux.HandleFunc("/api/web/pipeline-runs", r.PipelineRuns)
	mux.HandleFunc("/api/web/pipeline-runs/", r.PipelineRunItem)
	mux.HandleFunc("/api/web/webauthn/credentials", r.AuthnCredentials)
	mux.HandleFunc("/api/web/webauthn/credentials/", r.AuthnCredentialItem)
	mux.HandleFunc("/api/web/webauthn/register/begin", r.AuthnRegBegin)
	mux.HandleFunc("/api/web/webauthn/register/finish", r.AuthnRegFinish)
	mux.HandleFunc("/api/web/webauthn/login/begin", r.AuthnLoginBegin)
	mux.HandleFunc("/api/web/webauthn/login/finish", r.AuthnLoginFinish)
	if r.Static != nil {
		mux.Handle("/", r.Static)
	}
}
