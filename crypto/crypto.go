package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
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

// EncryptText 加密文本 → base64(nonce||ciphertext)
func EncryptText(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	key, err := requireDEK()
	if err != nil {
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
	_, err := requireDEK()
	return err != nil
}
