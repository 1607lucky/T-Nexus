package app

import (
	"fmt"
	"sync"

	"TNexus/data"
)

// keepAwake 跨平台阻止空闲/系统睡眠。具体实现见 prevent_sleep_*.go。
type keepAwake struct {
	mu      sync.Mutex
	enabled bool
	impl    keepAwakeImpl
}

type keepAwakeImpl interface {
	start() error
	stop() error
}

var pipelineKeepAwake = keepAwake{impl: newKeepAwakeImpl()}

func (k *keepAwake) set(enabled bool) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if enabled {
		if k.enabled {
			return nil
		}
		if k.impl == nil {
			return fmt.Errorf("当前系统暂不支持防止睡眠")
		}
		if err := k.impl.start(); err != nil {
			return err
		}
		k.enabled = true
		return nil
	}
	if !k.enabled {
		return nil
	}
	if k.impl != nil {
		_ = k.impl.stop()
	}
	k.enabled = false
	return nil
}

func (a *App) applyPreventSleep(enabled bool) error {
	return pipelineKeepAwake.set(enabled)
}

func (a *App) syncPreventSleepFromSettings() {
	s := data.LoadAppSettings()
	if err := a.applyPreventSleep(s.PreventSleep); err != nil {
		data.AppLogf("[prevent-sleep] 启用失败: %v", err)
	}
}

// GetPreventSleep 流水线防睡眠开关
func (a *App) GetPreventSleep() bool {
	return data.LoadAppSettings().PreventSleep
}

// SetPreventSleep 打开/关闭防睡眠并持久化（流水线页开关）
func (a *App) SetPreventSleep(enabled bool) error {
	s := data.LoadAppSettings()
	s.PreventSleep = enabled
	if err := data.SaveAppSettings(s); err != nil {
		return err
	}
	if err := a.applyPreventSleep(enabled); err != nil {
		// 回滚落盘，避免界面显示开着实际没生效
		s.PreventSleep = false
		_ = data.SaveAppSettings(s)
		return err
	}
	return nil
}
