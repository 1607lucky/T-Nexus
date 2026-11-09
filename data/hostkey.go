package data

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

var hostKeyUnknownRe = regexp.MustCompile(`未知主机密钥\s+([^（]+)（指纹\s+(SHA256:[A-Za-z0-9+/=]+)）`)

// HostKeyUnknownError 未知主机密钥，需用户确认信任
type HostKeyUnknownError struct {
	Host        string
	Port        int
	Fingerprint string
}

func (e *HostKeyUnknownError) Error() string {
	return fmt.Sprintf("未知主机密钥 %s:%d（指纹 %s），请在连接前信任该主机", e.Host, e.Port, e.Fingerprint)
}

// ParseHostKeyUnknownError 解析未知主机密钥错误
func ParseHostKeyUnknownError(err error) *HostKeyUnknownError {
	if err == nil {
		return nil
	}
	var hk *HostKeyUnknownError
	if errors.As(err, &hk) && hk != nil {
		return hk
	}
	m := hostKeyUnknownRe.FindStringSubmatch(err.Error())
	if m == nil {
		return nil
	}
	hostPort := strings.TrimSpace(m[1])
	host := hostPort
	port := 22
	if i := strings.LastIndex(hostPort, ":"); i >= 0 {
		host = strings.TrimSpace(hostPort[:i])
		if p, e := strconv.Atoi(strings.TrimSpace(hostPort[i+1:])); e == nil && p > 0 {
			port = p
		}
	}
	return &HostKeyUnknownError{Host: host, Port: port, Fingerprint: m[2]}
}

// KnownHostRecord 已信任主机
type KnownHostRecord struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Fingerprint string `json:"fingerprint"`
}

// HostKeyManager 管理 ~/.t-nexus/known_hosts.json
type HostKeyManager struct {
	mu           sync.RWMutex
	hosts        map[string]string
	sessionHosts map[string]string
}

var globalHostKeyManager = NewHostKeyManager()

// GlobalHostKeyManager 全局管理器
func GlobalHostKeyManager() *HostKeyManager { return globalHostKeyManager }

// NewHostKeyManager 创建并加载
func NewHostKeyManager() *HostKeyManager {
	m := &HostKeyManager{
		hosts:        make(map[string]string),
		sessionHosts: make(map[string]string),
	}
	_ = m.Load()
	return m
}

func hostKeyAddr(host string, port int) string {
	if port <= 0 {
		port = 22
	}
	return fmt.Sprintf("%s:%d", strings.TrimSpace(host), port)
}

// FingerprintSHA256 OpenSSH 格式指纹
func FingerprintSHA256(key ssh.PublicKey) string {
	sum := sha256.Sum256(key.Marshal())
	return "SHA256:" + base64.StdEncoding.EncodeToString(sum[:])
}

func (m *HostKeyManager) path() string {
	root, err := ConfigHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "known_hosts.json")
}

// Load 从磁盘加载
func (m *HostKeyManager) Load() error {
	p := m.path()
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var list []KnownHostRecord
	if json.Unmarshal(b, &list) != nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hosts = make(map[string]string)
	for _, rec := range list {
		if rec.Fingerprint != "" {
			m.hosts[hostKeyAddr(rec.Host, rec.Port)] = rec.Fingerprint
		}
	}
	return nil
}

func (m *HostKeyManager) saveLocked() error {
	list := make([]KnownHostRecord, 0, len(m.hosts))
	for addr, fp := range m.hosts {
		host, port := splitHostPort(addr)
		list = append(list, KnownHostRecord{Host: host, Port: port, Fingerprint: fp})
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(m.path(), b, 0600)
}

func splitHostPort(addr string) (string, int) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, 22
	}
	port := 22
	fmt.Sscanf(portStr, "%d", &port)
	return host, port
}

// List 全部已信任
func (m *HostKeyManager) List() []KnownHostRecord {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]KnownHostRecord, 0, len(m.hosts))
	for addr, fp := range m.hosts {
		host, port := splitHostPort(addr)
		out = append(out, KnownHostRecord{Host: host, Port: port, Fingerprint: fp})
	}
	return out
}

// Trust 持久信任
func (m *HostKeyManager) Trust(host string, port int, fingerprint string) error {
	addr := hostKeyAddr(host, port)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hosts[addr] = strings.TrimSpace(fingerprint)
	delete(m.sessionHosts, addr)
	return m.saveLocked()
}

// TrustSession 会话级信任
func (m *HostKeyManager) TrustSession(host string, port int, fingerprint string) {
	addr := hostKeyAddr(host, port)
	m.mu.Lock()
	m.sessionHosts[addr] = strings.TrimSpace(fingerprint)
	m.mu.Unlock()
}

// Remove 移除信任
func (m *HostKeyManager) Remove(host string, port int) error {
	addr := hostKeyAddr(host, port)
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.hosts, addr)
	delete(m.sessionHosts, addr)
	return m.saveLocked()
}

// Callback SSH HostKeyCallback
func (m *HostKeyManager) Callback() ssh.HostKeyCallback {
	return func(hostname string, _ net.Addr, key ssh.PublicKey) error {
		host, port := splitHostPort(hostname)
		fp := FingerprintSHA256(key)
		addr := hostKeyAddr(host, port)
		m.mu.RLock()
		expected, ok := m.hosts[addr]
		if !ok {
			expected, ok = m.sessionHosts[addr]
		}
		m.mu.RUnlock()
		if !ok {
			return &HostKeyUnknownError{Host: host, Port: port, Fingerprint: fp}
		}
		if expected != fp {
			_ = m.Remove(host, port)
			return &HostKeyUnknownError{Host: host, Port: port, Fingerprint: fp}
		}
		return nil
	}
}
