package mcp

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strings"

	"TNexus/crypto"
	"TNexus/data"
)

const (
	builtinAISessionsFile   = "builtin_ai_sessions.enc"
	builtinAISessionsLegacy = "builtin_ai_sessions.json"
	builtinAIMaxSessions    = 40
	builtinAIMaxMsgs        = 200
)

type builtinAISessionsFileData struct {
	Sessions []BuiltinAISession `json:"sessions"`
}

func builtinAISessionsPath() (string, error) {
	root, err := homeDir()
	if err != nil {
		return "", err
	}
	return join(root, builtinAISessionsFile), nil
}

func builtinAISessionsLegacyPath() (string, error) {
	root, err := homeDir()
	if err != nil {
		return "", err
	}
	return join(root, builtinAISessionsLegacy), nil
}

func loadBuiltinAISessionsFromDisk() map[string]*BuiltinAISession {
	out := map[string]*BuiltinAISession{}
	// 凭据库锁定时无法解密，不落明文缓存
	if crypto.IsLocked() {
		return out
	}
	if sess := decodeBuiltinAISessionsBlob(readBuiltinAISessionsEncrypted()); len(sess) > 0 {
		migrateLegacySessionTitles(sess)
		return sess
	}
	// 迁移旧明文 json → 加密后删除
	legacy := readBuiltinAISessionsLegacyPlain()
	if len(legacy) == 0 {
		return out
	}
	out = decodeBuiltinAISessionsBlob(legacy)
	migrateLegacySessionTitles(out)
	if len(out) > 0 {
		// 立刻加密落盘并清掉明文
		tmp := &Service{builtinAI: &builtinAIRuntime{
			sessions:      out,
			cancels:       map[string]func(){},
			gens:          map[string]uint64{},
			reviewCancels: map[string]context.CancelFunc{},
			reviewGens:    map[string]uint64{},
		}}
		tmp.persistBuiltinAISessionsLocked()
	}
	return out
}

// migrateLegacySessionTitles 把旧规则（字节截断 24 字 + …）生成的会话标题重算为
// rune 截断 40 字，让历史会话也能在主区完整展示。
// 仅当标题与旧规则逐字一致时才改，不覆盖用户手动重命名的标题；同函数幂等，可反复调用。
func migrateLegacySessionTitles(sessions map[string]*BuiltinAISession) {
	for _, sess := range sessions {
		if sess == nil || sess.Title == "" || len(sess.Messages) == 0 {
			continue
		}
		first := ""
		for _, m := range sess.Messages {
			if m.Role == "user" && strings.TrimSpace(m.Content) != "" {
				first = m.Content
				break
			}
		}
		if first == "" || sess.Title != clip(first, 24) {
			continue
		}
		sess.Title = clipRunes(first, 40)
	}
}

func readBuiltinAISessionsEncrypted() []byte {
	path, err := builtinAISessionsPath()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	plain, err := crypto.DecryptText(strings.TrimSpace(string(b)))
	if err != nil || plain == "" {
		return nil
	}
	return []byte(plain)
}

func readBuiltinAISessionsLegacyPlain() []byte {
	path, err := builtinAISessionsLegacyPath()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	return b
}

func removeBuiltinAISessionsLegacy() {
	path, err := builtinAISessionsLegacyPath()
	if err != nil {
		return
	}
	_ = os.Remove(path)
}

func decodeBuiltinAISessionsBlob(b []byte) map[string]*BuiltinAISession {
	out := map[string]*BuiltinAISession{}
	if len(b) == 0 {
		return out
	}
	var f builtinAISessionsFileData
	if json.Unmarshal(b, &f) != nil {
		return out
	}
	for i := range f.Sessions {
		sess := f.Sessions[i]
		if strings.TrimSpace(sess.ID) == "" {
			continue
		}
		sess.Running = false
		if len(sess.Messages) > builtinAIMaxMsgs {
			sess.Messages = sess.Messages[len(sess.Messages)-builtinAIMaxMsgs:]
		}
		cp := sess
		out[sess.ID] = &cp
	}
	return out
}

func (s *Service) persistBuiltinAISessionsLocked() {
	if s.builtinAI == nil {
		return
	}
	list := make([]BuiltinAISession, 0, len(s.builtinAI.sessions))
	for _, sess := range s.builtinAI.sessions {
		if sess == nil {
			continue
		}
		cp := *sess
		cp.Running = false
		if len(cp.Messages) > builtinAIMaxMsgs {
			cp.Messages = cp.Messages[len(cp.Messages)-builtinAIMaxMsgs:]
			cp.Truncated = true
			sess.Truncated = true
		}
		list = append(list, cp)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UpdatedAt > list[j].UpdatedAt })
	if len(list) > builtinAIMaxSessions {
		keep := map[string]struct{}{}
		for _, sess := range list[:builtinAIMaxSessions] {
			keep[sess.ID] = struct{}{}
		}
		for id := range s.builtinAI.sessions {
			if _, ok := keep[id]; !ok {
				delete(s.builtinAI.sessions, id)
			}
		}
		list = list[:builtinAIMaxSessions]
	}
	// 锁定时不写盘，避免退回明文或写失败半文件
	if crypto.IsLocked() {
		return
	}
	path, err := builtinAISessionsPath()
	if err != nil {
		return
	}
	raw, err := json.Marshal(builtinAISessionsFileData{Sessions: list})
	if err != nil {
		return
	}
	enc, err := crypto.EncryptText(string(raw))
	if err != nil || enc == "" {
		return
	}
	if err := data.WriteFileAtomic(path, []byte(enc), 0600); err != nil {
		return
	}
	removeBuiltinAISessionsLegacy()
}

func (s *Service) persistBuiltinAISessions() {
	s.ensureBuiltinAIRuntime()
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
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
	s.builtinAI.mu.Lock()
	defer s.builtinAI.mu.Unlock()
	if len(s.builtinAI.sessions) > 0 {
		return
	}
	loaded := decodeBuiltinAISessionsBlob(readBuiltinAISessionsEncrypted())
	for id, sess := range loaded {
		s.builtinAI.sessions[id] = sess
	}
}

// ClearBuiltinAISessionsOnLock 锁定时清内存会话并取消生成，避免明文对话留在进程里
func (s *Service) ClearBuiltinAISessionsOnLock() {
	if s == nil {
		return
	}
	s.lifeMu.Lock()
	rt := s.builtinAI
	s.lifeMu.Unlock()
	if rt == nil {
		return
	}
	rt.mu.Lock()
	cancels := make([]func(), 0, len(rt.cancels))
	for id, cancel := range rt.cancels {
		if cancel != nil {
			cancels = append(cancels, cancel)
		}
		delete(rt.cancels, id)
	}
	rt.gens = map[string]uint64{}
	reviewCancels := make([]context.CancelFunc, 0, len(rt.reviewCancels))
	for id, cancel := range rt.reviewCancels {
		if cancel != nil {
			reviewCancels = append(reviewCancels, cancel)
		}
		delete(rt.reviewCancels, id)
	}
	rt.reviewGens = map[string]uint64{}
	rt.sessions = map[string]*BuiltinAISession{}
	rt.mu.Unlock()
	for _, c := range cancels {
		c()
	}
	for _, c := range reviewCancels {
		c()
	}
}
