package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"TNexus/data"

	webpush "github.com/SherClockHolmes/webpush-go"
	"gopkg.in/yaml.v3"
)

const webPushFile = "web_push.yaml"

type webPushSubscription struct {
	Endpoint string `yaml:"endpoint" json:"endpoint"`
	P256dh   string `yaml:"p256dh" json:"p256dh"`
	Auth     string `yaml:"auth" json:"auth"`
	UserID   string `yaml:"userId" json:"userId"`
	Updated  string `yaml:"updated" json:"updated"`
}

type webPushStore struct {
	mu         sync.Mutex
	Subs       []webPushSubscription `yaml:"subs"`
	PublicKey  string                `yaml:"publicKey"`
	PrivateKey string                `yaml:"privateKey"`
}

func (s *Service) ensureWebPush() {
	s.ensureWebConsole()
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.webPush != nil {
		return
	}
	st := &webPushStore{}
	root, err := homeDir()
	if err == nil {
		b, err := os.ReadFile(join(root, webPushFile))
		if err == nil && len(b) > 0 {
			_ = yaml.Unmarshal(b, st)
		}
	}
	if strings.TrimSpace(st.PublicKey) == "" || strings.TrimSpace(st.PrivateKey) == "" {
		priv, pub, err := webpush.GenerateVAPIDKeys()
		if err == nil {
			st.PublicKey = pub
			st.PrivateKey = priv
		}
	}
	s.webPush = st
	s.persistWebPush(st)
}

func (s *Service) persistWebPush(st *webPushStore) {
	if st == nil {
		return
	}
	root, err := homeDir()
	if err != nil {
		return
	}
	b, err := yaml.Marshal(st)
	if err != nil {
		return
	}
	_ = data.WriteFileAtomic(join(root, webPushFile), b, 0600)
}

func (s *Service) WebPushPublicKey() string {
	s.ensureWebPush()
	s.webPush.mu.Lock()
	defer s.webPush.mu.Unlock()
	return s.webPush.PublicKey
}

func (s *Service) handleWebPushTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	res := s.testWebPushOnly(sess.UserID)
	if !res.Pushed {
		msg := res.Error
		if msg == "" {
			msg = "推送失败"
		}
		if res.Hint != "" {
			msg = msg + "（" + res.Hint + "）"
		}
		writeWebErr(w, http.StatusBadRequest, msg)
		return
	}
	writeWebJSON(w, http.StatusOK, res)
}

func (s *Service) handleWebPushVAPID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	key := s.WebPushPublicKey()
	if key == "" {
		writeWebErr(w, http.StatusServiceUnavailable, "推送尚未就绪")
		return
	}
	writeWebJSON(w, http.StatusOK, map[string]string{"publicKey": key})
}

func (s *Service) handleWebPushSubscribe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	var body struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	defer r.Body.Close()
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		writeWebErr(w, http.StatusBadRequest, "参数无效")
		return
	}
	endpoint := strings.TrimSpace(body.Endpoint)
	if endpoint == "" {
		writeWebErr(w, http.StatusBadRequest, "缺少 endpoint")
		return
	}
	s.ensureWebPush()
	s.webPush.mu.Lock()
	defer s.webPush.mu.Unlock()
	if r.Method == http.MethodDelete {
		out := s.webPush.Subs[:0]
		for _, sub := range s.webPush.Subs {
			if sub.Endpoint == endpoint && sub.UserID == sess.UserID {
				continue
			}
			out = append(out, sub)
		}
		s.webPush.Subs = out
		s.persistWebPush(s.webPush)
		writeWebJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	p256 := strings.TrimSpace(body.Keys.P256dh)
	auth := strings.TrimSpace(body.Keys.Auth)
	if p256 == "" || auth == "" {
		writeWebErr(w, http.StatusBadRequest, "缺少密钥")
		return
	}
	now := time.Now().Format(time.RFC3339)
	found := false
	for i := range s.webPush.Subs {
		if s.webPush.Subs[i].Endpoint == endpoint {
			s.webPush.Subs[i] = webPushSubscription{
				Endpoint: endpoint, P256dh: p256, Auth: auth,
				UserID: sess.UserID, Updated: now,
			}
			found = true
			break
		}
	}
	if !found {
		s.webPush.Subs = append(s.webPush.Subs, webPushSubscription{
			Endpoint: endpoint, P256dh: p256, Auth: auth,
			UserID: sess.UserID, Updated: now,
		})
	}
	byUser := 0
	for i := len(s.webPush.Subs) - 1; i >= 0; i-- {
		if s.webPush.Subs[i].UserID != sess.UserID {
			continue
		}
		byUser++
		if byUser > 5 {
			s.webPush.Subs = append(s.webPush.Subs[:i], s.webPush.Subs[i+1:]...)
		}
	}
	s.persistWebPush(s.webPush)
	writeWebJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// webPushSubscriber VAPID JWT sub：库会再包一层 mailto:，此处只能传裸邮箱。
func (s *Service) webPushSubscriber() string {
	origin := strings.TrimSpace(s.webDeepLink("/"))
	if origin != "" {
		if u, err := url.Parse(origin); err == nil {
			host := strings.TrimSpace(u.Hostname())
			if host != "" && host != "localhost" && host != "127.0.0.1" {
				return "webpush@" + host
			}
		}
	}
	return "webpush@tnexus.local"
}

// sendWebPushToUser 向该用户已登记的浏览器订阅发推送；返回是否至少一次投递成功。
func (s *Service) sendWebPushToUser(userID, title, body, deepPath string) bool {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false
	}
	s.ensureWebPush()
	s.webPush.mu.Lock()
	pub := s.webPush.PublicKey
	priv := s.webPush.PrivateKey
	subs := append([]webPushSubscription(nil), s.webPush.Subs...)
	s.webPush.mu.Unlock()
	if pub == "" || priv == "" {
		return false
	}
	link := s.webDeepLink(deepPath)
	if link == "" {
		link = "/" + strings.TrimPrefix(deepPath, "/")
		if !strings.HasPrefix(link, "/") {
			link = "/" + link
		}
	}
	payload, _ := json.Marshal(map[string]string{
		"title": title,
		"body":  clip(body, 120),
		"url":   link,
		"tag":   "tn-" + userID,
	})
	subscriber := s.webPushSubscriber()
	var dead []string
	okCount := 0
	matched := 0
	for _, sub := range subs {
		if sub.UserID != userID {
			continue
		}
		matched++
		subObj := &webpush.Subscription{
			Endpoint: sub.Endpoint,
			Keys: webpush.Keys{
				P256dh: sub.P256dh,
				Auth:   sub.Auth,
			},
		}
		resp, err := webpush.SendNotification(payload, subObj, &webpush.Options{
			Subscriber:      subscriber, // 勿加 mailto: 前缀，库内会拼接
			VAPIDPublicKey:  pub,
			VAPIDPrivateKey: priv,
			TTL:             86400,
			Urgency:         webpush.UrgencyHigh,
		})
		if err != nil {
			s.recordNotifyDelivery(userID, "web_push", "push:"+clip(sub.Endpoint, 48), err)
			continue
		}
		status := resp.StatusCode
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		reason := strings.TrimSpace(string(raw))
		if status == http.StatusGone || status == http.StatusNotFound {
			dead = append(dead, sub.Endpoint)
			s.recordNotifyDelivery(userID, "web_push", "push", wrapErr("[notfound]", "订阅已失效，请重新开启推送"))
			continue
		}
		if status >= 200 && status < 300 {
			okCount++
			s.recordNotifyDelivery(userID, "web_push", "push", nil)
			continue
		}
		msg := "推送服务返回 HTTP " + strconv.Itoa(status)
		if reason != "" {
			msg += "：" + clip(reason, 160)
		}
		s.recordNotifyDelivery(userID, "web_push", "push", wrapErr("[denied]", msg))
	}
	if matched == 0 {
		return false
	}
	if len(dead) > 0 {
		deadSet := map[string]bool{}
		for _, d := range dead {
			deadSet[d] = true
		}
		s.webPush.mu.Lock()
		out := s.webPush.Subs[:0]
		for _, sub := range s.webPush.Subs {
			if deadSet[sub.Endpoint] {
				continue
			}
			out = append(out, sub)
		}
		s.webPush.Subs = out
		s.persistWebPush(s.webPush)
		s.webPush.mu.Unlock()
	}
	return okCount > 0
}

// lastWebPushError 取该用户最近一条失败的 web_push 投递说明（测试接口用）。
func (s *Service) lastWebPushError(userID string) string {
	for _, d := range s.ListNotifyDeliveries(userID) {
		if d.Kind != "web_push" {
			continue
		}
		if d.OK {
			return ""
		}
		return strings.TrimSpace(d.Error)
	}
	return ""
}

// WebPushTestResult 测试推送结果
type WebPushTestResult struct {
	Pushed bool   `json:"pushed"`
	Error  string `json:"error,omitempty"`
	Hint   string `json:"hint,omitempty"`
}

func (s *Service) testWebPushOnly(userID string) WebPushTestResult {
	ok := s.sendWebPushToUser(userID, "远程审核推送测试", "若看到本通知，说明浏览器推送已通。", "/")
	if ok {
		return WebPushTestResult{Pushed: true}
	}
	errMsg := s.lastWebPushError(userID)
	if errMsg == "" {
		return WebPushTestResult{
			Pushed: false,
			Error:  "尚未登记本机订阅",
			Hint:   "请在当前打开的页面开启「后台提醒」后再试",
		}
	}
	return WebPushTestResult{
		Pushed: false,
		Error:  errMsg,
		Hint:   fmt.Sprintf("VAPID 联系人：%s", s.webPushSubscriber()),
	}
}
