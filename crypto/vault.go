package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"TNexus/data"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/argon2"
	"gopkg.in/yaml.v3"
)

const (
	keyringService      = "com.t-nexus.dek"
	keyringDEK          = "dek"
	keyringWrappedDEK   = "wrapped-dek"
	vaultMetaFile       = "vault_meta.yaml"
	secretsFallbackFile = "secrets.enc"

	argonThreads = 1
	argonKeyLen  = 32
	saltLen      = 16
	dekLen       = 32
)

// Argon2 开销做成变量，便于测试降档；生产保持默认值
var (
	argonMemoryKiB uint32 = 19 * 1024
	argonTime      uint32 = 2
)

// SetKDFCostForTest 仅供测试把 Argon2 开销降到最低，避免用例被 KDF 拖到十几秒。
// 生产代码不要调用。
func SetKDFCostForTest(memoryKiB, iterations uint32) {
	argonMemoryKiB = memoryKiB
	argonTime = iterations
}

// Status 凭据库状态（给前端）
type Status struct {
	Unlocked          bool   `json:"unlocked"`
	HasMasterPassword bool   `json:"hasMasterPassword"`
	Mode              string `json:"mode"` // basic | master
	IdleLockMinutes   int    `json:"idleLockMinutes"`
	KeyringBackend    string `json:"keyringBackend"`
	UnlockFailCount   int    `json:"unlockFailCount"`
	UnlockLockedUntil string `json:"unlockLockedUntil,omitempty"`
	CredentialAlgo    string `json:"credentialAlgo"`
	// InitError 启动初始化失败原因；非空表示凭据库目前不可用。
	// 不能让 InitVault 的失败只留在 stderr：用户会看到「已锁定」而找不到原因
	InitError string `json:"initError,omitempty"`
}

type metaFile struct {
	HasMasterPassword bool `yaml:"hasMasterPassword"`
	IdleLockMinutes   int  `yaml:"idleLockMinutes"`
}

type wrappedBlob struct {
	V1 string `json:"v1"`
}

type vault struct {
	mu             sync.RWMutex
	dek            []byte
	unlocked       bool
	hasMaster      bool
	idleMinutes    int
	backend        string
	failCount      int
	lockedUntil    time.Time
	lastActivity   time.Time
	configHomeFunc func() string
	// initErr 最近一次 InitVault 的失败原因（空表示正常）
	initErr string
}

var globalVault = &vault{
	configHomeFunc: defaultConfigHome,
	lastActivity:   time.Now(),
}

func defaultConfigHome() string {
	if v := strings.TrimSpace(os.Getenv("TNEXUS_CONFIG_HOME")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".t-nexus")
}

// SetConfigHomeFunc 测试注入
func SetConfigHomeFunc(fn func() string) {
	if fn == nil {
		return
	}
	globalVault.mu.Lock()
	globalVault.configHomeFunc = fn
	globalVault.mu.Unlock()
}

func (v *vault) home() string {
	if v.configHomeFunc != nil {
		return v.configHomeFunc()
	}
	return defaultConfigHome()
}

// InitVault 启动初始化
func InitVault() error {
	err := globalVault.init()
	globalVault.recordInitErr(err)
	return err
}

// recordInitErr 把初始化结果暴露到 GetStatus，供界面提示与重试；
// 成功时清空，让惰性恢复（如钥匙串重新可用）后提示自然消失。
func (v *vault) recordInitErr(err error) {
	v.mu.Lock()
	if err == nil {
		v.initErr = ""
	} else {
		v.initErr = err.Error()
	}
	v.mu.Unlock()
}

func (v *vault) init() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = os.MkdirAll(v.home(), 0700)
	meta := v.loadMetaLocked()
	v.hasMaster = meta.HasMasterPassword
	v.idleMinutes = meta.IdleLockMinutes

	if v.hasMaster {
		_, backend, _ := v.readKeyring(keyringWrappedDEK)
		// 钥匙串恢复可用时自动迁回：历史上钥匙串读写失败会把包装后的 DEK 落在兜底文件里，
		// 一旦落到兜底就不会自行回去，只能靠这里补救
		if backend == "file" && v.migrateKeyringLocked(keyringWrappedDEK) {
			backend = "keyring"
		}
		v.backend = backend
		v.unlocked = false
		v.dek = nil
		return nil
	}

	plain, backend, err := v.readKeyring(keyringDEK)
	if backend == "file" && err == nil && strings.TrimSpace(plain) != "" {
		if v.migrateKeyringLocked(keyringDEK) {
			backend = "keyring"
		}
	}
	v.backend = backend
	if err == nil && strings.TrimSpace(plain) != "" {
		raw, err := base64.StdEncoding.DecodeString(plain)
		if err == nil && len(raw) == dekLen {
			v.dek = raw
			v.unlocked = true
			v.lastActivity = time.Now()
			return nil
		}
	}

	dek := make([]byte, dekLen)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return err
	}
	if err := v.writeKeyring(keyringDEK, base64.StdEncoding.EncodeToString(dek)); err != nil {
		return err
	}
	v.dek = dek
	v.unlocked = true
	v.hasMaster = false
	v.lastActivity = time.Now()
	_ = v.saveMetaLocked()
	return nil
}

// GetStatus 当前状态
func GetStatus() Status {
	return globalVault.status()
}

func (v *vault) status() Status {
	v.mu.RLock()
	defer v.mu.RUnlock()
	st := Status{
		Unlocked:          v.unlocked,
		HasMasterPassword: v.hasMaster,
		Mode:              "basic",
		IdleLockMinutes:   v.idleMinutes,
		KeyringBackend:    v.backend,
		UnlockFailCount:   v.failCount,
		CredentialAlgo:    "AES-256-GCM",
		InitError:         v.initErr,
	}
	if v.hasMaster {
		st.Mode = "master"
	}
	if !v.lockedUntil.IsZero() && time.Now().Before(v.lockedUntil) {
		st.UnlockLockedUntil = v.lockedUntil.Format(time.RFC3339)
	}
	return st
}

// TouchActivity 重置空闲计时
func TouchActivity() {
	globalVault.mu.Lock()
	globalVault.lastActivity = time.Now()
	globalVault.mu.Unlock()
}

// CheckIdleLock 空闲锁定
func CheckIdleLock() bool {
	return globalVault.checkIdle()
}

func (v *vault) checkIdle() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked || v.idleMinutes <= 0 || !v.hasMaster {
		return false
	}
	if time.Since(v.lastActivity) < time.Duration(v.idleMinutes)*time.Minute {
		return false
	}
	v.clearDEKLocked()
	return true
}

// Lock 清空内存 DEK
func Lock() {
	globalVault.mu.Lock()
	defer globalVault.mu.Unlock()
	globalVault.clearDEKLocked()
}

func (v *vault) clearDEKLocked() {
	if len(v.dek) > 0 {
		zero(v.dek)
	}
	v.dek = nil
	v.unlocked = false
}

// Unlock 解锁
func Unlock(masterPassword string) error {
	return globalVault.unlock(masterPassword)
}

func (v *vault) unlock(masterPassword string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.checkRateLocked(); err != nil {
		return err
	}
	if v.hasMaster {
		wrapped, backend, err := v.readKeyring(keyringWrappedDEK)
		if backend == "file" && err == nil && wrapped != "" && v.migrateKeyringLocked(keyringWrappedDEK) {
			backend = "keyring"
		}
		v.backend = backend
		if err != nil || wrapped == "" {
			v.recordFailLocked()
			return ErrBadPassword
		}
		dek, err := unwrapDEK(wrapped, masterPassword)
		if err != nil {
			v.recordFailLocked()
			return ErrBadPassword
		}
		v.dek = dek
		v.unlocked = true
		v.failCount = 0
		v.lockedUntil = time.Time{}
		v.lastActivity = time.Now()
		return nil
	}
	plain, backend, err := v.readKeyring(keyringDEK)
	if backend == "file" && err == nil && plain != "" && v.migrateKeyringLocked(keyringDEK) {
		backend = "keyring"
	}
	v.backend = backend
	if err != nil || plain == "" {
		return fmt.Errorf("无法读取 DEK: %w", err)
	}
	raw, err := base64.StdEncoding.DecodeString(plain)
	if err != nil || len(raw) != dekLen {
		return ErrInvalidKey
	}
	v.dek = raw
	v.unlocked = true
	v.lastActivity = time.Now()
	return nil
}

func (v *vault) checkRateLocked() error {
	if !v.lockedUntil.IsZero() && time.Now().Before(v.lockedUntil) {
		return ErrRateLimited
	}
	return nil
}

func (v *vault) recordFailLocked() {
	v.failCount++
	switch {
	case v.failCount >= 10:
		v.lockedUntil = time.Now().Add(5 * time.Minute)
	case v.failCount >= 3:
		v.lockedUntil = time.Now().Add(10 * time.Second)
	}
}

// SetMasterPassword 启用主密码
func SetMasterPassword(password, confirm string) error {
	if strings.TrimSpace(password) == "" {
		return fmt.Errorf("主密码不能为空")
	}
	if password != confirm {
		return fmt.Errorf("两次输入的主密码不一致")
	}
	return globalVault.setMaster(password)
}

func (v *vault) setMaster(password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.hasMaster {
		return ErrHasMaster
	}
	if !v.unlocked || len(v.dek) != dekLen {
		return ErrLocked
	}
	blob, err := wrapDEK(v.dek, password)
	if err != nil {
		return err
	}
	if err := v.writeKeyring(keyringWrappedDEK, blob); err != nil {
		return err
	}
	_ = v.deleteKeyring(keyringDEK)
	v.hasMaster = true
	return v.saveMetaLocked()
}

// DisableMasterPassword 关闭主密码
func DisableMasterPassword(password string) error {
	return globalVault.disableMaster(password)
}

// ChangeMasterPassword 修改主密码
func ChangeMasterPassword(oldPass, newPass, confirm string) error {
	if newPass != confirm {
		return fmt.Errorf("两次输入的新主密码不一致")
	}
	if strings.TrimSpace(newPass) == "" {
		return fmt.Errorf("新主密码不能为空")
	}
	return globalVault.changeMaster(oldPass, newPass)
}

func (v *vault) changeMaster(oldPass, newPass string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.hasMaster {
		return ErrNoMaster
	}
	if err := v.checkRateLocked(); err != nil {
		return err
	}
	wrapped, _, err := v.readKeyring(keyringWrappedDEK)
	if err != nil || wrapped == "" {
		return ErrBadPassword
	}
	dek, err := unwrapDEK(wrapped, oldPass)
	if err != nil {
		v.recordFailLocked()
		return ErrBadPassword
	}
	blob, err := wrapDEK(dek, newPass)
	if err != nil {
		zero(dek)
		return err
	}
	if err := v.writeKeyring(keyringWrappedDEK, blob); err != nil {
		zero(dek)
		return err
	}
	if v.unlocked {
		zero(v.dek)
		v.dek = dek
	} else {
		zero(dek)
	}
	v.failCount = 0
	v.lockedUntil = time.Time{}
	return nil
}

func (v *vault) disableMaster(password string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.hasMaster {
		return ErrNoMaster
	}
	if err := v.checkRateLocked(); err != nil {
		return err
	}
	wrapped, _, err := v.readKeyring(keyringWrappedDEK)
	if err != nil || wrapped == "" {
		v.recordFailLocked()
		return ErrBadPassword
	}
	dek, err := unwrapDEK(wrapped, password)
	if err != nil {
		v.recordFailLocked()
		return ErrBadPassword
	}
	if err := v.writeKeyring(keyringDEK, base64.StdEncoding.EncodeToString(dek)); err != nil {
		zero(dek)
		return err
	}
	_ = v.deleteKeyring(keyringWrappedDEK)
	v.hasMaster = false
	v.dek = dek
	v.unlocked = true
	v.failCount = 0
	v.lockedUntil = time.Time{}
	v.lastActivity = time.Now()
	return v.saveMetaLocked()
}

// SetIdleLockMinutes 空闲锁定分钟
func SetIdleLockMinutes(minutes int) error {
	if minutes < 0 {
		minutes = 0
	}
	globalVault.mu.Lock()
	defer globalVault.mu.Unlock()
	globalVault.idleMinutes = minutes
	return globalVault.saveMetaLocked()
}

// ResetForgotMasterPassword 忘记主密码：不校验旧密码，销毁 Wrapped DEK，生成新 DEK 并回到基础模式。
// 调用方必须先清空全部凭据密文；此操作不可恢复。
func ResetForgotMasterPassword() error {
	return globalVault.resetForgotMaster()
}

func (v *vault) resetForgotMaster() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	dek := make([]byte, dekLen)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return err
	}
	v.clearDEKLocked()
	v.dek = dek
	v.unlocked = true
	v.hasMaster = false
	v.failCount = 0
	v.lockedUntil = time.Time{}
	v.lastActivity = time.Now()
	_ = v.deleteKeyring(keyringWrappedDEK)
	_ = v.deleteKeyring(keyringDEK)
	if err := v.writeKeyring(keyringDEK, base64.StdEncoding.EncodeToString(dek)); err != nil {
		return err
	}
	return v.saveMetaLocked()
}

func requireDEK() ([]byte, error) {
	return globalVault.requireDEK()
}

func (v *vault) requireDEK() ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.unlocked && len(v.dek) == dekLen {
		return v.dek, nil
	}
	if !v.hasMaster {
		plain, backend, err := v.readKeyring(keyringDEK)
		v.backend = backend
		if err == nil && plain != "" {
			raw, err := base64.StdEncoding.DecodeString(plain)
			if err == nil && len(raw) == dekLen {
				v.dek = raw
				v.unlocked = true
				v.lastActivity = time.Now()
				// 惰性恢复成功：启动时的初始化失败不再成立
				v.initErr = ""
				return v.dek, nil
			}
		}
	}
	// 初始化失败时给出真实原因，否则用户只会看到「已锁定」而无从下手
	if strings.TrimSpace(v.initErr) != "" {
		return nil, fmt.Errorf("凭据库初始化失败（%s），请到「凭据库」页重新初始化", v.initErr)
	}
	return nil, ErrLocked
}

func wrapDEK(dek []byte, password string) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", err
	}
	kek := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	ct, err := gcmSeal(kek, dek)
	zero(kek)
	if err != nil {
		return "", err
	}
	blob := append(append([]byte{}, salt...), ct...)
	payload, _ := json.Marshal(wrappedBlob{V1: base64.StdEncoding.EncodeToString(blob)})
	return string(payload), nil
}

func unwrapDEK(blobJSON, password string) ([]byte, error) {
	var wb wrappedBlob
	if err := json.Unmarshal([]byte(blobJSON), &wb); err != nil {
		return nil, ErrBadPassword
	}
	raw, err := base64.StdEncoding.DecodeString(wb.V1)
	if err != nil || len(raw) < saltLen+12+16 {
		return nil, ErrBadPassword
	}
	salt, rest := raw[:saltLen], raw[saltLen:]
	kek := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	dek, err := gcmOpen(kek, rest)
	zero(kek)
	if err != nil || len(dek) != dekLen {
		return nil, ErrBadPassword
	}
	return dek, nil
}

// --- keyring / file fallback ---

func forceFileKeyring() bool {
	return strings.TrimSpace(os.Getenv("TNEXUS_FORCE_FILE_KEYRING")) != ""
}

// migrateKeyringLocked 把兜底文件里的密钥迁回系统钥匙串，成功返回 true。
// 只应在「钥匙串读不到、兜底文件可读」时调用——此时兜底里才是权威值，
// 直接拿兜底值覆盖钥匙串，顺带修掉钥匙串里可能残留的旧值。
func (v *vault) migrateKeyringLocked(user string) bool {
	if forceFileKeyring() {
		return false
	}
	val, err := v.readFallback(user)
	if err != nil || strings.TrimSpace(val) == "" {
		return false
	}
	if err := keyring.Set(keyringService, user, val); err != nil {
		return false
	}
	// 回读确认写进去的就是同一个值，否则不能删兜底，避免把唯一可用的密钥弄丢
	back, err := keyring.Get(keyringService, user)
	if err != nil || back != val {
		return false
	}
	_ = v.deleteFallback(user)
	if user == keyringWrappedDEK {
		// 主密码模式下明文 DEK 不应继续留在任何地方，否则等于绕过主密码
		_ = keyring.Delete(keyringService, keyringDEK)
		_ = v.deleteFallback(keyringDEK)
	}
	return true
}

func (v *vault) metaPath() string {
	return filepath.Join(v.home(), vaultMetaFile)
}

func (v *vault) fallbackPath() string {
	return filepath.Join(v.home(), secretsFallbackFile)
}

func (v *vault) loadMetaLocked() metaFile {
	var m metaFile
	b, err := os.ReadFile(v.metaPath())
	if err != nil {
		return m
	}
	_ = yaml.Unmarshal(b, &m)
	return m
}

func (v *vault) saveMetaLocked() error {
	m := metaFile{HasMasterPassword: v.hasMaster, IdleLockMinutes: v.idleMinutes}
	b, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	return data.WriteFileAtomic(v.metaPath(), b, 0600)
}

type fallbackDoc struct {
	DEK        string `json:"dek,omitempty"`
	WrappedDEK string `json:"wrappedDek,omitempty"`
}

func (v *vault) writeKeyring(user, value string) error {
	if !forceFileKeyring() {
		if err := keyring.Set(keyringService, user, value); err == nil {
			v.backend = "keyring"
			_ = os.Remove(v.fallbackPath())
			return nil
		}
	}
	v.backend = "file"
	return v.writeFallback(user, value)
}

func (v *vault) readKeyring(user string) (value, backend string, err error) {
	if !forceFileKeyring() {
		val, e := keyring.Get(keyringService, user)
		if e == nil && val != "" {
			_ = os.Remove(v.fallbackPath())
			return val, "keyring", nil
		}
	}
	val, e := v.readFallback(user)
	if e != nil {
		return "", "file", e
	}
	return val, "file", nil
}

func (v *vault) deleteKeyring(user string) error {
	if !forceFileKeyring() {
		_ = keyring.Delete(keyringService, user)
	}
	return v.deleteFallback(user)
}

func machineFallbackKey() []byte {
	host, _ := os.Hostname()
	sum := sha256.Sum256([]byte("t-nexus-dek-fallback|" + host + "|" + runtime.GOOS + "|" + runtime.GOARCH))
	return sum[:]
}

func (v *vault) writeFallback(user, value string) error {
	doc, _ := v.loadFallbackDoc()
	enc, err := sealFallbackBlob(value)
	if err != nil {
		return err
	}
	switch user {
	case keyringDEK:
		doc.DEK = enc
		doc.WrappedDEK = ""
	case keyringWrappedDEK:
		doc.WrappedDEK = enc
		doc.DEK = ""
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	return data.WriteFileAtomic(v.fallbackPath(), b, 0600)
}

func (v *vault) readFallback(user string) (string, error) {
	doc, err := v.loadFallbackDoc()
	if err != nil {
		return "", err
	}
	var enc string
	switch user {
	case keyringDEK:
		enc = doc.DEK
	case keyringWrappedDEK:
		enc = doc.WrappedDEK
	}
	if enc == "" {
		return "", fmt.Errorf("fallback empty")
	}
	return openFallbackBlob(enc)
}

func (v *vault) deleteFallback(user string) error {
	doc, err := v.loadFallbackDoc()
	if err != nil {
		return nil
	}
	switch user {
	case keyringDEK:
		doc.DEK = ""
	case keyringWrappedDEK:
		doc.WrappedDEK = ""
	}
	if doc.DEK == "" && doc.WrappedDEK == "" {
		_ = os.Remove(v.fallbackPath())
		return nil
	}
	b, _ := json.Marshal(doc)
	return data.WriteFileAtomic(v.fallbackPath(), b, 0600)
}

func (v *vault) loadFallbackDoc() (fallbackDoc, error) {
	var doc fallbackDoc
	b, err := os.ReadFile(v.fallbackPath())
	if err != nil {
		return doc, err
	}
	_ = json.Unmarshal(b, &doc)
	return doc, nil
}

func sealFallbackBlob(plain string) (string, error) {
	ct, err := gcmSeal(machineFallbackKey(), []byte(plain))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(ct), nil
}

func openFallbackBlob(enc string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	pt, err := gcmOpen(machineFallbackKey(), raw)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}
