package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// HookPayload 通知体
type HookPayload struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	At    string `json:"at"`
}

// BotNotifySign 协作机器人签名：HMAC-SHA256(key=timestamp+"\n"+secret) 再 Base64。
func BotNotifySign(secret string, timestamp int64) string {
	stringToSign := fmt.Sprintf("%d\n%s", timestamp, strings.TrimSpace(secret))
	mac := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// NormalizeNotifyFormat json | bot
func NormalizeNotifyFormat(format string) string {
	if strings.TrimSpace(format) == "bot" {
		return "bot"
	}
	return "json"
}

// EncodeNotifyBody 编码通知请求体（可带签名）
func EncodeNotifyBody(format string, payload HookPayload, secret string) ([]byte, error) {
	secret = strings.TrimSpace(secret)
	var body map[string]any
	if NormalizeNotifyFormat(format) == "bot" {
		text := payload.Title
		if payload.Body != "" {
			text += "\n" + payload.Body
		}
		if payload.URL != "" {
			text += "\n" + payload.URL
		}
		body = map[string]any{
			"msg_type": "text",
			"content":  map[string]string{"text": text},
		}
	} else {
		body = map[string]any{
			"type":  payload.Type,
			"title": payload.Title,
			"body":  payload.Body,
			"at":    payload.At,
		}
		if payload.URL != "" {
			body["url"] = payload.URL
		}
	}
	if secret != "" {
		ts := time.Now().Unix()
		body["timestamp"] = strconv.FormatInt(ts, 10)
		body["sign"] = BotNotifySign(secret, ts)
	}
	return json.Marshal(body)
}
