package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileAtomicWritesAndChmods(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "servers.yaml")
	if err := WriteFileAtomic(path, []byte("alias: prod\n"), 0o600); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if string(b) != "alias: prod\n" {
		t.Fatalf("内容不符: %q", string(b))
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat 失败: %v", err)
	}
	if got := st.Mode().Perm(); got != 0o600 {
		t.Fatalf("权限应为 0600，实际 %o", got)
	}
	assertNoTempLeftover(t, filepath.Dir(path))
}

func TestWriteFileAtomicOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "theme.yaml")
	if err := WriteFileAtomic(path, []byte("mode: dark\n"), 0o600); err != nil {
		t.Fatalf("首次写入失败: %v", err)
	}
	if err := WriteFileAtomic(path, []byte("mode: light\n"), 0o600); err != nil {
		t.Fatalf("覆盖写入失败: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if string(b) != "mode: light\n" {
		t.Fatalf("覆盖后内容不符: %q", string(b))
	}
	assertNoTempLeftover(t, dir)
}

// 目标路径不可写时不能留下临时文件，否则配置目录会越积越脏
func TestWriteFileAtomicCleansTempOnFailure(t *testing.T) {
	dir := t.TempDir()
	// 目标最后一级是已存在的目录：rename 必然失败
	path := filepath.Join(dir, "blocked")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatalf("准备目录失败: %v", err)
	}
	if err := WriteFileAtomic(path, []byte("x"), 0o600); err == nil {
		t.Fatal("目标为目录时应返回错误")
	}
	assertNoTempLeftover(t, dir)
}

func assertNoTempLeftover(t *testing.T, dir string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取目录失败: %v", err)
	}
	for _, e := range ents {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("残留临时文件: %s", e.Name())
		}
	}
}
