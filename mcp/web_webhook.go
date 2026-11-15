package mcp

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type webHookPayload struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	At    string `json:"at"`
}

func (s *Service) webDeepLink(path string) string {
	s.ensureWebConsole()
	s.webMu.Lock()
	origin := strings.TrimRight(s.webSettings.PublicOrigin, "/")
	s.webMu.Unlock()
	if origin == "" {
		return ""
	}
	if path == "" {
		return origin + "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return origin + path
}

// botNotifySign 飞书自定义机器人签名：HMAC-SHA256(key=timestamp+"\n"+secret, msg=空) 再 Base64。
func botNotifySign(secret string, timestamp int64) string {
	stringToSign := fmt.Sprintf("%d\n%s", timestamp, strings.TrimSpace(secret))
	mac := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func encodeNotifyBody(format string, payload webHookPayload, secret string) ([]byte, error) {
	secret = strings.TrimSpace(secret)
	var body map[string]any
	if normalizeNotifyFormat(format) == "bot" {
		text := payload.Title
		if payload.Body != "" {
			text += "\n" + payload.Body
		}
		if payload.URL != "" {
			text += "\n" + payload.URL
		}
		// 飞书群机器人文本体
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
		// 紧贴发送前取秒级时间戳，避免时钟偏差累计；字段须为字符串（飞书约定）
		ts := time.Now().Unix()
		body["timestamp"] = strconv.FormatInt(ts, 10)
		body["sign"] = botNotifySign(secret, ts)
	}
	return json.Marshal(body)
}

func (s *Service) postNotifyURL(target, format, secret string, payload webHookPayload) error {
	raw, err := encodeNotifyBody(format, payload, secret)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 8 * time.Second}
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "T-Nexus-WebConsole/1")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("通知地址不可达：%v", err)
	}
	defer resp.Body.Close()
	limited, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("通知地址返回 HTTP %d", resp.StatusCode)
	}
	var botResp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if json.Unmarshal(limited, &botResp) == nil && botResp.Code != 0 {
		msg := strings.TrimSpace(botResp.Msg)
		if msg == "" {
			msg = fmt.Sprintf("code=%d", botResp.Code)
		}
		return fmt.Errorf("通知地址拒绝：%s", msg)
	}
	return nil
}

func (s *Service) fireWebHooks(kind, title, body, deepPath string) {
	payload := webHookPayload{
		Type:  kind,
		Title: title,
		Body:  clip(body, 280),
		URL:   s.webDeepLink(deepPath),
		At:    time.Now().Format(time.RFC3339),
	}
	// 通知地址（群机器人等）与浏览器推送拆开：只开推送、不配地址也应能收到
	for _, u := range s.listWebhookUsers(kind) {
		url := strings.TrimSpace(u.WebhookURL)
		if url == "" {
			continue
		}
		format := u.NotifyFormat
		secret, secErr := u.webhookSecretPlain()
		uid := u.ID
		go func(userID, target, fmtName, sec string, secErr error, p webHookPayload) {
			if secErr != nil {
				s.recordNotifyDelivery(userID, kind, target, secErr)
				return
			}
			err := s.postNotifyURL(target, fmtName, sec, p)
			s.recordNotifyDelivery(userID, kind, target, err)
		}(uid, url, format, secret, secErr, payload)
	}
	for _, u := range s.listPushNotifyUsers(kind) {
		uid := u.ID
		go s.sendWebPushToUser(uid, payload.Title, payload.Body, deepPath)
	}
}

func (s *Service) notifyWebApprovalQueued(item ApprovalItem) {
	title := "待审批：" + item.Tool
	body := item.Summary
	if body == "" {
		body = item.Preview
	}
	if item.Intent != "" {
		body = "目的：" + item.Intent + " · " + body
	}
	s.fireWebHooks("approval_queued", title, body, "/#/approvals/"+item.ID)
}

func (s *Service) notifyWebPipelineGate(info PipelineGateInfo) {
	title := "流水线卡点：" + info.PipelineName
	body := info.Message
	if body == "" {
		body = info.StageName + " / " + info.TaskName
	}
	s.fireWebHooks("pipeline_gate", title, body, "/#/gates/"+info.RunID)
}
