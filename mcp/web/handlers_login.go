package web

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// LoginHTTPHost 密码登录依赖
type LoginHTTPHost interface {
	LoginLockUntil(username string) (time.Time, bool)
	LoginFailBump(username string) (locked bool, left int)
	LoginFailClear(username string)
	LoginLockMins() int
	FindEnabledUserByUsername(username string) (User, bool)
	RequirePasskey() bool
	IssueLoginSession(w http.ResponseWriter, r *http.Request, u User)
}

// HandleLogin POST /api/web/login
func HandleLogin(h LoginHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
			return
		}
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := ReadJSON(r, &req); err != nil {
			WriteErr(w, http.StatusBadRequest, "请求无效")
			return
		}
		username := strings.TrimSpace(req.Username)
		if username == "" || req.Password == "" {
			WriteErr(w, http.StatusBadRequest, "请填写用户名与密码")
			return
		}
		if until, locked := h.LoginLockUntil(username); locked {
			mins := int(time.Until(until).Minutes()) + 1
			if mins < 1 {
				mins = 1
			}
			WriteErr(w, http.StatusTooManyRequests, fmt.Sprintf("登录失败次数过多，请约 %d 分钟后再试", mins))
			return
		}
		u, ok := h.FindEnabledUserByUsername(username)
		if !ok || !u.Enabled {
			locked, left := h.LoginFailBump(username)
			if locked {
				WriteErr(w, http.StatusTooManyRequests, fmt.Sprintf("登录失败次数过多，请约 %d 分钟后再试", h.LoginLockMins()))
			} else {
				WriteErr(w, http.StatusUnauthorized, fmt.Sprintf("用户名或密码错误（还可尝试 %d 次）", left))
			}
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
			locked, left := h.LoginFailBump(username)
			if locked {
				WriteErr(w, http.StatusTooManyRequests, fmt.Sprintf("登录失败次数过多，请约 %d 分钟后再试", h.LoginLockMins()))
			} else {
				WriteErr(w, http.StatusUnauthorized, fmt.Sprintf("用户名或密码错误（还可尝试 %d 次）", left))
			}
			return
		}
		if h.RequirePasskey() && len(u.WebAuthnCreds) > 0 {
			WriteErr(w, http.StatusUnauthorized, "已开启强制通行密钥，请使用通行密钥登录")
			return
		}
		h.LoginFailClear(username)
		h.IssueLoginSession(w, r, u)
	}
}

// MeHTTPHost 「我的」资料依赖
type MeHTTPHost interface {
	SessionFromRequest(r *http.Request) (*Session, bool)
	FindUserByID(id string) (User, bool)
	UpdateSelf(userID, webhook, format string, notifyApproval, notifyGate bool, secret string, clearSecret bool, currentPassword, newPassword, keepSessionID string) (any, error)
}

// HandleMe GET/PATCH /api/web/me
func HandleMe(h MeHTTPHost) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := h.SessionFromRequest(r)
		if !ok {
			WriteErr(w, http.StatusUnauthorized, "未登录")
			return
		}
		u, ok := h.FindUserByID(sess.UserID)
		if !ok {
			WriteErr(w, http.StatusUnauthorized, "用户不存在")
			return
		}
		if r.Method == http.MethodGet {
			WriteJSON(w, http.StatusOK, u.View())
			return
		}
		if r.Method == http.MethodPatch || r.Method == http.MethodPost {
			var req struct {
				WebhookURL         *string `json:"webhookUrl"`
				NotifyFormat       *string `json:"notifyFormat"`
				WebhookSecret      *string `json:"webhookSecret"`
				ClearWebhookSecret bool    `json:"clearWebhookSecret"`
				NotifyOnApproval   *bool   `json:"notifyOnApproval"`
				NotifyOnGate       *bool   `json:"notifyOnGate"`
				CurrentPassword    string  `json:"currentPassword"`
				NewPassword        string  `json:"newPassword"`
			}
			if err := ReadJSON(r, &req); err != nil {
				WriteErr(w, http.StatusBadRequest, "请求无效")
				return
			}
			view := u.View()
			webhook := view.WebhookURL
			if req.WebhookURL != nil {
				webhook = *req.WebhookURL
			}
			format := view.NotifyFormat
			if req.NotifyFormat != nil {
				format = *req.NotifyFormat
			}
			na, ng := view.NotifyOnApproval, view.NotifyOnGate
			if req.NotifyOnApproval != nil {
				na = *req.NotifyOnApproval
			}
			if req.NotifyOnGate != nil {
				ng = *req.NotifyOnGate
			}
			secret := ""
			if req.WebhookSecret != nil {
				secret = *req.WebhookSecret
			}
			out, err := h.UpdateSelf(sess.UserID, webhook, format, na, ng, secret, req.ClearWebhookSecret, req.CurrentPassword, req.NewPassword, sess.ID)
			if err != nil {
				WriteErr(w, http.StatusBadRequest, err.Error())
				return
			}
			WriteJSON(w, http.StatusOK, out)
			return
		}
		WriteErr(w, http.StatusMethodNotAllowed, "方法不允许")
	}
}
