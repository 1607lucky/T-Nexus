package pipeline

import (
	"context"
	"fmt"
	"time"
)

// AttemptFn 单次尝试；成功返回 err==nil
type AttemptFn func(attempt int) (code int, out string, err error)

// RetryAttempts 按 attempts 次重试；interval 为失败后等待（末次不等待）。
// cancelMsg 在 ctx 取消时返回。
func RetryAttempts(ctx context.Context, attempts int, interval time.Duration, cancelMsg string, fn AttemptFn) (code int, out string, err error) {
	if attempts < 1 {
		attempts = 1
	}
	if interval <= 0 {
		interval = 3 * time.Second
	}
	if cancelMsg == "" {
		cancelMsg = "[cancelled] 已取消"
	}
	var lastCode int
	var lastOut string
	var lastErr error
	for i := 1; i <= attempts; i++ {
		if ctx.Err() != nil {
			return lastCode, lastOut, fmt.Errorf("%s", cancelMsg)
		}
		code, out, err := fn(i)
		lastCode, lastOut, lastErr = code, out, err
		if err == nil {
			return code, out, nil
		}
		if ctx.Err() != nil {
			return code, out, fmt.Errorf("%s", cancelMsg)
		}
		if i < attempts {
			select {
			case <-ctx.Done():
				return code, out, fmt.Errorf("%s", cancelMsg)
			case <-time.After(interval):
			}
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("退出码 %d", lastCode)
	}
	return lastCode, lastOut, lastErr
}
