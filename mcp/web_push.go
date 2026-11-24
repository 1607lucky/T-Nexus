package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"TNexus/mcp/web"

	webpush "github.com/SherClockHolmes/webpush-go"
)

type (
	webPushSubscription = web.PushSubscription
	webPushStore        = web.PushStore
)

func loadWebPushStore() *webPushStore { return web.LoadPushStore() }

func (s *Service) ensureWebPush() {
	s.ensureWebConsole()
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.webPush != nil {
		return
	}
	st := loadWebPushStore()
	s.webPush = st
	s.persistWebPush(st)
}

func (s *Service) persistWebPush(st *webPushStore) {
	if st == nil {
		return
	}
	_ = st.Save()
}

func (s *Service) WebPushPublicKey() string {
	s.ensureWebPush()
	s.webPush.Mu.Lock()
	defer s.webPush.Mu.Unlock()
	return s.webPush.PublicKey
}

// webPushSubscriber VAPID JWT sub：库会再包一层 mailto:，此处只能传裸邮箱。
func (s *Service) webPushSubscriber() string {
	return web.SubscriberEmail(s.webDeepLink("/"))
}

// sendWebPushToUser 向该用户已登记的浏览器订阅发推送；返回是否至少一次投递成功。
func (s *Service) sendWebPushToUser(userID, title, body, deepPath string) bool {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return false
	}
	s.ensureWebPush()
	s.webPush.Mu.Lock()
	pub := s.webPush.PublicKey
	priv := s.webPush.PrivateKey
	subs := append([]webPushSubscription(nil), s.webPush.Subs...)
	s.webPush.Mu.Unlock()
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
		s.webPush.Mu.Lock()
		out := s.webPush.Subs[:0]
		for _, sub := range s.webPush.Subs {
			if deadSet[sub.Endpoint] {
				continue
			}
			out = append(out, sub)
		}
		s.webPush.Subs = out
		s.persistWebPush(s.webPush)
		s.webPush.Mu.Unlock()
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
