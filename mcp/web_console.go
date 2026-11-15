package mcp

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"TNexus/data"

	"gopkg.in/yaml.v3"
)

const (
	webConsoleFile     = "web_console.yaml"
	webUsersFile       = "web_users.yaml"
	defaultWebPort     = 18767
	webSessionCookie   = "tnexus_web_session"
	webSessionTTL      = 12 * time.Hour
	webMaxLoginFail    = 8
	webLoginLockMins   = 15
)

// WebConsoleSettings 远程审核 Web 控制台
type WebConsoleSettings struct {
	Enabled  bool `yaml:"enabled" json:"enabled"`
	HTTPPort int  `yaml:"httpPort" json:"httpPort"`
	BindLAN  bool `yaml:"bindLan" json:"bindLan"`
	// BindHost 监听 IP；空则按 BindLAN（关→127.0.0.1，开→0.0.0.0）；可填本机某一网卡 IP
	BindHost string `yaml:"bindHost,omitempty" json:"bindHost,omitempty"`
	// PublicOrigin 对外访问根地址（含协议，反代后的域名），用于深链与 WebAuthn
	PublicOrigin string `yaml:"publicOrigin,omitempty" json:"publicOrigin,omitempty"`
	// RPID WebAuthn 依赖主机名；空则从 PublicOrigin 解析
	RPID string `yaml:"rpId,omitempty" json:"rpId,omitempty"`
	// RequirePasskey 开启后，已登记通行密钥的用户必须用通行密钥登录
	RequirePasskey bool `yaml:"requirePasskey,omitempty" json:"requirePasskey"`
}

// normalizeWebBindHost 校验并规范化监听 IP；空表示按 BindLAN 默认。
func normalizeWebBindHost(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.EqualFold(raw, "localhost") {
		return "127.0.0.1", nil
	}
	if net.ParseIP(raw) == nil {
		return "", wrapErr("[denied]", "监听地址须为有效 IP")
	}
	return raw, nil
}

// resolveWebListenHost 实际 net.Listen 使用的主机
func resolveWebListenHost(st WebConsoleSettings) string {
	if h := strings.TrimSpace(st.BindHost); h != "" {
		return h
	}
	if st.BindLAN {
		return "0.0.0.0"
	}
	return "127.0.0.1"
}

// displayWebListenHost 状态栏/本机入口展示用（0.0.0.0 时仍给可点的本机地址）
func displayWebListenHost(st WebConsoleSettings) string {
	h := resolveWebListenHost(st)
	if h == "0.0.0.0" || h == "::" {
		return "127.0.0.1"
	}
	return h
}

// EnsureWebConsoleStarted 在 MCP HTTP 未启用时仍可单独拉起远程审核
func (s *Service) EnsureWebConsoleStarted() error {
	return s.startWebConsole()
}

// TestWebUserWebhook 测试通知：有通知地址则投递；浏览器推送始终尝试（互不绑定）。
func (s *Service) TestWebUserWebhook(userID string) error {
	s.ensureWebConsole()
	u, ok := s.findWebUserByID(strings.TrimSpace(userID))
	if !ok {
		return wrapErr("[notfound]", "用户不存在")
	}
	payload := webHookPayload{
		Type:  "test",
		Title: "远程审核通知测试",
		Body:  "这是一条测试推送，确认通知可达。",
		URL:   s.webDeepLink("/"),
		At:    time.Now().Format(time.RFC3339),
	}
	url := strings.TrimSpace(u.WebhookURL)
	var webhookErr error
	if url != "" {
		secret, err := u.webhookSecretPlain()
		if err != nil {
			s.recordNotifyDelivery(u.ID, "test", url, err)
			webhookErr = err
		} else {
			webhookErr = s.postNotifyURL(url, u.NotifyFormat, secret, payload)
			s.recordNotifyDelivery(u.ID, "test", url, webhookErr)
		}
	}
	pushed := s.sendWebPushToUser(u.ID, payload.Title, payload.Body, "/")
	if url == "" && !pushed {
		errMsg := s.lastWebPushError(u.ID)
		if errMsg == "" {
			return wrapErr("[denied]", "请先配置通知地址，或在「主屏幕」开启浏览器推送")
		}
		return wrapErr("[denied]", "浏览器推送失败："+errMsg)
	}
	if url != "" && webhookErr != nil && !pushed {
		return webhookErr
	}
	// 通知地址成功但推送失败：仍返回 ok，错误已写入投递日志，避免误报整次失败
	return nil
}

type webConsoleFileData struct {
	WebConsoleSettings `yaml:",inline"`
}

func defaultWebConsoleSettings() WebConsoleSettings {
	return WebConsoleSettings{
		Enabled:  false,
		HTTPPort: defaultWebPort,
		BindLAN:  false,
	}
}

func (s *Service) loadWebConsoleSettings() WebConsoleSettings {
	out := defaultWebConsoleSettings()
	root, err := homeDir()
	if err != nil {
		return out
	}
	b, err := os.ReadFile(join(root, webConsoleFile))
	if err != nil || len(b) == 0 {
		return out
	}
	var f webConsoleFileData
	if err := yaml.Unmarshal(b, &f); err != nil {
		return out
	}
	out = f.WebConsoleSettings
	if out.HTTPPort <= 0 || out.HTTPPort > 65535 {
		out.HTTPPort = defaultWebPort
	}
	if h, err := normalizeWebBindHost(out.BindHost); err == nil {
		out.BindHost = h
	} else {
		out.BindHost = ""
	}
	return out
}

func (s *Service) saveWebConsoleSettings(st WebConsoleSettings) error {
	if st.HTTPPort <= 0 || st.HTTPPort > 65535 {
		st.HTTPPort = defaultWebPort
	}
	host, err := normalizeWebBindHost(st.BindHost)
	if err != nil {
		return err
	}
	st.BindHost = host
	st.PublicOrigin = strings.TrimRight(strings.TrimSpace(st.PublicOrigin), "/")
	st.RPID = strings.TrimSpace(st.RPID)
	root, err := homeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(webConsoleFileData{WebConsoleSettings: st})
	if err != nil {
		return err
	}
	return data.WriteFileAtomic(join(root, webConsoleFile), b, 0600)
}

// GetWebConsoleSettings 读取远程审核设置
func (s *Service) GetWebConsoleSettings() WebConsoleSettings {
	s.ensureWebConsole()
	s.webMu.Lock()
	defer s.webMu.Unlock()
	return s.webSettings
}

// UpdateWebConsoleSettings 保存并按需启停 Web 服务
func (s *Service) UpdateWebConsoleSettings(st WebConsoleSettings) (WebConsoleSettings, error) {
	s.ensureWebConsole()
	host, err := normalizeWebBindHost(st.BindHost)
	if err != nil {
		return WebConsoleSettings{}, err
	}
	st.BindHost = host
	if err := s.saveWebConsoleSettings(st); err != nil {
		return WebConsoleSettings{}, err
	}
	s.webMu.Lock()
	s.webSettings = st
	s.webMu.Unlock()
	_ = s.restartWebConsole()
	return s.GetWebConsoleSettings(), nil
}

// WebConsoleStatus 运行态
type WebConsoleStatus struct {
	Enabled  bool   `json:"enabled"`
	Online   bool   `json:"online"`
	URL      string `json:"url,omitempty"`
	Port     int    `json:"port"`
	BindLAN  bool   `json:"bindLan"`
	BindHost string `json:"bindHost,omitempty"`
}

// GetWebConsoleStatus 远程审核服务状态
func (s *Service) GetWebConsoleStatus() WebConsoleStatus {
	s.ensureWebConsole()
	s.webMu.Lock()
	defer s.webMu.Unlock()
	st := s.webSettings
	out := WebConsoleStatus{
		Enabled:  st.Enabled,
		Online:   s.webOnline,
		Port:     st.HTTPPort,
		BindLAN:  st.BindLAN,
		BindHost: st.BindHost,
	}
	if st.PublicOrigin != "" {
		out.URL = st.PublicOrigin
	} else if s.webOnline {
		out.URL = fmt.Sprintf("http://%s:%d", displayWebListenHost(st), st.HTTPPort)
	}
	return out
}

func (s *Service) ensureWebConsole() {
	s.webInit.Do(func() {
		s.webMu.Lock()
		defer s.webMu.Unlock()
		if s.webSSE == nil {
			s.webSSE = newWebSSEHub()
		}
		s.webSettings = s.loadWebConsoleSettings()
		s.webUsers = loadWebUsers()
		s.webSessions = newWebSessionStore()
		s.webLoginFail = map[string]webLoginFail{}
	})
}

func (s *Service) restartWebConsole() error {
	s.stopWebConsole()
	return s.startWebConsole()
}

func (s *Service) stopWebConsole() {
	s.webMu.Lock()
	srv := s.webHTTP
	s.webHTTP = nil
	s.webOnline = false
	ln := s.webListener
	s.webListener = nil
	s.webMu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
	if ln != nil {
		_ = ln.Close()
	}
}

func (s *Service) startWebConsole() error {
	s.ensureWebConsole()
	s.webMu.Lock()
	st := s.webSettings
	if !st.Enabled {
		s.webMu.Unlock()
		return nil
	}
	if s.webOnline {
		s.webMu.Unlock()
		return nil
	}
	host := resolveWebListenHost(st)
	addr := fmt.Sprintf("%s:%d", host, st.HTTPPort)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		ln, err = net.Listen("tcp", fmt.Sprintf("%s:0", host))
		if err != nil {
			s.webMu.Unlock()
			return fmt.Errorf("远程审核监听失败（%s）：%w", host, err)
		}
		st.HTTPPort = ln.Addr().(*net.TCPAddr).Port
		s.webSettings.HTTPPort = st.HTTPPort
		_ = s.saveWebConsoleSettings(s.webSettings)
	}
	mux := s.webMux()
	srv := &http.Server{Handler: mux}
	s.webHTTP = srv
	s.webListener = ln
	s.webOnline = true
	s.webMu.Unlock()
	go func() { _ = srv.Serve(ln) }()
	return nil
}

type webLoginFail struct {
	Count       int
	LockedUntil time.Time
}