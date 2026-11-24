package mcp

import (
	"TNexus/crypto"
	"TNexus/mcp/builtinai"
)

func builtinAISessionsPath() (string, error)       { return builtinai.SessionsPath() }
func builtinAISessionsLegacyPath() (string, error) { return builtinai.SessionsLegacyPath() }

func loadBuiltinAISessionsFromDisk() map[string]*BuiltinAISession {
	return builtinai.LoadSessionsFromDisk()
}

func decodeBuiltinAISessionsBlob(b []byte) map[string]*BuiltinAISession {
	return builtinai.DecodeSessionsBlob(b)
}

func readBuiltinAISessionsEncrypted() []byte {
	return builtinai.ReadEncryptedSessions()
}

func (s *Service) persistBuiltinAISessionsLocked() {
	if s.builtinAI == nil {
		return
	}
	builtinai.PersistSessions(s.builtinAI.Sessions)
}

func (s *Service) persistBuiltinAISessions() {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	s.persistBuiltinAISessionsLocked()
}

// PersistBuiltinAISessions 对外：锁定前等场景强制加密落盘
func (s *Service) PersistBuiltinAISessions() {
	s.persistBuiltinAISessions()
}

// ReloadBuiltinAISessionsAfterUnlock 凭据库解锁后把加密会话载回内存（若尚未有会话）
func (s *Service) ReloadBuiltinAISessionsAfterUnlock() {
	if crypto.IsLocked() {
		return
	}
	s.ensureBuiltinAIRuntime()
	s.builtinAI.Mu.Lock()
	defer s.builtinAI.Mu.Unlock()
	if len(s.builtinAI.Sessions) > 0 {
		return
	}
	loaded := builtinai.DecodeSessionsBlob(builtinai.ReadEncryptedSessions())
	for id, sess := range loaded {
		s.builtinAI.Sessions[id] = sess
	}
}

// ClearBuiltinAISessionsOnLock 锁定时清内存会话并取消生成
func (s *Service) ClearBuiltinAISessionsOnLock() {
	if s == nil {
		return
	}
	s.lifeMu.Lock()
	rt := s.builtinAI
	s.lifeMu.Unlock()
	if rt != nil {
		rt.ClearOnLock()
	}
}
