package app

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"TNexus/data"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// UpdateInstallResult 本地升级结果
type UpdateInstallResult struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	LogPath string `json:"logPath,omitempty"`
}

type stagedUpdate struct {
	FilePath       string
	StagedDir      string
	InstallLogPath string
}

var (
	stagedUpdateMu sync.Mutex
	currentStaged  *stagedUpdate
)

// InstallLocalUpdateAndRestart 选择本地 DMG 并覆盖当前安装后重启。
// 仅替换 .app，不改动 ~/.t-nexus 配置与凭据。
func (a *App) InstallLocalUpdateAndRestart() *UpdateInstallResult {
	if goruntime.GOOS != "darwin" {
		return &UpdateInstallResult{Success: false, Message: "当前仅支持 macOS 用 DMG 本地升级"}
	}
	if a == nil || a.ctx == nil {
		return &UpdateInstallResult{Success: false, Message: "应用未就绪"}
	}

	path, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title: "选择 T-Nexus 安装包（DMG）",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "macOS 磁盘映像", Pattern: "*.dmg"},
		},
	})
	if err != nil {
		return &UpdateInstallResult{Success: false, Message: err.Error()}
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return &UpdateInstallResult{Success: false, Message: "已取消"}
	}
	if !strings.EqualFold(filepath.Ext(path), ".dmg") {
		return &UpdateInstallResult{Success: false, Message: "请选择 .dmg 安装包"}
	}
	if _, err := os.Stat(path); err != nil {
		return &UpdateInstallResult{Success: false, Message: "安装包不存在"}
	}

	staged, err := stageLocalDMG(path)
	if err != nil {
		return &UpdateInstallResult{Success: false, Message: "暂存安装包失败: " + err.Error()}
	}
	setCurrentStaged(staged)

	if err := launchMacUpdate(staged); err != nil {
		msg := "启动升级失败: " + err.Error()
		if staged.InstallLogPath != "" {
			msg = fmt.Sprintf("%s（日志：%s）", msg, staged.InstallLogPath)
		}
		return &UpdateInstallResult{Success: false, Message: msg, LogPath: staged.InstallLogPath}
	}

	go func() {
		time.Sleep(300 * time.Millisecond)
		if a.ctx != nil {
			markAllowQuit()
			wailsRuntime.Quit(a.ctx)
		}
	}()

	msg := "正在安装并重启…配置目录 ~/.t-nexus 不会被改动"
	if staged.InstallLogPath != "" {
		msg = fmt.Sprintf("%s（日志：%s）", msg, staged.InstallLogPath)
	}
	return &UpdateInstallResult{Success: true, Message: msg, LogPath: staged.InstallLogPath}
}

func setCurrentStaged(staged *stagedUpdate) {
	stagedUpdateMu.Lock()
	currentStaged = staged
	stagedUpdateMu.Unlock()
}

func stageLocalDMG(srcPath string) (*stagedUpdate, error) {
	workspace, err := ensureUpdateWorkspace()
	if err != nil {
		return nil, err
	}
	stagedDir := filepath.Join(workspace, fmt.Sprintf(".local-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(stagedDir, 0o755); err != nil {
		return nil, err
	}
	name := filepath.Base(srcPath)
	dst := filepath.Join(stagedDir, name)
	if err := copyFile(srcPath, dst); err != nil {
		_ = os.RemoveAll(stagedDir)
		return nil, err
	}
	logPath := filepath.Join(workspace, "update-install.log")
	return &stagedUpdate{
		FilePath:       dst,
		StagedDir:      stagedDir,
		InstallLogPath: logPath,
	}, nil
}

func ensureUpdateWorkspace() (string, error) {
	home, err := data.ConfigHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "updates")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

func launchMacUpdate(staged *stagedUpdate) error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	exePath, _ = filepath.EvalSymlinks(exePath)
	targetApp := resolveMacUpdateTarget(exePath)
	mountDir := filepath.Join(staged.StagedDir, "mnt")
	if err := os.MkdirAll(mountDir, 0o755); err != nil {
		return err
	}
	logPath := strings.TrimSpace(staged.InstallLogPath)
	if logPath == "" {
		logPath = filepath.Join(staged.StagedDir, "update-install.log")
		staged.InstallLogPath = logPath
	}
	scriptPath := filepath.Join(staged.StagedDir, "update.sh")
	content := buildMacScript(staged.FilePath, targetApp, staged.StagedDir, mountDir, logPath, os.Getpid())
	if err := os.WriteFile(scriptPath, []byte(content), 0o755); err != nil {
		return err
	}
	cmd := exec.Command("/bin/bash", scriptPath)
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

func detectMacAppPath(exePath string) string {
	parts := strings.Split(exePath, string(filepath.Separator))
	for i := len(parts) - 1; i >= 0; i-- {
		if strings.HasSuffix(parts[i], ".app") {
			appPath := filepath.Join(parts[:i+1]...)
			if !filepath.IsAbs(appPath) {
				appPath = string(filepath.Separator) + appPath
			}
			return appPath
		}
	}
	return ""
}

func defaultMacApplicationTargets() []string {
	return []string{"/Applications/" + ProductName + ".app"}
}

func firstExistingPath(paths []string) string {
	for _, p := range paths {
		info, err := os.Stat(p)
		if err == nil && info.IsDir() {
			return p
		}
	}
	if len(paths) == 0 {
		return ""
	}
	return paths[0]
}

func resolveMacUpdateTarget(exePath string) string {
	fallback := firstExistingPath(defaultMacApplicationTargets())
	targetApp := detectMacAppPath(exePath)
	if targetApp == "" {
		return fallback
	}
	targetApp = filepath.Clean(targetApp)
	if strings.Contains(targetApp, string(filepath.Separator)+"AppTranslocation"+string(filepath.Separator)) {
		return fallback
	}
	return targetApp
}

func buildMacScript(dmgPath, targetApp, stagedDir, mountDir, logPath string, pid int) string {
	knownBins := strings.Join(productMacOSBinaryNames(), " ")
	knownApps := strings.Join(productAppBundleFileNames(), " ")
	return fmt.Sprintf(`#!/bin/bash
set -euo pipefail
PID=%d
DMG="%s"
TARGET_APP="%s"
STAGED="%s"
MOUNT_DIR="%s"
LOG_FILE="%s"
KNOWN_BINS="%s"
KNOWN_APPS="%s"
TMP_APP="${TARGET_APP}.new"
BACKUP_APP="${TARGET_APP}.backup"
APP_BIN_REL=""

log() {
  echo "[$(date '+%%Y-%%m-%%d %%H:%%M:%%S')] $*" >> "$LOG_FILE"
}

resolve_app_bin_rel() {
  local app="$1"
  local macos="$app/Contents/MacOS"
  local name found
  if [ ! -d "$macos" ]; then
    return 1
  fi
  for name in $KNOWN_BINS "$(basename "$app" .app)"; do
    if [ -n "$name" ] && [ -x "$macos/$name" ]; then
      echo "Contents/MacOS/$name"
      return 0
    fi
  done
  found=$(find "$macos" -maxdepth 1 \( -type f -o -type l \) ! -name '.*' 2>/dev/null | head -n 1 || true)
  if [ -n "$found" ]; then
    echo "Contents/MacOS/$(basename "$found")"
    return 0
  fi
  return 1
}

run_admin_replace() {
  /usr/bin/osascript <<'APPLESCRIPT' "$APP_SRC" "$TARGET_APP" "$TMP_APP" "$BACKUP_APP" "$APP_BIN_REL" "$LOG_FILE"
on run argv
  set srcPath to item 1 of argv
  set dstPath to item 2 of argv
  set tmpPath to item 3 of argv
  set bakPath to item 4 of argv
  set binRel to item 5 of argv
  set logPath to item 6 of argv
  set cmd to "set -eu; " & ¬
    "rm -rf " & quoted form of tmpPath & " " & quoted form of bakPath & "; " & ¬
    "/usr/bin/ditto " & quoted form of srcPath & " " & quoted form of tmpPath & "; " & ¬
    "if [ ! -x " & quoted form of (tmpPath & "/" & binRel) & " ]; then echo 'tmp app binary missing' >> " & quoted form of logPath & "; exit 1; fi; " & ¬
    "xattr -rd com.apple.quarantine " & quoted form of tmpPath & " >> " & quoted form of logPath & " 2>&1 || true; " & ¬
    "if [ -d " & quoted form of dstPath & " ]; then mv " & quoted form of dstPath & " " & quoted form of bakPath & "; fi; " & ¬
    "mv " & quoted form of tmpPath & " " & quoted form of dstPath & "; " & ¬
    "rm -rf " & quoted form of bakPath & "; " & ¬
    "xattr -rd com.apple.quarantine " & quoted form of dstPath & " >> " & quoted form of logPath & " 2>&1 || true"
  do shell script cmd with administrator privileges
end run
APPLESCRIPT
}

replace_app_direct() {
  rm -rf "$TMP_APP" "$BACKUP_APP" >>"$LOG_FILE" 2>&1 || true
  /usr/bin/ditto "$APP_SRC" "$TMP_APP" >>"$LOG_FILE" 2>&1
  if [ ! -x "$TMP_APP/$APP_BIN_REL" ]; then
    log "tmp app binary missing: $TMP_APP/$APP_BIN_REL"
    return 1
  fi
  xattr -rd com.apple.quarantine "$TMP_APP" >>"$LOG_FILE" 2>&1 || true
  if [ -d "$TARGET_APP" ]; then
    mv "$TARGET_APP" "$BACKUP_APP" >>"$LOG_FILE" 2>&1
  fi
  if ! mv "$TMP_APP" "$TARGET_APP" >>"$LOG_FILE" 2>&1; then
    log "move new app failed, trying rollback"
    rm -rf "$TARGET_APP" >>"$LOG_FILE" 2>&1 || true
    if [ -d "$BACKUP_APP" ]; then
      mv "$BACKUP_APP" "$TARGET_APP" >>"$LOG_FILE" 2>&1 || true
    fi
    return 1
  fi
  rm -rf "$BACKUP_APP" >>"$LOG_FILE" 2>&1 || true
  xattr -rd com.apple.quarantine "$TARGET_APP" >>"$LOG_FILE" 2>&1 || true
  return 0
}

relaunch_app() {
  if /usr/bin/open -n -a "$TARGET_APP" >>"$LOG_FILE" 2>&1; then
    return 0
  fi
  if /usr/bin/open -n "$TARGET_APP" >>"$LOG_FILE" 2>&1; then
    return 0
  fi
  log "open failed, trying binary launch"
  nohup "$TARGET_APP/$APP_BIN_REL" >>"$LOG_FILE" 2>&1 &
  return 0
}

log "updater started"
while kill -0 $PID 2>/dev/null; do
  sleep 1
done
log "host process exited"
if ! hdiutil attach "$DMG" -nobrowse -quiet -mountpoint "$MOUNT_DIR" >>"$LOG_FILE" 2>&1; then
  log "hdiutil attach failed: $DMG -> $MOUNT_DIR"
  exit 1
fi
APP_SRC=""
for name in $KNOWN_APPS; do
  if [ -d "$MOUNT_DIR/$name" ] && [ -d "$MOUNT_DIR/$name/Contents" ]; then
    APP_SRC="$MOUNT_DIR/$name"
    break
  fi
done
if [ -z "$APP_SRC" ]; then
  APP_SRC=$(find "$MOUNT_DIR" -maxdepth 1 -type d -name "*.app" 2>/dev/null | head -n 1 || true)
fi
if [ -z "$APP_SRC" ] || [ ! -d "$APP_SRC/Contents" ]; then
  log "no .app found inside dmg (mount=$MOUNT_DIR, app_src=$APP_SRC)"
  hdiutil detach "$MOUNT_DIR" -quiet >>"$LOG_FILE" 2>&1 || true
  exit 1
fi

if ! APP_BIN_REL=$(resolve_app_bin_rel "$APP_SRC"); then
  log "no binary in source app: $APP_SRC"
  hdiutil detach "$MOUNT_DIR" -quiet >>"$LOG_FILE" 2>&1 || true
  exit 1
fi

log "install source: $APP_SRC"
log "install target: $TARGET_APP"
log "source binary: $APP_BIN_REL"
if ! replace_app_direct; then
  log "direct replace failed, trying admin replace"
  run_admin_replace >>"$LOG_FILE" 2>&1
fi

if ! APP_BIN_REL=$(resolve_app_bin_rel "$TARGET_APP"); then
  log "target app binary missing after replace: $TARGET_APP"
  hdiutil detach "$MOUNT_DIR" -quiet >>"$LOG_FILE" 2>&1 || true
  exit 1
fi
if [ ! -x "$TARGET_APP/$APP_BIN_REL" ]; then
  log "target app binary missing after replace: $TARGET_APP/$APP_BIN_REL"
  hdiutil detach "$MOUNT_DIR" -quiet >>"$LOG_FILE" 2>&1 || true
  exit 1
fi

hdiutil detach "$MOUNT_DIR" -quiet >>"$LOG_FILE" 2>&1 || true
# 仅清理暂存副本，不删除用户原始 DMG
rm -rf "$MOUNT_DIR" "$DMG" "$STAGED" >>"$LOG_FILE" 2>&1 || true
relaunch_app
log "relaunch requested"
`, pid, dmgPath, targetApp, stagedDir, mountDir, logPath, knownBins, knownApps)
}
