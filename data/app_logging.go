package data

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

const (
	appLogFile    = "app.log"
	appLogMaxSize = 5 << 20 // 单个日志 5MB 后轮转
	appLogKeep    = 3       // 保留 app.log.1 ~ .3

	crashLogFile    = "crash.log"
	crashLogMaxSize = 1 << 20
)

var (
	appLogMu        sync.Mutex
	appLogWrites    int
	appLogLastCheck time.Time
)

// AppLogPath 返回应用日志文件路径（诊断包、界面展示用）。
func AppLogPath() string {
	root, err := ConfigHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "logs", appLogFile)
}

// CrashLogPath 返回崩溃日志路径（只记 panic，便于诊断包单独提取）。
func CrashLogPath() string {
	root, err := ConfigHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "logs", crashLogFile)
}

// LogPanic 记录 panic 与完整堆栈：app.log 留存上下文，crash.log 单独突出。
func LogPanic(scope string, r any) {
	stack := debug.Stack()
	AppLogf("[crash] %s panic: %v\n%s", scope, r, stack)
	path := CrashLogPath()
	if path == "" {
		return
	}
	line := fmt.Sprintf("%s [%s] panic: %v\n%s\n", time.Now().Format("2006-01-02 15:04:05.000"), scope, r, stack)
	appLogMu.Lock()
	defer appLogMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	if st, err := os.Stat(path); err == nil && st.Size() > crashLogMaxSize {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
}

// AppLogf 追加一行应用日志；写失败静默忽略，绝不影响主流程。
func AppLogf(format string, args ...any) {
	path := AppLogPath()
	if path == "" {
		return
	}
	line := fmt.Sprintf("%s %s\n", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
	appLogMu.Lock()
	defer appLogMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()

	// 低频检查大小，避免每条日志都 stat
	appLogWrites++
	if appLogWrites%200 == 0 || time.Since(appLogLastCheck) > time.Minute {
		appLogLastCheck = time.Now()
		rotateAppLogLocked(path)
	}
}

// rotateAppLogLocked 超过阈值时 app.log → app.log.1 → app.log.2 → app.log.3
func rotateAppLogLocked(path string) {
	st, err := os.Stat(path)
	if err != nil || st.Size() < appLogMaxSize {
		return
	}
	for i := appLogKeep - 1; i >= 1; i-- {
		_ = os.Rename(fmt.Sprintf("%s.%d", path, i), fmt.Sprintf("%s.%d", path, i+1))
	}
	_ = os.Rename(path, path+".1")
}
