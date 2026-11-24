package ratelimit

import (
	"os"
	"sync"
	"time"

	"TNexus/mcp/storekit"

	"gopkg.in/yaml.v3"
)

// rateWindow 限流窗口：按 Token 统计最近一分钟的调用次数
const File = "usage.yaml"

const rateWindow = time.Minute

// usageFileData 日配额用量：跨天后整体重置
type usageFileData struct {
	Day   string         `yaml:"day"`
	Count map[string]int `yaml:"count,omitempty"`
}

type UsageStore struct {
	mu  sync.Mutex
	day string
	cnt map[string]int
}

func LoadUsage() *UsageStore {
	st := &UsageStore{day: todayKey(), cnt: map[string]int{}}
	root, err := storekit.HomeDir()
	if err != nil {
		return st
	}
	b, err := os.ReadFile(storekit.Join(root, File))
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

func (st *UsageStore) saveLocked() error {
	root, err := storekit.HomeDir()
	if err != nil {
		return err
	}
	b, err := yaml.Marshal(usageFileData{Day: st.day, Count: st.cnt})
	if err != nil {
		return err
	}
	return storekit.WriteFileAtomic(storekit.Join(root, File), b, 0600)
}

func todayKey() string { return time.Now().Format("2006-01-02") }

// used 读取某 Token 今日已用次数（跨天自动归零）
func (st *UsageStore) Used(key string) int {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.day != todayKey() {
		st.day = todayKey()
		st.cnt = map[string]int{}
	}
	return st.cnt[key]
}

// snapshot 拷一份今日用量（tokenId → 次数），供界面一次拉全量。
func (st *UsageStore) Snapshot() map[string]int {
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
func (st *UsageStore) Inc(key string, quota int) (bool, int) {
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

// Limiter 滑动窗口限流：只保留窗口内的时间戳
type Limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func NewLimiter() *Limiter {
	return &Limiter{hits: map[string][]time.Time{}}
}

// allow 判断是否放行；perMin<=0 表示不限。
func (r *Limiter) Allow(key string, perMin int, now time.Time) bool {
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
