package builtinai

import (
	"encoding/json"
	"os"
	"sort"
	"strings"

	"TNexus/crypto"
	"TNexus/mcp/storekit"
)

type sessionsFileData struct {
	Sessions []Session `json:"sessions"`
}

func sessionsPath() (string, error) {
	root, err := storekit.HomeDir()
	if err != nil {
		return "", err
	}
	return storekit.Join(root, SessionsEnc), nil
}

func sessionsLegacyPath() (string, error) {
	root, err := storekit.HomeDir()
	if err != nil {
		return "", err
	}
	return storekit.Join(root, SessionsLeg), nil
}

// LoadSessionsFromDisk 解密载入；锁定时返回空
func LoadSessionsFromDisk() map[string]*Session {
	out := map[string]*Session{}
	if crypto.IsLocked() {
		return out
	}
	if sess := DecodeSessionsBlob(readEncrypted()); len(sess) > 0 {
		MigrateLegacyTitles(sess, storekit.Clip, clipRunes)
		return sess
	}
	legacy := readLegacyPlain()
	if len(legacy) == 0 {
		return out
	}
	out = DecodeSessionsBlob(legacy)
	MigrateLegacyTitles(out, storekit.Clip, clipRunes)
	if len(out) > 0 {
		PersistSessions(out)
	}
	return out
}

func readEncrypted() []byte {
	path, err := sessionsPath()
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

func readLegacyPlain() []byte {
	path, err := sessionsLegacyPath()
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	return b
}

func removeLegacy() {
	path, err := sessionsLegacyPath()
	if err != nil {
		return
	}
	_ = os.Remove(path)
}

// DecodeSessionsBlob 解析会话 JSON
func DecodeSessionsBlob(b []byte) map[string]*Session {
	out := map[string]*Session{}
	if len(b) == 0 {
		return out
	}
	var f sessionsFileData
	if json.Unmarshal(b, &f) != nil {
		return out
	}
	for i := range f.Sessions {
		sess := f.Sessions[i]
		if strings.TrimSpace(sess.ID) == "" {
			continue
		}
		sess.Running = false
		if len(sess.Messages) > MaxMsgs {
			sess.Messages = sess.Messages[len(sess.Messages)-MaxMsgs:]
		}
		cp := sess
		out[sess.ID] = &cp
	}
	return out
}

// PersistSessions 加密落盘（调用方须已持锁）
func PersistSessions(sessions map[string]*Session) {
	if sessions == nil {
		return
	}
	list := make([]Session, 0, len(sessions))
	for _, sess := range sessions {
		if sess == nil {
			continue
		}
		cp := *sess
		cp.Running = false
		if len(cp.Messages) > MaxMsgs {
			cp.Messages = cp.Messages[len(cp.Messages)-MaxMsgs:]
			cp.Truncated = true
			sess.Truncated = true
		}
		list = append(list, cp)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UpdatedAt > list[j].UpdatedAt })
	if len(list) > MaxSessions {
		keep := map[string]struct{}{}
		for _, sess := range list[:MaxSessions] {
			keep[sess.ID] = struct{}{}
		}
		for id := range sessions {
			if _, ok := keep[id]; !ok {
				delete(sessions, id)
			}
		}
		list = list[:MaxSessions]
	}
	if crypto.IsLocked() {
		return
	}
	path, err := sessionsPath()
	if err != nil {
		return
	}
	raw, err := json.Marshal(sessionsFileData{Sessions: list})
	if err != nil {
		return
	}
	enc, err := crypto.EncryptText(string(raw))
	if err != nil || enc == "" {
		return
	}
	if err := storekit.WriteFileAtomic(path, []byte(enc), 0600); err != nil {
		return
	}
	removeLegacy()
}

// MigrateLegacyTitles 旧字节截断标题 → rune 截断
func MigrateLegacyTitles(sessions map[string]*Session, clipBytes func(string, int) string, clipR func(string, int) string) {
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
		if first == "" || sess.Title != clipBytes(first, 24) {
			continue
		}
		sess.Title = clipR(first, 40)
	}
}

// ClipRunes 按 rune 截断并加省略号
func ClipRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

func clipRunes(s string, max int) string { return ClipRunes(s, max) }

// SessionsPath 加密会话路径（测试用）
func SessionsPath() (string, error) { return sessionsPath() }

// SessionsLegacyPath 旧明文路径
func SessionsLegacyPath() (string, error) { return sessionsLegacyPath() }

// ReadEncryptedSessions 读加密明文
func ReadEncryptedSessions() []byte { return readEncrypted() }
