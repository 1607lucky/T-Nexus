package approve

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

// Memory 限时审批记忆：人对某个「工具 + 目标 + 操作内容」批准后，
// 在有效期内遇到完全相同的操作直接放行，避免高频改动反复弹窗。
// 高危操作（sudo、无 WHERE 的 DML、流水线）不写入记忆。
type Memory struct {
	mu      sync.Mutex
	entries map[string]time.Time
}

// NewMemory 新建空记忆
func NewMemory() *Memory {
	return &Memory{entries: map[string]time.Time{}}
}

// MemoryKey 用工具 + 目标 + 操作内容哈希构成键；不在内存里保留命令明文。
func MemoryKey(tool, server, preview string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(preview)))
	return tool + "|" + strings.TrimSpace(server) + "|" + hex.EncodeToString(sum[:8])
}

// Remember 写入记忆
func (m *Memory) Remember(key string, ttl time.Duration) {
	if m == nil || key == "" || ttl <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for k, until := range m.entries {
		if !until.After(now) {
			delete(m.entries, k)
		}
	}
	m.entries[key] = now.Add(ttl)
}

// Hit 判断是否在记忆有效期内；有效期内同一操作可连续免问。
func (m *Memory) Hit(key string) bool {
	if m == nil || key == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	until, ok := m.entries[key]
	if !ok {
		return false
	}
	if !until.After(time.Now()) {
		delete(m.entries, key)
		return false
	}
	return true
}

// Clear 清空
func (m *Memory) Clear() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.entries = map[string]time.Time{}
	m.mu.Unlock()
}
