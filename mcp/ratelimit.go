package mcp

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// rateWindow 限流窗口：按 Token 统计最近一分钟的调用次数
const rateWindow = time.Minute

// usageFileData 日配额用量：跨天后整体重置
type usageFileData struct {
	Day   string         `yaml:"day"`
	Count map[string]int `yaml:"count,omitempty"`
}

type usageStore struct {
	mu  sync.Mutex
	day string
	cnt map[string]int
}

func loadUsage() *usageStore {
	st := &usageStore{day: todayKey(), cnt: map[string]int{}}
	root, err := homeDir()
	if err != nil {
		return st
	}
	b, err := os.ReadFile(join(root, usageFile))
	if err != nil {
		return st
	}
	var f usageFileData
	if yaml.Unmarshal(b, &f) != nil {
		return st
	}
	if f.Day == st.day && f.Count != nil {
		st.cnt = f.Count
	}
	return st
}

func (st *usageStore) saveLocked() error {
	root, err := homeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(usageFileData{Day: st.day, Count: st.cnt})
	if err != nil {
		return err
	}
	return writeFileAtomic(join(root, usageFile), b, 0600)
}

func todayKey() string { return time.Now().Format("2006-01-02") }

// used 读取某 Token 今日已用次数（跨天自动归零）
func (st *usageStore) used(key string) int {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.day != todayKey() {
		st.day = todayKey()
		st.cnt = map[string]int{}
	}
	return st.cnt[key]
}

// snapshot 拷一份今日用量（tokenId → 次数），供界面一次拉全量。
func (st *usageStore) snapshot() map[string]int {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.day != todayKey() {
		return map[string]int{}
	}
	out := make(map[string]int, len(st.cnt))
	for k, v := range st.cnt {
		out[k] = v
	}
	return out
}

// inc 记一次调用；超出配额时返回 false 且不累加。
func (st *usageStore) inc(key string, quota int) (bool, int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.day != todayKey() {
		st.day = todayKey()
		st.cnt = map[string]int{}
	}
	used := st.cnt[key]
	if quota > 0 && used >= quota {
		return false, used
	}
	st.cnt[key]++
	_ = st.saveLocked()
	return true, used + 1
}

// rateLimiter 滑动窗口限流：只保留窗口内的时间戳
type rateLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{hits: map[string][]time.Time{}}
}

// allow 判断是否放行；perMin<=0 表示不限。
func (r *rateLimiter) allow(key string, perMin int, now time.Time) bool {
	if perMin <= 0 {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	cut := now.Add(-rateWindow)
	prev := r.hits[key]
	kept := prev[:0]
	for _, t := range prev {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= perMin {
		r.hits[key] = kept
		return false
	}
	r.hits[key] = append(kept, now)
	return true
}

// checkQuota 在 gate 之前做限流与日配额检查；返回带前缀的错误供直接回给客户端。
func (s *Service) checkQuota(ctx context.Context) error {
	st := s.GetSettings()
	if st.RateLimitPerMin <= 0 && st.DailyCallQuota <= 0 {
		return nil
	}
	key := tokenKeyFrom(ctx)
	now := time.Now()
	if !s.limiter.allow(key, st.RateLimitPerMin, now) {
		why := fmt.Sprintf("调用过于频繁（上限 %d 次/分钟），请稍后再试", st.RateLimitPerMin)
		s.notify(NotifyLevelWarn, NotifyKindRate, "触发速率限制", why, "", 2*time.Minute, "rate:"+key)
		return wrapErr("[denied]", why)
	}
	if st.DailyCallQuota > 0 {
		if ok, used := s.usage.inc(key, st.DailyCallQuota); !ok {
			why := fmt.Sprintf("今日调用配额已用完（%d 次），明日自动重置", used)
			s.notify(NotifyLevelWarn, NotifyKindRate, "触发日配额", why, "", 5*time.Minute, "quota:"+key)
			return wrapErr("[denied]", why)
		}
	}
	return nil
}

// UsageToday 返回某 Token 今日已用次数（界面展示）。
func (s *Service) UsageToday(tokenID string) int {
	return s.usage.used(tokenKey(tokenID))
}

// UsageSnapshot 今日全量用量（tokenId → 次数），界面一次拉全。
func (s *Service) UsageSnapshot() map[string]int {
	if s == nil || s.usage == nil {
		return map[string]int{}
	}
	return s.usage.snapshot()
}

// tokenKeyFrom 取本次调用的 Token 维度键；未携带 Token（本机直连）记为 local。
func tokenKeyFrom(ctx context.Context) string {
	if tok, ok := tokenFromCtx(ctx); ok {
		return tokenKey(tok.ID)
	}
	return "local"
}

func tokenKey(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "local"
	}
	return id
}
