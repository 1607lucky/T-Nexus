package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"TNexus/crypto"
	"TNexus/data"
	"TNexus/mcp"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// App Wails 应用。
//
// 各领域能力通过嵌入的小型 receiver 提升到本类型的方法集，Wails 只绑这一个对象，
// 前端调用形态不变；实现分散在 bindings_domain.go 里声明的几个类型上。
//
// 必须用 NewApp() 构造：嵌入的 receiver 在构造时接上反向指针，零值 &App{} 会解引用空指针。
type App struct {
	ctx    context.Context
	mcpSvc *mcp.Service

	winRestoreMu    sync.Mutex
	chromeMaximised bool
	winRestoreSaved bool
	winRestoreX     int
	winRestoreY     int
	winRestoreW     int
	winRestoreH     int
	lastWinToggleAt time.Time

	*PipelineAPI
	*SkillAPI
	*S3API
	*BuiltinAIAPI
	*McpOpsAPI
	*UpdateAPI
}

func NewApp() *App {
	a := &App{}
	a.PipelineAPI = &PipelineAPI{app: a}
	a.SkillAPI = &SkillAPI{app: a}
	a.S3API = &S3API{app: a}
	a.BuiltinAIAPI = &BuiltinAIAPI{app: a}
	a.McpOpsAPI = &McpOpsAPI{app: a}
	a.UpdateAPI = &UpdateAPI{app: a}
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	bindAppRef(a)
	installMacAppTerminateHook()
	// 再补一次：部分时机 NSApp.delegate 尚未就绪
	go func() {
		time.Sleep(300 * time.Millisecond)
		installMacAppTerminateHook()
	}()
	a.applyWindowTheme(a.GetThemeSettings().Mode)
	migrateLegacyAutoStart()
	cleanupUpdateLeftovers()
	// 更新后看门狗：新版本连续两次启动都没能确认稳定，就回滚到上一版本。
	if backup, _ := RollbackUnstableUpdate(); backup != "" {
		go func() {
			time.Sleep(300 * time.Millisecond)
			if err := relaunchRolledBack(backup); err != nil {
				data.AppLogf("[update] 回滚版本启动失败: %v", err)
				return
			}
			markAllowQuit()
			wailsRuntime.Quit(a.ctx)
		}()
		return
	}
	a.startMCP()
	a.startVaultIdleWatcher()
	a.emitVaultStatus()
	a.syncPreventSleepFromSettings()
	a.autoCheckUpdate()
	// 能正常跑到这里说明新版本可用，20 秒后清除 pending 并删除回滚备份。
	go func() {
		time.Sleep(20 * time.Second)
		ConfirmUpdateStable()
	}()
}

func (a *App) startVaultIdleWatcher() {
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-t.C:
				if crypto.CheckIdleLock() {
					a.onVaultLocked()
				}
			}
		}
	}()
}

func (a *App) shutdown(ctx context.Context) {
	_ = a.applyPreventSleep(false)
	a.stopMCP()
}

func (a *App) applyWindowTheme(mode string) {
	if a.ctx == nil {
		return
	}
	switch mode {
	case "dark":
		wailsRuntime.WindowSetDarkTheme(a.ctx)
		// 对齐 JetBrains New UI 深色 --bg (#1e1f22)，避免顶栏/边缘露浅色缝
		wailsRuntime.WindowSetBackgroundColour(a.ctx, 30, 31, 34, 255)
	case "system":
		wailsRuntime.WindowSetSystemDefaultTheme(a.ctx)
	default:
		wailsRuntime.WindowSetLightTheme(a.ctx)
		wailsRuntime.WindowSetBackgroundColour(a.ctx, 255, 255, 255, 255)
	}
}

// GetThemeSettings 主题设置
func (a *App) GetThemeSettings() data.ThemeSettings {
	return data.LoadThemeSettings()
}

// SaveThemeSettings 保存主题并广播
func (a *App) SaveThemeSettings(settings data.ThemeSettings) error {
	data.NormalizeThemeSettings(&settings)
	if err := data.SaveThemeSettings(settings); err != nil {
		return err
	}
	a.applyWindowTheme(settings.Mode)
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "theme:changed", settings)
	}
	return nil
}

func (a *App) startMCP() {
	if a.mcpSvc != nil {
		return
	}
	a.mcpSvc = mcp.New()
	a.mcpSvc.SetEmitter(func(event string, payload any) {
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, event, payload)
		}
	})
	settings := a.mcpSvc.GetSettings()
	if !settings.AutoStart {
		if settings.Enabled {
			settings.Enabled = false
			_ = a.mcpSvc.UpdateSettings(settings)
		}
		// MCP 未自动开时，远程审核仍可独立启动
		if err := a.mcpSvc.EnsureWebConsoleStarted(); err != nil {
			fmt.Println("远程审核启动失败:", err)
		}
		return
	}
	if !settings.Enabled {
		settings.Enabled = true
		_ = a.mcpSvc.UpdateSettings(settings)
		return
	}
	if err := a.mcpSvc.StartHTTP(); err != nil {
		fmt.Println("MCP 启动失败:", err)
	}
	a.emitMCPStatusChanged()
}

func (a *App) stopMCP() {
	if a.mcpSvc != nil {
		a.mcpSvc.Stop()
	}
}

func (a *App) emitMCPStatusChanged() {
	if a.ctx == nil || a.mcpSvc == nil {
		return
	}
	wailsRuntime.EventsEmit(a.ctx, "mcp:status-changed", a.mcpSvc.GetStatus())
}

func (a *App) GetMCPStatus() mcp.Status {
	if a.mcpSvc == nil {
		return mcp.Status{}
	}
	return a.mcpSvc.GetStatus()
}

func (a *App) GetMCPSettings() mcp.Settings {
	if a.mcpSvc == nil {
		return mcp.Settings{}
	}
	return a.mcpSvc.GetSettings()
}

func (a *App) SaveMCPSettings(in mcp.Settings) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	err := a.mcpSvc.UpdateSettings(in)
	a.emitMCPStatusChanged()
	return err
}

func (a *App) GetMCPSnippets() mcp.ClientSnippet {
	if a.mcpSvc == nil {
		return mcp.ClientSnippet{}
	}
	return a.mcpSvc.Snippets()
}

func (a *App) ListMCPTokens() []mcp.Token {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListTokens()
}

func (a *App) IssueMCPToken(opts mcp.IssueOpts) (mcp.IssuedToken, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.IssuedToken{}, err
	}
	if a.mcpSvc == nil {
		return mcp.IssuedToken{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.IssueToken(opts)
}

func (a *App) UpdateMCPToken(opts mcp.UpdateTokenOpts) (mcp.Token, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.Token{}, err
	}
	if a.mcpSvc == nil {
		return mcp.Token{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.UpdateToken(opts)
}

func (a *App) RevokeMCPToken(id string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.RevokeToken(id)
}

func (a *App) InstallCursorMCP(opts mcp.IssueOpts) (mcp.IssuedToken, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.IssuedToken{}, err
	}
	if a.mcpSvc == nil {
		return mcp.IssuedToken{}, fmt.Errorf("MCP 服务未初始化")
	}
	st := a.mcpSvc.GetSettings()
	if !st.Enabled {
		st.Enabled = true
		if err := a.mcpSvc.UpdateSettings(st); err != nil {
			return mcp.IssuedToken{}, err
		}
	}
	issued, err := a.mcpSvc.InstallCursor(opts)
	a.emitMCPStatusChanged()
	return issued, err
}

func (a *App) ListMCPClients() []mcp.ClientLink {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListClientLinks()
}

func (a *App) InstallMCPClient(id string, opts mcp.InstallOpts) (mcp.IssuedToken, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.IssuedToken{}, err
	}
	if a.mcpSvc == nil {
		return mcp.IssuedToken{}, fmt.Errorf("MCP 服务未初始化")
	}
	st := a.mcpSvc.GetSettings()
	if !st.Enabled {
		st.Enabled = true
		if err := a.mcpSvc.UpdateSettings(st); err != nil {
			return mcp.IssuedToken{}, err
		}
	}
	issued, err := a.mcpSvc.InstallClient(id, opts)
	a.emitMCPStatusChanged()
	return issued, err
}

func (a *App) UninstallMCPClient(id string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	err := a.mcpSvc.UninstallClient(id)
	a.emitMCPStatusChanged()
	return err
}

func (a *App) WriteMCPGuidance(clientID string) (mcp.GuidanceStatus, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.GuidanceStatus{}, err
	}
	if a.mcpSvc == nil {
		return mcp.GuidanceStatus{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.WriteGuidance(clientID)
}

func (a *App) GetMCPGuidancePreview(clientID string) string {
	if a.mcpSvc == nil {
		return ""
	}
	return a.mcpSvc.GuidancePreview(clientID)
}

func (a *App) ListMCPApprovals() []mcp.ApprovalItem {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListApprovals()
}

func (a *App) ResolveMCPApproval(id string, allow bool, reason string) error {
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.ResolveApproval(id, allow, reason)
}

func (a *App) ResolveMCPApprovalBatch(ids []string, allow bool, reason string) (mcp.ApprovalBatchResult, error) {
	if a.mcpSvc == nil {
		return mcp.ApprovalBatchResult{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.ResolveApprovalBatch(ids, allow, reason), nil
}

// GetMCPApprovalContext 审批页上下文：该服务器/库最近审计
func (a *App) GetMCPApprovalContext(server string) []mcp.AuditEntry {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ApprovalContext(server, 8)
}

func (a *App) ListServers() []mcp.Server {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListServerRecordsPublic()
}

func (a *App) SaveServer(in mcp.Server) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	if strings.TrimSpace(in.Alias) == "" && strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("请填写服务器别名")
	}
	err := a.mcpSvc.SaveServer(in)
	a.emitMCPStatusChanged()
	return err
}

func (a *App) DeleteServer(alias string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	err := a.mcpSvc.DeleteServer(alias)
	a.emitMCPStatusChanged()
	return err
}

func (a *App) TestServerConnection(alias string) (map[string]any, error) {
	if err := a.requireUnlocked(); err != nil {
		return nil, err
	}
	if a.mcpSvc == nil {
		return nil, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.TestServerConnection(alias)
}

func (a *App) ListDatabases() []mcp.Database {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListDatabaseRecordsPublic()
}

func (a *App) SaveDatabase(in mcp.Database) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	err := a.mcpSvc.SaveDatabase(in)
	a.emitMCPStatusChanged()
	return err
}

func (a *App) DeleteDatabase(alias string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	err := a.mcpSvc.DeleteDatabase(alias)
	a.emitMCPStatusChanged()
	return err
}

func (a *App) TestDatabaseConnection(alias string) (map[string]any, error) {
	if err := a.requireUnlocked(); err != nil {
		return nil, err
	}
	if a.mcpSvc == nil {
		return nil, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.TestDatabaseConnection(alias)
}

func (a *App) ListVaultItems(server string) []map[string]any {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListInstalledPublic(server)
}

func (a *App) SaveVaultItem(opts mcp.SaveInstalledOpts) (map[string]any, error) {
	if err := a.requireUnlocked(); err != nil {
		return nil, err
	}
	if a.mcpSvc == nil {
		return nil, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.SaveInstalledManual(opts)
}

func (a *App) DeleteVaultItem(id string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.DeleteInstalled(id)
}

func (a *App) ListSensitiveItems() []map[string]any {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListSensitiveMeta()
}

func (a *App) RevealSensitiveItem(id string) (string, error) {
	if err := a.requireUnlocked(); err != nil {
		return "", err
	}
	if a.mcpSvc == nil {
		return "", fmt.Errorf("MCP 未初始化")
	}
	return a.mcpSvc.RevealSensitive(id)
}

func (a *App) DiscardSensitiveItem(id string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.DiscardSensitive(id)
}

func (a *App) PurgeSensitiveItems() (int, error) {
	if err := a.requireUnlocked(); err != nil {
		return 0, err
	}
	if a.mcpSvc == nil {
		return 0, nil
	}
	return a.mcpSvc.PurgeSensitiveVault()
}

func (a *App) PromoteSensitiveItem(opts mcp.PromoteSensitiveOpts) (map[string]any, error) {
	if err := a.requireUnlocked(); err != nil {
		return nil, err
	}
	if a.mcpSvc == nil {
		return nil, fmt.Errorf("MCP 未初始化")
	}
	return a.mcpSvc.PromoteSensitive(opts)
}

func (a *App) ListSkills() []map[string]any {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListSkillsPublic()
}

func (a *App) GetVaultStatus() crypto.Status {
	crypto.CheckIdleLock()
	return crypto.GetStatus()
}

func (a *App) UnlockVault(masterPassword string) error {
	if err := crypto.Unlock(masterPassword); err != nil {
		return err
	}
	crypto.TouchActivity()
	if a.mcpSvc != nil {
		a.mcpSvc.ReloadBuiltinAISessionsAfterUnlock()
		a.mcpSvc.ReloadPipelineRunsAfterUnlock()
	}
	a.emitVaultStatus()
	return nil
}

func (a *App) LockVault() {
	// 锁定前先把会话加密落盘，随后清内存
	if a.mcpSvc != nil {
		a.mcpSvc.PersistBuiltinAISessions()
	}
	crypto.Lock()
	a.onVaultLocked()
}

func (a *App) SetVaultMasterPassword(password, confirm string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if err := crypto.SetMasterPassword(password, confirm); err != nil {
		return err
	}
	a.emitVaultStatus()
	return nil
}

func (a *App) ChangeVaultMasterPassword(oldPass, newPass, confirm string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if err := crypto.ChangeMasterPassword(oldPass, newPass, confirm); err != nil {
		return err
	}
	a.emitVaultStatus()
	return nil
}

func (a *App) DisableVaultMasterPassword(password string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if err := crypto.DisableMasterPassword(password); err != nil {
		return err
	}
	a.emitVaultStatus()
	return nil
}

func (a *App) SetVaultIdleLockMinutes(minutes int) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if err := crypto.SetIdleLockMinutes(minutes); err != nil {
		return err
	}
	a.emitVaultStatus()
	return nil
}

// VaultTouchActivity 前端活动心跳，重置空闲锁定计时
func (a *App) VaultTouchActivity() {
	if crypto.IsLocked() {
		return
	}
	crypto.TouchActivity()
}

// ResetVaultForgotMasterPassword 忘记主密码：清空全部凭据密文（保留列表），换新 DEK，关闭主密码（无需旧密码）
func (a *App) ResetVaultForgotMasterPassword() error {
	if a.mcpSvc != nil {
		if err := a.mcpSvc.WipeAllCredentialSecrets(); err != nil {
			return err
		}
	}
	if err := crypto.ResetForgotMasterPassword(); err != nil {
		return err
	}
	if a.mcpSvc != nil {
		a.mcpSvc.ReloadConfigFromDisk()
	}
	a.emitVaultStatus()
	return nil
}

func (a *App) emitVaultStatus() {
	st := crypto.GetStatus()
	if a.ctx != nil {
		wailsRuntime.EventsEmit(a.ctx, "vault:status", st)
	}
	if a.mcpSvc != nil {
		a.mcpSvc.PublishWebVaultStatus()
	}
}

// RetryVaultInit 重新初始化凭据库：钥匙串短暂不可用（如刚登录系统）时，
// 用户可在「凭据库」页点「重新初始化」，不用重启应用。
func (a *App) RetryVaultInit() error {
	err := crypto.InitVault()
	if err != nil {
		data.AppLogf("[vault] 重新初始化失败: %v", err)
	}
	a.emitVaultStatus()
	return err
}

func (a *App) TrustHostKey(host string, port int, fingerprint string, persistent bool) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if persistent {
		return data.GlobalHostKeyManager().Trust(host, port, fingerprint)
	}
	data.GlobalHostKeyManager().TrustSession(host, port, fingerprint)
	return nil
}

// SelectKeyFile 选择 SSH 私钥文件
func (a *App) SelectKeyFile() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("应用未就绪")
	}
	path, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title:           "选择 SSH 私钥",
		ShowHiddenFiles: true,
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(path), nil
}

func (a *App) ListTrustedHosts() []data.KnownHostRecord {
	return data.GlobalHostKeyManager().List()
}

func (a *App) RemoveTrustedHost(host string, port int) error {
	return data.GlobalHostKeyManager().Remove(host, port)
}

func (a *App) QueryMCPAudit(limit int) []mcp.AuditEntry {
	if a.mcpSvc == nil {
		return nil
	}
	if limit <= 0 {
		limit = 100
	}
	return a.mcpSvc.QueryAudit(limit)
}

// GetMCPAuditStorage 审计落盘条数与文件大小
func (a *App) GetMCPAuditStorage() mcp.AuditStorage {
	if a.mcpSvc == nil {
		return mcp.AuditStorage{}
	}
	return a.mcpSvc.AuditStorage()
}

// PurgeMCPAudit 按保留策略清理过期审计
func (a *App) PurgeMCPAudit() (int, error) {
	if a.mcpSvc == nil {
		return 0, nil
	}
	return a.mcpSvc.PurgeAuditByRetention()
}

// ExportConfigBackup 弹出保存对话框，导出加密配置 zip（默认不含审计日志）。
// 文件名含设置里的备份标识；标识为空时拒绝导出。
func (a *App) ExportConfigBackup(includeAudit bool) (string, error) {
	if err := a.requireUnlocked(); err != nil {
		return "", err
	}
	if a.mcpSvc == nil {
		return "", fmt.Errorf("MCP 未初始化")
	}
	if a.ctx == nil {
		return "", fmt.Errorf("应用未就绪")
	}
	label, err := mcp.SanitizeBackupLabel(a.mcpSvc.GetSettings().BackupLabel)
	if err != nil {
		return "", err
	}
	path, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "导出 T-Nexus 加密配置备份",
		DefaultFilename: mcp.ManualBackupFilename(label),
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "Zip", Pattern: "*.zip"},
		},
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("已取消")
	}
	out, err := a.mcpSvc.ExportConfigBackup(path, includeAudit)
	if err != nil {
		return "", err
	}
	a.mcpSvc.MarkConfigBackupDone()
	return out, nil
}

// ImportConfigBackup 选择 zip 恢复加密配置。
func (a *App) ImportConfigBackup() (mcp.ImportBackupResult, error) {
	var empty mcp.ImportBackupResult
	if err := a.requireUnlocked(); err != nil {
		return empty, err
	}
	if a.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 未初始化")
	}
	if a.ctx == nil {
		return empty, fmt.Errorf("应用未就绪")
	}
	path, err := wailsRuntime.OpenFileDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title: "导入 T-Nexus 加密配置备份",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "Zip", Pattern: "*.zip"},
		},
	})
	if err != nil {
		return empty, err
	}
	if strings.TrimSpace(path) == "" {
		return empty, fmt.Errorf("已取消")
	}
	res, err := a.mcpSvc.ImportConfigBackup(path)
	if err != nil {
		return empty, err
	}
	a.emitVaultStatus()
	return res, nil
}

// PickAutoBackupDir 选择自动备份输出目录
func (a *App) PickAutoBackupDir() (string, error) {
	if err := a.requireUnlocked(); err != nil {
		return "", err
	}
	if a.ctx == nil {
		return "", fmt.Errorf("应用未就绪")
	}
	path, err := wailsRuntime.OpenDirectoryDialog(a.ctx, wailsRuntime.OpenDialogOptions{
		Title: "选择自动备份目录",
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("已取消")
	}
	return path, nil
}

// TestMCPProxy 用表单中的代理配置测连通（无需先保存）
func (a *App) TestMCPProxy(proxy mcp.ProxySettings, testURL string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 未初始化")
	}
	return a.mcpSvc.TestProxyConfig(proxy, testURL)
}

// Startup / Shutdown 供 main 绑定
func (a *App) Startup(ctx context.Context)  { a.startup(ctx) }
func (a *App) Shutdown(ctx context.Context) { a.shutdown(ctx) }
