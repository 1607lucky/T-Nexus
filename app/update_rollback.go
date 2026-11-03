package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"TNexus/data"
)

// updateState 记录一次已安装、但尚未确认稳定的更新。
// 用于「新版本启动后闪退」的自动回滚：连续两次启动都没能确认成功，就回退到旧版本。
type updateState struct {
	Pending     bool   `json:"pending"`
	FromVersion string `json:"fromVersion,omitempty"`
	ToVersion   string `json:"toVersion,omitempty"`
	TargetPath  string `json:"targetPath,omitempty"`
	BackupPath  string `json:"backupPath,omitempty"`
	Attempts    int    `json:"attempts"`
	InstalledAt string `json:"installedAt,omitempty"`
	ConfirmedAt string `json:"confirmedAt,omitempty"`
}

func updateStatePath() string {
	root, err := data.ConfigHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(root, "update-state.json")
}

func readUpdateState() updateState {
	var st updateState
	path := updateStatePath()
	if path == "" {
		return st
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return st
	}
	_ = json.Unmarshal(b, &st)
	return st
}

func writeUpdateState(st updateState) error {
	path := updateStatePath()
	if path == "" {
		return nil
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(path)
		return os.Rename(tmp, path)
	}
	return nil
}

// MarkUpdatePending 安装前记录待确认的更新（备份路径由安装脚本保留）。
func MarkUpdatePending(fromVersion, toVersion, targetPath, backupPath string) {
	st := updateState{
		Pending:     true,
		FromVersion: fromVersion,
		ToVersion:   toVersion,
		TargetPath:  targetPath,
		BackupPath:  backupPath,
		Attempts:    0,
		InstalledAt: time.Now().Format(time.RFC3339),
	}
	if err := writeUpdateState(st); err != nil {
		data.AppLogf("[update] 写入更新状态失败: %v", err)
	}
}

// AbortUpdatePending 安装阶段就失败时清除状态，避免下次启动误判为需要回滚。
func AbortUpdatePending() {
	st := readUpdateState()
	if !st.Pending {
		return
	}
	st.Pending = false
	_ = writeUpdateState(st)
}

// ConfirmUpdateStable 启动并运行稳定后调用：清除 pending，删除旧版本备份。
func ConfirmUpdateStable() {
	st := readUpdateState()
	if !st.Pending {
		return
	}
	st.Pending = false
	st.ConfirmedAt = time.Now().Format(time.RFC3339)
	if err := writeUpdateState(st); err != nil {
		data.AppLogf("[update] 清除更新状态失败: %v", err)
		return
	}
	if st.BackupPath != "" {
		if err := os.RemoveAll(st.BackupPath); err != nil {
			data.AppLogf("[update] 清理回滚备份失败 %s: %v", st.BackupPath, err)
		}
	}
	data.AppLogf("[update] %s 启动确认成功", st.ToVersion)
}

// RollbackUnstableUpdate 启动早期调用。返回旧版本启动路径时，调用方应立即启动它并退出。
func RollbackUnstableUpdate() (launchPath string, fromVersion string) {
	st := readUpdateState()
	if !st.Pending {
		return "", ""
	}
	if st.Attempts == 0 {
		// 首次启动新版本：给一次确认机会
		st.Attempts = 1
		_ = writeUpdateState(st)
		return "", ""
	}
	if st.BackupPath == "" || !pathExists(st.BackupPath) {
		// 安装脚本没留下备份（可能没真正替换），清除状态避免死循环
		st.Pending = false
		_ = writeUpdateState(st)
		return "", ""
	}
	st.Pending = false
	st.ConfirmedAt = time.Now().Format(time.RFC3339)
	_ = writeUpdateState(st)
	data.AppLogf("[update] 新版本 %s 启动未能确认，回滚到 %s", st.ToVersion, st.BackupPath)
	return st.BackupPath, st.FromVersion
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// relaunchRolledBack 启动回滚后的旧版本。macOS 的备份是 .app 包，需要走 open。
func relaunchRolledBack(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("/usr/bin/open", "-n", "-a", path).Start()
	}
	return exec.Command(path).Start()
}
