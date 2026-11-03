package mcp

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestUploadDirConcurrentRunsParallel(t *testing.T) {
	root := t.TempDir()
	var files []string
	for i := 0; i < 12; i++ {
		files = append(files, filepath.Join(root, fmt.Sprintf("f%d.txt", i)))
	}
	var cur, peak atomic.Int64
	var mu sync.Mutex
	seen := map[string]bool{}
	err := uploadDirConcurrent(context.Background(), files, root, func(ctx context.Context, p, rel string) error {
		n := cur.Add(1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		cur.Add(-1)
		mu.Lock()
		seen[rel] = true
		mu.Unlock()
		return nil
	})
	if err != nil {
		t.Fatalf("并发上传不应报错: %v", err)
	}
	if len(seen) != len(files) {
		t.Fatalf("应全部上传，实际 %d/%d", len(seen), len(files))
	}
	if peak.Load() < 2 {
		t.Fatalf("应并发执行，峰值并发只有 %d", peak.Load())
	}
	if peak.Load() > s3DirUploadConcurrency {
		t.Fatalf("并发度超过上限 %d：实际 %d", s3DirUploadConcurrency, peak.Load())
	}
}

func TestUploadDirConcurrentStopsOnFirstError(t *testing.T) {
	root := t.TempDir()
	var files []string
	for i := 0; i < 20; i++ {
		files = append(files, filepath.Join(root, fmt.Sprintf("f%d.txt", i)))
	}
	boom := errors.New("boom")
	var once sync.Once
	var calls atomic.Int64
	err := uploadDirConcurrent(context.Background(), files, root, func(ctx context.Context, p, rel string) error {
		calls.Add(1)
		first := false
		once.Do(func() { first = true })
		if first {
			return boom
		}
		<-ctx.Done()
		return ctx.Err()
	})
	if !errors.Is(err, boom) {
		t.Fatalf("应返回首个错误，实际: %v", err)
	}
	// 取消后既有 worker 直接退出、主循环也不再提交，调用总数必然少于文件总数
	if calls.Load() >= int64(len(files)) {
		t.Fatalf("首个错误后应停止提交，实际调用 %d/%d", calls.Load(), len(files))
	}
}

func TestUploadDirConcurrentEmptyList(t *testing.T) {
	if err := uploadDirConcurrent(context.Background(), nil, t.TempDir(), func(context.Context, string, string) error {
		t.Fatal("空列表不应调用上传")
		return nil
	}); err != nil {
		t.Fatalf("空列表应返回 nil: %v", err)
	}
}
