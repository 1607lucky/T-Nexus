package mcp

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"TNexus/mcp/web"
)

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
		secret, err := u.WebhookSecretPlain()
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
		s.webLoginFail = web.LoginFailTable{}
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
