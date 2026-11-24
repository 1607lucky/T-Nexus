package web

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// PushHTTPHost 浏览器推送 HTTP 依赖
type PushHTTPHost interface {
	SessionFromRequest(r *http.Request) (*Session, bool)
	PushPublicKey() string
	TestPush(userID string) PushTestResult
	UnsubscribePush(userID, endpoint string)
	SubscribePush(userID, endpoint, p256dh, auth string) error
}

// HandlePushVAPID GET 公钥
func HandlePushVAPID(h PushHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		key := h.PushPublicKey()
		if key == "" {
			WriteErr(w, http.StatusServiceUnavailable, "推送尚未就绪")
			return
		}
		WriteJSON(w, http.StatusOK, map[string]string{"publicKey": key})
	}
}

// HandlePushTest POST 测试推送
func HandlePushTest(h PushHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		sess, ok := h.SessionFromRequest(r)
		if !ok {
			WriteErr(w, http.StatusUnauthorized, "未登录")
			return
		}
		res := h.TestPush(sess.UserID)
		if !res.Pushed {
			msg := res.Error
			if msg == "" {
				msg = "推送失败"
			}
			if res.Hint != "" {
				msg = msg + "（" + res.Hint + "）"
			}
			WriteErr(w, http.StatusBadRequest, msg)
			return
		}
		WriteJSON(w, http.StatusOK, res)
	}
}

// HandlePushSubscribe POST 订阅 / DELETE 取消
func HandlePushSubscribe(h PushHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost && r.Method != http.MethodDelete {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		sess, ok := h.SessionFromRequest(r)
		if !ok {
			WriteErr(w, http.StatusUnauthorized, "未登录")
			return
		}
		var body struct {
			Endpoint string `json:"endpoint"`
			Keys     struct {
				P256dh string `json:"p256dh"`
				Auth   string `json:"auth"`
			} `json:"keys"`
		}
		if err := ReadJSON(r, &body); err != nil {
			WriteErr(w, http.StatusBadRequest, "参数无效")
			return
		}
		endpoint := strings.TrimSpace(body.Endpoint)
		if endpoint == "" {
			WriteErr(w, http.StatusBadRequest, "缺少 endpoint")
			return
		}
		if r.Method == http.MethodDelete {
			h.UnsubscribePush(sess.UserID, endpoint)
			WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
		p256 := strings.TrimSpace(body.Keys.P256dh)
		auth := strings.TrimSpace(body.Keys.Auth)
		if err := h.SubscribePush(sess.UserID, endpoint, p256, auth); err != nil {
			WriteErr(w, http.StatusBadRequest, err.Error())
			return
		}
		WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// Unsubscribe 取消某用户某 endpoint（调用方持锁）
func (st *PushStore) Unsubscribe(userID, endpoint string) {
	if st == nil {
		return
	}
	out := st.Subs[:0]
	for _, sub := range st.Subs {
		if sub.Endpoint == endpoint && sub.UserID == userID {
			continue
		}
		out = append(out, sub)
	}
	st.Subs = out
}

// UpsertSubscription 登记/更新订阅，每用户最多 5 条（调用方持锁）
func (st *PushStore) UpsertSubscription(userID, endpoint, p256dh, auth string) error {
	if st == nil {
		return fmt.Errorf("推送未就绪")
	}
	p256dh = strings.TrimSpace(p256dh)
	auth = strings.TrimSpace(auth)
	if p256dh == "" || auth == "" {
		return fmt.Errorf("缺少密钥")
	}
	now := time.Now().Format(time.RFC3339)
	found := false
	for i := range st.Subs {
		if st.Subs[i].Endpoint == endpoint {
			st.Subs[i] = PushSubscription{
				Endpoint: endpoint, P256dh: p256dh, Auth: auth,
				UserID: userID, Updated: now,
			}
			found = true
			break
		}
	}
	if !found {
		st.Subs = append(st.Subs, PushSubscription{
			Endpoint: endpoint, P256dh: p256dh, Auth: auth,
			UserID: userID, Updated: now,
		})
	}
	byUser := 0
	for i := len(st.Subs) - 1; i >= 0; i-- {
		if st.Subs[i].UserID != userID {
			continue
		}
		byUser++
		if byUser > 5 {
			st.Subs = append(st.Subs[:i], st.Subs[i+1:]...)
		}
	}
	return nil
}
