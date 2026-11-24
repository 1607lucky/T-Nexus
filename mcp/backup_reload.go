package mcp

import (
	"TNexus/crypto"
	"TNexus/data"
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

// reloadBuiltinAISessionsFromDisk 强制用磁盘会话覆盖内存（导入恢复用）。
func (s *Service) reloadBuiltinAISessionsFromDisk() {
	if crypto.IsLocked() {
		return
	}
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	for id, cancel := range s.builtinAI.Cancels {
		if cancel != nil {
			cancel()
		}
		delete(s.builtinAI.Cancels, id)
		delete(s.builtinAI.Gens, id)
	}
	s.builtinAI.Sessions = loadBuiltinAISessionsFromDisk()
}
