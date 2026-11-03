package app

import (
	"os"
	"time"
)

const (
	// 上一个实例正在退出（例如自动更新后重启）时，给新进程留出的重试窗口。
	// 绿色包更新会先退出旧进程再延时拉起新进程，偶有几百毫秒的重叠。
	singleInstanceWaitStep  = 300 * time.Millisecond
	singleInstanceWaitSteps = 10
)

// singleInstanceDisabled 允许调试时显式关闭单实例保护（同时跑新旧两版对比）。
func singleInstanceDisabled() bool {
	return os.Getenv("TNEXUS_ALLOW_MULTI") == "1"
}

// AcquireSingleInstance 保证同一用户只运行一个桌面实例，避免定时任务被重复调度、
// MCP 端口被抢占、配置文件并发写入。
//
// 返回 ok=false 表示已有实例在运行：此时会尽量把它的窗口激活到前台，调用方直接退出即可。
func AcquireSingleInstance() (release func(), ok bool) {
	if singleInstanceDisabled() {
		return func() {}, true
	}
	if rel, locked := tryLockSingleInstance(); locked {
		return rel, true
	}
	// 能找到已有窗口 → 用户重复双击，直接把窗口切到前台
	if activateSingleInstanceWindow() {
		return nil, false
	}
	// 找不到窗口 → 可能是上一个实例正在退出（自动更新重启），等它让出锁
	for i := 0; i < singleInstanceWaitSteps; i++ {
		time.Sleep(singleInstanceWaitStep)
		if rel, locked := tryLockSingleInstance(); locked {
			return rel, true
		}
		if activateSingleInstanceWindow() {
			return nil, false
		}
	}
	return nil, false
}
