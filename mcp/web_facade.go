package mcp

import "TNexus/mcp/web"

type (
	WebConsoleSettings = web.ConsoleSettings
	WebUser            = web.User
	WebUserView        = web.UserView
	webUserStore       = web.UserStore
	webHookPayload     = web.HookPayload
	WebPushTestResult  = web.PushTestResult
)

const (
	webConsoleFile   = web.ConsoleFile
	webUsersFile     = web.UsersFile
	webPushFile      = web.PushFile
	defaultWebPort   = web.DefaultPort
	webSessionCookie = web.SessionCookie
	webSessionTTL    = web.SessionTTL
	webMaxLoginFail  = web.MaxLoginFail
	webLoginLockMins = web.LoginLockMins
)

func defaultWebConsoleSettings() WebConsoleSettings { return web.DefaultConsoleSettings() }
func normalizeWebBindHost(raw string) (string, error) {
	return web.NormalizeBindHost(raw)
}
func resolveWebListenHost(st WebConsoleSettings) string { return web.ResolveListenHost(st) }
func displayWebListenHost(st WebConsoleSettings) string { return web.DisplayListenHost(st) }

func botNotifySign(secret string, timestamp int64) string {
	return web.BotNotifySign(secret, timestamp)
}

func encodeNotifyBody(format string, payload webHookPayload, secret string) ([]byte, error) {
	return web.EncodeNotifyBody(format, payload, secret)
}

func (s *Service) loadWebConsoleSettings() WebConsoleSettings {
	_ = s
	return web.LoadConsoleSettings()
}

func (s *Service) saveWebConsoleSettings(st WebConsoleSettings) error {
	_ = s
	return web.SaveConsoleSettings(st)
}

func loadWebUsers() *webUserStore                    { return web.LoadUserStore() }
func sealWebhookSecret(plain string) (string, error) { return web.SealWebhookSecret(plain) }
func normalizeNotifyFormat(v string) string          { return web.NormalizeNotifyFormat(v) }
