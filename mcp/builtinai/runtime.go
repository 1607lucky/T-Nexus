package builtinai

import (
	"context"
	"sync"
)

// Runtime 内存中的进行中对话取消句柄与会话
type Runtime struct {
	Mu            sync.Mutex
	Cancels       map[string]func()
	Gens          map[string]uint64
	NextGen       uint64
	ReviewCancels map[string]context.CancelFunc
	ReviewGens    map[string]uint64
	Sessions      map[string]*Session
}

// NewRuntime 从磁盘加载会话
func NewRuntime() *Runtime {
	return &Runtime{
		Cancels:       map[string]func(){},
		Gens:          map[string]uint64{},
		ReviewCancels: map[string]context.CancelFunc{},
		ReviewGens:    map[string]uint64{},
		Sessions:      LoadSessionsFromDisk(),
	}
}

// ClearOnLock 锁定时清内存会话并取消生成
func (rt *Runtime) ClearOnLock() {
	if rt == nil {
		return
	}
	rt.Mu.Lock()
	cancels := make([]func(), 0, len(rt.Cancels))
	for id, cancel := range rt.Cancels {
		if cancel != nil {
			cancels = append(cancels, cancel)
		}
		delete(rt.Cancels, id)
	}
	rt.Gens = map[string]uint64{}
	reviewCancels := make([]context.CancelFunc, 0, len(rt.ReviewCancels))
	for id, cancel := range rt.ReviewCancels {
		if cancel != nil {
			reviewCancels = append(reviewCancels, cancel)
		}
		delete(rt.ReviewCancels, id)
	}
	rt.ReviewGens = map[string]uint64{}
	rt.Sessions = map[string]*Session{}
	rt.Mu.Unlock()
	for _, c := range cancels {
		c()
	}
	for _, c := range reviewCancels {
		c()
	}
}
