package ratelimit

import (
	"fmt"
	"strings"
	"time"
)

// Denial 限流或日配额拒绝原因
type Denial struct {
	Kind string // rate | quota
	Why  string
	Used int
}

// Check 在 gate 前做限流与日配额；nil 表示通过。
func Check(limiter *Limiter, usage *UsageStore, key string, ratePerMin, dailyQuota int, now time.Time) *Denial {
	if ratePerMin <= 0 && dailyQuota <= 0 {
		return nil
	}
	if limiter != nil && !limiter.Allow(key, ratePerMin, now) {
		return &Denial{
			Kind: "rate",
			Why:  fmt.Sprintf("调用过于频繁（上限 %d 次/分钟），请稍后再试", ratePerMin),
		}
	}
	if dailyQuota > 0 && usage != nil {
		if ok, used := usage.Inc(key, dailyQuota); !ok {
			return &Denial{
				Kind: "quota",
				Why:  fmt.Sprintf("今日调用配额已用完（%d 次），明日自动重置", used),
				Used: used,
			}
		}
	}
	return nil
}

// TokenKey 规范化用量键；空 ID 视为本机
func TokenKey(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "local"
	}
	return id
}
