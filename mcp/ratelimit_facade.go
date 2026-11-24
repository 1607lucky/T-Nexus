package mcp

import (
	"context"
	"time"

	"TNexus/mcp/ratelimit"
)

type (
	usageStore  = ratelimit.UsageStore
	rateLimiter = ratelimit.Limiter
)

func loadUsage() *usageStore       { return ratelimit.LoadUsage() }
func newRateLimiter() *rateLimiter { return ratelimit.NewLimiter() }

// checkQuota 在 gate 之前做限流与日配额检查；返回带前缀的错误供直接回给客户端。
func (s *Service) checkQuota(ctx context.Context) error {
	st := s.GetSettings()
	key := tokenKeyFrom(ctx)
	denial := ratelimit.Check(s.limiter, s.usage, key, st.RateLimitPerMin, st.DailyCallQuota, time.Now())
	if denial == nil {
		return nil
	}
	switch denial.Kind {
	case "rate":
		s.notify(NotifyLevelWarn, NotifyKindRate, "触发速率限制", denial.Why, "", 2*time.Minute, "rate:"+key)
	case "quota":
		s.notify(NotifyLevelWarn, NotifyKindRate, "触发日配额", denial.Why, "", 5*time.Minute, "quota:"+key)
	}
	return wrapErr("[denied]", denial.Why)
}

// UsageToday 返回某 Token 今日已用次数（界面展示）。
func (s *Service) UsageToday(tokenID string) int {
	return s.usage.Used(tokenKey(tokenID))
}

// UsageSnapshot 今日全量用量（tokenId → 次数），界面一次拉全。
func (s *Service) UsageSnapshot() map[string]int {
	if s == nil || s.usage == nil {
		return map[string]int{}
	}
	return s.usage.Snapshot()
}

func tokenKeyFrom(ctx context.Context) string {
	if tok, ok := tokenFromCtx(ctx); ok {
		return tokenKey(tok.ID)
	}
	return "local"
}

func tokenKey(id string) string { return ratelimit.TokenKey(id) }
