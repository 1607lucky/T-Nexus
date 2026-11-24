// Package storekit 提供 MCP 各子域共用的配置目录、原子写与错误包装（无 Service 依赖）。
package storekit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"TNexus/data"
)

const (
	DirName = "mcp"
	S3File  = "s3.yaml"
)

// HomeDir 返回 ~/.t-nexus/mcp（自动创建）。
func HomeDir() (string, error) {
	root, err := data.ConfigHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, DirName)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

// MustHome 忽略错误（兼容旧 mustHome 调用点）。
func MustHome() string {
	d, _ := HomeDir()
	return d
}

// MustSubdir 在 mcp 配置目录下确保子目录存在。
func MustSubdir(name string) string {
	root, err := HomeDir()
	if err != nil {
		data.AppLogf("[dir] 解析配置目录失败(%s): %v", name, err)
		return ""
	}
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		data.AppLogf("[dir] 创建目录失败 %s: %v", dir, err)
	}
	return dir
}

// Join 拼接配置目录相对路径。
func Join(elem ...string) string {
	return filepath.Join(elem...)
}

// WriteFileAtomic 原子写文件。
func WriteFileAtomic(path string, b []byte, perm os.FileMode) error {
	return data.WriteFileAtomic(path, b, perm)
}

// WrapErr 带前缀的业务错误（如 [denied]）。
func WrapErr(prefix, msg string) error {
	msg = strings.TrimSpace(msg)
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return fmt.Errorf("%s", msg)
	}
	if msg == "" {
		return fmt.Errorf("%s", prefix)
	}
	if strings.HasPrefix(msg, prefix) {
		return fmt.Errorf("%s", msg)
	}
	return fmt.Errorf("%s %s", prefix, msg)
}

// Clip 截断字符串。
func Clip(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
