//go:build windows

package app

import (
	"fmt"
	"sync"
	"syscall"
)

// Windows: SetThreadExecutionState 阻止系统进入空闲睡眠。
const (
	esContinuous       = 0x80000000
	esSystemRequired   = 0x00000001
	esAwayModeRequired = 0x00000040
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	procSetThreadExecState = kernel32.NewProc("SetThreadExecutionState")
)

type windowsKeepAwake struct {
	mu      sync.Mutex
	holding bool
}

func newKeepAwakeImpl() keepAwakeImpl {
	return &windowsKeepAwake{}
}

func setThreadExecutionState(flags uintptr) error {
	r1, _, err := procSetThreadExecState.Call(flags)
	if r1 == 0 {
		if err != nil && err != syscall.Errno(0) {
			return err
		}
		return fmt.Errorf("SetThreadExecutionState 失败")
	}
	return nil
}

func (w *windowsKeepAwake) start() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.holding {
		return nil
	}
	// 持续声明：系统勿因空闲睡眠；AwayMode 便于长任务
	flags := uintptr(esContinuous | esSystemRequired | esAwayModeRequired)
	if err := setThreadExecutionState(flags); err != nil {
		// 部分系统不支持 AwayMode，降级为仅 SYSTEM_REQUIRED
		if err2 := setThreadExecutionState(uintptr(esContinuous | esSystemRequired)); err2 != nil {
			return err2
		}
	}
	w.holding = true
	return nil
}

func (w *windowsKeepAwake) stop() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.holding {
		return nil
	}
	// 仅 ES_CONTINUOUS：清除先前的执行状态要求
	err := setThreadExecutionState(uintptr(esContinuous))
	w.holding = false
	return err
}
