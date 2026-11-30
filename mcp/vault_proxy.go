package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"TNexus/crypto"
)

// 凭据代理：stdio 侧车（Qoder / Claude Code / Codex）是独立进程，主密码模式下拿不到 DEK，
// 自己永远是「锁定」状态。这里让侧车把加解密交给已解锁的桌面进程，
// 于是「在 T-Nexus 里解锁 → 侧车可用；面板一上锁 / 退出 → 侧车立刻不可用」。
//
// 只允许解密本机配置里真实存在的密文，避免这个端点变成任意数据的解密预言机。

const (
	vaultProxyTimeout = 10 * time.Second
	// 桌面端在解锁状态下给出的答复短暂缓存，避免每次工具调用都打一轮 HTTP
	remoteUnlockCache = 800 * time.Millisecond
)

// desktopCipher 侧车侧：通过本地 HTTP 找桌面进程加解密
type desktopCipher struct {
	mu         sync.Mutex
	cachedAt   time.Time
	cachedOpen bool
}

func (d *desktopCipher) Seal(plain string) (string, error) {
	var out struct {
		Cipher string `json:"cipher"`
	}
	if err := d.post("/vault/seal", map[string]any{"plain": plain}, &out); err != nil {
		return "", err
	}
	return out.Cipher, nil
}

func (d *desktopCipher) Reveal(cipherText string) (string, error) {
	var out struct {
		Plain string `json:"plain"`
	}
	if err := d.post("/vault/reveal", map[string]any{"cipher": cipherText}, &out); err != nil {
		return "", err
	}
	return out.Plain, nil
}

func (d *desktopCipher) Unlocked() bool {
	d.mu.Lock()
	if time.Since(d.cachedAt) < remoteUnlockCache {
		open := d.cachedOpen
		d.mu.Unlock()
		return open
	}
	d.mu.Unlock()
	open := false
	var out struct {
		Unlocked bool `json:"unlocked"`
	}
	if err := d.get("/vault/status", &out); err == nil {
		open = out.Unlocked
	}
	d.mu.Lock()
	d.cachedAt = time.Now()
	d.cachedOpen = open
	d.mu.Unlock()
	return open
}

func (d *desktopCipher) invalidate() {
	d.mu.Lock()
	d.cachedAt = time.Time{}
	d.cachedOpen = false
	d.mu.Unlock()
}

func (d *desktopCipher) post(path string, body any, out any) error {
	base, ok := desktopHTTPBase()
	if !ok {
		return fmt.Errorf("无法确定 T-Nexus 桌面应用端口，请先启动 T-Nexus")
	}
	token := strings.TrimSpace(os.Getenv("TNEXUS_TOKEN"))
	if token == "" {
		return fmt.Errorf("缺少接入 Token，请重新在 T-Nexus 中接入本客户端")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("请求序列化失败")
	}
	ctx, cancel := context.WithTimeout(context.Background(), vaultProxyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("构造请求失败")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接 T-Nexus 桌面应用，请保持应用运行")
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusForbidden {
		d.invalidate()
		return fmt.Errorf("T-Nexus 桌面应用凭据库已锁定，请先在应用中解锁")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("T-Nexus 桌面应用拒绝请求（HTTP %d）", resp.StatusCode)
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return fmt.Errorf("T-Nexus 桌面应用返回内容无效")
	}
	return nil
}

func (d *desktopCipher) get(path string, out any) error {
	base, ok := desktopHTTPBase()
	if !ok {
		return fmt.Errorf("无法确定 T-Nexus 桌面应用端口")
	}
	token := strings.TrimSpace(os.Getenv("TNEXUS_TOKEN"))
	if token == "" {
		return fmt.Errorf("缺少接入 Token")
	}
	ctx, cancel := context.WithTimeout(context.Background(), vaultProxyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.Unmarshal(payload, out)
}

// registerVaultProxyRoutes 桌面端：接收侧车的加解密请求（走 MCP Token 鉴权）
func (s *Service) registerVaultProxyRoutes(mux *http.ServeMux) {
	mux.Handle("/vault/status", s.authMiddleware(http.HandlerFunc(s.handleVaultStatus)))
	mux.Handle("/vault/seal", s.authMiddleware(http.HandlerFunc(s.handleVaultSeal)))
	mux.Handle("/vault/reveal", s.authMiddleware(http.HandlerFunc(s.handleVaultReveal)))
}

func (s *Service) handleVaultStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"unlocked": !crypto.LocalIsLocked(),
		"mode":     crypto.GetStatus().Mode,
	})
}

func (s *Service) handleVaultSeal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if crypto.LocalIsLocked() {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "凭据库已锁定"})
		return
	}
	var in struct {
		Plain string `json:"plain"`
	}
	if err := decodeJSONBody(r, &in); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	if in.Plain == "" {
		writeJSON(w, http.StatusOK, map[string]any{"cipher": ""})
		return
	}
	cipherText, err := crypto.SealLocal(in.Plain)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "加密失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cipher": cipherText})
}

func (s *Service) handleVaultReveal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if crypto.LocalIsLocked() {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "凭据库已锁定"})
		return
	}
	var in struct {
		Cipher string `json:"cipher"`
	}
	if err := decodeJSONBody(r, &in); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	cipherText := strings.TrimSpace(in.Cipher)
	if cipherText == "" {
		http.Error(w, "missing cipher", http.StatusBadRequest)
		return
	}
	// 只对本机配置里的真实密文解密，避免端点被当作任意数据的解密工具
	if !cipherInLocalStore(cipherText) {
		http.Error(w, "unknown cipher", http.StatusBadRequest)
		return
	}
	plain, err := crypto.RevealLocal(cipherText)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "解密失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plain": plain})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func decodeJSONBody(r *http.Request, out any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}
