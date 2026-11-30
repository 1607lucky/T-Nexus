package pipeline

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

// IsCommandTask 是否执行脚本型任务
func IsCommandTask(t string) bool {
	return t == TaskShell || t == TaskSSH
}

// ProgressWriter 边写缓冲边按节流间隔回调
type ProgressWriter struct {
	mu     sync.Mutex
	buf    *bytes.Buffer
	limit  int
	onData func(string)
	last   time.Time
}

// NewProgressWriter 新建
func NewProgressWriter(buf *bytes.Buffer, limit int, onData func(string)) *ProgressWriter {
	return &ProgressWriter{buf: buf, limit: limit, onData: onData}
}

func (w *ProgressWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	remain := w.limit - w.buf.Len()
	if remain <= 0 {
		return len(p), nil
	}
	if len(p) > remain {
		_, _ = w.buf.Write(p[:remain])
		_, _ = w.buf.WriteString("\n…（输出已截断）\n")
	} else {
		_, _ = w.buf.Write(p)
	}
	if w.onData != nil && time.Since(w.last) >= 400*time.Millisecond {
		w.last = time.Now()
		w.onData(w.buf.String())
	}
	return len(p), nil
}

// Flush 强制回调一次
func (w *ProgressWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.onData != nil && w.buf.Len() > 0 {
		w.onData(w.buf.String())
	}
}

// RunLocalTask 本机脚本
func RunLocalTask(ctx context.Context, script, workdir string, env map[string]string, timeout time.Duration, outLimit int, onData func(string)) (int, string, error) {
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(tctx, "cmd", "/C", script)
	} else {
		cmd = exec.CommandContext(tctx, "/bin/bash", "-lc", script)
	}
	if workdir != "" {
		cmd.Dir = workdir
	}
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var buf bytes.Buffer
	w := NewProgressWriter(&buf, outLimit, onData)
	cmd.Stdout = w
	cmd.Stderr = w
	err := cmd.Run()
	w.Flush()
	out := buf.String()
	if tctx.Err() == context.DeadlineExceeded {
		return 124, out, fmt.Errorf("[timeout] 任务超时（%s）", timeout)
	}
	if ctx.Err() != nil {
		return 130, out, fmt.Errorf("[cancelled] 已取消")
	}
	if err == nil {
		return 0, out, nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), out, fmt.Errorf("本机命令失败，退出码 %d", ee.ExitCode())
	}
	return 1, out, err
}

// RunWaitTask 等待固定秒数
func RunWaitTask(ctx context.Context, secs int) (int, string, error) {
	if secs <= 0 {
		return 0, "", nil
	}
	timer := time.NewTimer(time.Duration(secs) * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return 130, "", fmt.Errorf("[cancelled] 已取消")
	case <-timer.C:
		return 0, fmt.Sprintf("已等待 %d 秒\n", secs), nil
	}
}

var httpClient = &http.Client{Timeout: 60 * time.Second}

// RunHTTPCheck 探测 HTTP 地址
func RunHTTPCheck(ctx context.Context, method, targetURL string, expect int, timeout time.Duration) (int, string, error) {
	if method == "" {
		method = "GET"
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(tctx, method, targetURL, nil)
	if err != nil {
		return 1, "", fmt.Errorf("检查地址无效: %w", err)
	}
	start := time.Now()
	resp, err := httpClient.Do(req)
	if err != nil {
		if tctx.Err() == context.DeadlineExceeded {
			return 124, "", fmt.Errorf("[timeout] 检查超时（%s）", timeout)
		}
		if ctx.Err() != nil {
			return 130, "", fmt.Errorf("[cancelled] 已取消")
		}
		return 1, "", fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	out := fmt.Sprintf("%s %s\n状态码：%d（期望 %d）\n耗时：%d ms\n", method, targetURL, resp.StatusCode, expect, time.Since(start).Milliseconds())
	if resp.StatusCode != expect {
		return 1, out, fmt.Errorf("状态码 %d 与期望 %d 不一致", resp.StatusCode, expect)
	}
	return 0, out, nil
}
