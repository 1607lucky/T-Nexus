package mcp

import (
	"os"
	"strings"

	"TNexus/crypto"
	"TNexus/data"

	webpush "github.com/SherClockHolmes/webpush-go"
	"gopkg.in/yaml.v3"
)

// reloadWebConfigFromDisk 导入备份后刷新远程审核设置 / 用户 / 推送订阅。
func (s *Service) reloadWebConfigFromDisk() {
	s.ensureWebConsole()
	s.webMu.Lock()
	s.webSettings = s.loadWebConsoleSettings()
	s.webUsers = loadWebUsers()
	if s.webPush != nil {
		s.webPush = loadWebPushStore()
	}
	s.webMu.Unlock()
	if err := s.restartWebConsole(); err != nil {
		data.AppLogf("[backup] 导入后重启远程审核失败: %v", err)
	}
}

// loadWebPushStore 从磁盘读取推送密钥与订阅；缺失时生成新 VAPID（与 ensureWebPush 一致）。
func loadWebPushStore() *webPushStore {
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
	return st
}

// reloadBuiltinAISessionsFromDisk 强制用磁盘会话覆盖内存（导入恢复用）。
func (s *Service) reloadBuiltinAISessionsFromDisk() {
	if crypto.IsLocked() {
		return
	}
	s.ensureBuiltinAIRuntime()
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
	for id, cancel := range s.builtinAI.cancels {
		if cancel != nil {
			cancel()
		}
		delete(s.builtinAI.cancels, id)
		delete(s.builtinAI.gens, id)
	}
	s.builtinAI.sessions = loadBuiltinAISessionsFromDisk()
}
