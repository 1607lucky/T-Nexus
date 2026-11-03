package mcp

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportDiagnosticsBundle(t *testing.T) {
	t.Setenv("TNEXUS_CONFIG_HOME", t.TempDir())
	s := New()
	res, err := s.ExportDiagnostics()
	if err != nil {
		t.Fatalf("ExportDiagnostics: %v", err)
	}
	if res.Bytes <= 0 || res.Path == "" {
		t.Fatalf("诊断包为空: %+v", res)
	}
	zr, err := zip.OpenReader(res.Path)
	if err != nil {
		t.Fatalf("打开诊断包: %v", err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"meta.json", "settings.json", "audit-stats.json", "goroutine.txt"} {
		if !names[want] {
			t.Fatalf("诊断包缺少 %s，实际条目: %v", want, names)
		}
	}

	// 设置摘要里不能出现密码/令牌字段
	for _, f := range zr.File {
		if f.Name != "settings.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("读取 settings.json: %v", err)
		}
		var body map[string]any
		if err := json.NewDecoder(rc).Decode(&body); err != nil {
			_ = rc.Close()
			t.Fatalf("解析 settings.json: %v", err)
		}
		_ = rc.Close()
		for _, bad := range []string{"password", "encryptedPassword", "token", "secret"} {
			if _, ok := body[bad]; ok {
				t.Fatalf("诊断包设置摘要不应包含 %s", bad)
			}
		}
	}

	// 只保留最近 5 个诊断包
	for i := 0; i < 8; i++ {
		if _, err := s.ExportDiagnostics(); err != nil {
			t.Fatalf("重复导出: %v", err)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(res.Path))
	if err != nil {
		t.Fatalf("读取诊断目录: %v", err)
	}
	zips := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "t-nexus-diag-") && strings.HasSuffix(e.Name(), ".zip") {
			zips++
		}
	}
	if zips > 5 {
		t.Fatalf("诊断包应最多保留 5 个，实际 %d", zips)
	}
}
