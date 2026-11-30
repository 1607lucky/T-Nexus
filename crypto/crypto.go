package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"sync"
)

var (
	ErrEmptyData     = errors.New("数据为空")
	ErrInvalidKey    = errors.New("无效的加密密钥")
	ErrInvalidData   = errors.New("无效的数据格式")
	ErrDataTooShort  = errors.New("数据长度不足")
	ErrDecryptFailed = errors.New("解密失败")
	ErrLocked        = errors.New("凭据库已锁定，请先解锁")
	ErrBadPassword   = errors.New("主密码错误")
	ErrRateLimited   = errors.New("尝试次数过多，请稍后再试")
	ErrNoMaster      = errors.New("未启用主密码")
	ErrHasMaster     = errors.New("已启用主密码")
)

// 遗留硬编码密钥：仅用于迁移读旧密文
var legacyKey = []byte("TNexusDevKey!!ChangeMeInProd!32b") // 32 bytes，与早期固定 DEK 一致

// RemoteCipher 本地拿不到 DEK 时，把加解密转交给已经解锁的 T-Nexus 桌面进程。
// stdio 侧车（Claude Code / Qoder / Codex）是独立进程，主密码模式下永远解不开本地凭据库；
// 只有通过这个接口让「桌面解锁 = 侧车可用」，桌面一锁则立刻失效。
type RemoteCipher interface {
	// Seal 由桌面加密明文
	Seal(plain string) (string, error)
	// Reveal 由桌面解密密文
	Reveal(cipherText string) (string, error)
	// Unlocked 桌面凭据库当前是否已解锁
	Unlocked() bool
}

var (
	remoteMu     sync.RWMutex
	remoteCipher RemoteCipher
)

// SetRemoteCipher 注入远程加解密实现（仅 stdio 侧车调用；桌面进程保持为空）
func SetRemoteCipher(rc RemoteCipher) {
	remoteMu.Lock()
	remoteCipher = rc
	remoteMu.Unlock()
}

func currentRemoteCipher() RemoteCipher {
	remoteMu.RLock()
	defer remoteMu.RUnlock()
	return remoteCipher
}

// EncryptText 加密文本 → base64(nonce||ciphertext)
func EncryptText(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	key, err := requireDEK()
	if err != nil {
		// 侧车拿不到 DEK：交给已解锁的桌面端加密
		if rc := currentRemoteCipher(); rc != nil {
			return rc.Seal(plain)
		}
		return "", err
	}
	return encryptWithKey(plain, key)
}

// DecryptText 解密；优先当前 DEK，失败则尝试遗留密钥
func DecryptText(encryptedStr string) (string, error) {
	if encryptedStr == "" {
		return "", nil
	}
	key, err := requireDEK()
	if err != nil {
		// 侧车拿不到 DEK：交给已解锁的桌面端解密
		if rc := currentRemoteCipher(); rc != nil {
			return rc.Reveal(encryptedStr)
		}
		return "", err
	}
	plain, err := decryptWithKey(encryptedStr, key)
	if err == nil {
		return plain, nil
	}
	if p, e2 := decryptWithKey(encryptedStr, legacyKey); e2 == nil {
		return p, nil
	}
	return "", err
}

func encryptWithKey(plain string, key []byte) (string, error) {
	ct, err := encryptBytes([]byte(plain), key)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(ct), nil
}

func decryptWithKey(encryptedStr string, key []byte) (string, error) {
	ciphertext, err := base64.StdEncoding.DecodeString(encryptedStr)
	if err != nil {
		return "", fmt.Errorf("%w: base64解码失败", ErrInvalidData)
	}
	plain, err := decryptBytes(ciphertext, key)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func encryptBytes(data, key []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, ErrEmptyData
	}
	return gcmSeal(key, data)
}

func decryptBytes(ciphertext, key []byte) ([]byte, error) {
	if len(ciphertext) == 0 {
		return nil, ErrEmptyData
	}
	return gcmOpen(key, ciphertext)
}

func gcmSeal(key, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidKey, err)
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("创建GCM失败: %v", err)
	}
	nonce := make([]byte, aesGCM.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("生成随机数失败: %v", err)
	}
	return aesGCM.Seal(nonce, nonce, plain, nil), nil
}

func gcmOpen(key, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidKey, err)
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("创建GCM失败: %v", err)
	}
	nonceSize := aesGCM.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, fmt.Errorf("%w: 需要至少 %d 字节", ErrDataTooShort, nonceSize)
	}
	nonce, ct := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := aesGCM.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptFailed, err)
	}
	return plaintext, nil
}

func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// IsLocked 凭据库是否锁定
func IsLocked() bool {
	if _, err := requireDEK(); err == nil {
		return false
	}
	// 侧车：本地无 DEK 时以桌面端的解锁状态为准
	if rc := currentRemoteCipher(); rc != nil {
		return !rc.Unlocked()
	}
	return true
}

// LocalIsLocked 只看本地 DEK，忽略远程代理。
// 凭据代理端点必须用它，否则「桌面进程内再问一次是否解锁」会回调自己。
func LocalIsLocked() bool {
	_, err := requireDEK()
	return err != nil
}

// SealLocal 只用本地 DEK 加密（凭据代理端点在桌面进程内使用）
func SealLocal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	key, err := requireDEK()
	if err != nil {
		return "", err
	}
	return encryptWithKey(plain, key)
}

// RevealLocal 只用本地 DEK 解密（凭据代理端点在桌面进程内使用）
func RevealLocal(encryptedStr string) (string, error) {
	if encryptedStr == "" {
		return "", nil
	}
	key, err := requireDEK()
	if err != nil {
		return "", err
	}
	plain, err := decryptWithKey(encryptedStr, key)
	if err == nil {
		return plain, nil
	}
	if p, e2 := decryptWithKey(encryptedStr, legacyKey); e2 == nil {
		return p, nil
	}
	return "", err
}
