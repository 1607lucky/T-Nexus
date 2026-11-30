package web

import (
	"strings"
	"time"
)

// LoginFail 登录失败计数与锁定期
type LoginFail struct {
	Count       int
	LockedUntil time.Time
}

// LoginFailTable 用户名（小写）→ 失败状态；调用方自行加锁
type LoginFailTable map[string]LoginFail

// LockUntil 若仍在锁定期内返回截止时间
func (t LoginFailTable) LockUntil(username string) (time.Time, bool) {
	if t == nil {
		return time.Time{}, false
	}
	f, ok := t[strings.ToLower(username)]
	if !ok || !time.Now().Before(f.LockedUntil) {
		return time.Time{}, false
	}
	return f.LockedUntil, true
}

// Bump 增加失败次数；达到上限则进入锁定期并清零计数
func (t LoginFailTable) Bump(username string, maxFail, lockMins int) (locked bool, left int) {
	if t == nil {
		return false, maxFail
	}
	key := strings.ToLower(username)
	f := t[key]
	f.Count++
	if f.Count >= maxFail {
		f.LockedUntil = time.Now().Add(time.Duration(lockMins) * time.Minute)
		f.Count = 0
		t[key] = f
		return true, 0
	}
	left = maxFail - f.Count
	t[key] = f
	return false, left
}

// Clear 清除失败记录
func (t LoginFailTable) Clear(username string) {
	if t == nil {
		return
	}
	delete(t, strings.ToLower(username))
}
