package mcp

import (
	"os"
	"path/filepath"
	"strings"
)

// cipherInLocalStore 判断密文是否出现在本机 T-Nexus 配置目录的文件里。
// /vault/reveal 只服务于侧车读取自己的凭据文件，不做任意密文的解密预言机。
func cipherInLocalStore(cipherText string) bool {
	if strings.TrimSpace(cipherText) == "" {
		return false
	}
	root, err := homeDir()
	if err != nil {
		return false
	}
	return cipherInDir(root, cipherText, 0)
}

// cipherInDir 递归（最多两层）扫描配置目录下的文本文件
func cipherInDir(dir, cipherText string, depth int) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.IsDir() {
			if depth >= 2 {
				continue
			}
			// 运行记录 / 审计可能很大，跳过明显无关的目录
			if cipherInDir(path, cipherText, depth+1) {
				return true
			}
			continue
		}
		// 只扫文本型配置，跳过运行日志等大文件
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".yaml", ".yml", ".json", ".toml":
		default:
			continue
		}
		if info, err := e.Info(); err == nil && info.Size() > 4<<20 {
			continue
		}
		if b, err := os.ReadFile(path); err == nil && strings.Contains(string(b), cipherText) {
			return true
		}
	}
	return false
}
