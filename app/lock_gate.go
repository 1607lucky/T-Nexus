package app

import (
	"fmt"

	"TNexus/crypto"
)

// vaultGuardedMethods 锁定时拒绝的 Wails 绑定（与前端 vaultSafeInvoke 对齐）。
// 允许：列表只读、审计查看、Unlock / 忘记主密码重置、Vault 状态、主题/外观只读。
var vaultGuardedMethods = []string{
	"TestServerConnection",
	"TestDatabaseConnection",
	"SaveServer",
	"DeleteServer",
	"ApplyServerPolicyTemplate",
	"ApplyDatabasePolicyTemplate",
	"SaveDatabase",
	"DeleteDatabase",
	"SaveVaultItem",
	"DeleteVaultItem",
	"RevealSensitiveItem",
	"DiscardSensitiveItem",
	"PromoteSensitiveItem",
	"PurgeSensitiveItems",
	"SaveMCPSettings",
	"IssueMCPToken",
	"UpdateMCPToken",
	"RevokeMCPToken",
	"InstallCursorMCP",
	"InstallMCPClient",
	"UninstallMCPClient",
	"WriteMCPGuidance",
	"SaveMCPCustomDangerPatterns",
	"AddMCPOutboundHost",
	"SaveUserSkill",
	"DeleteUserSkill",
	"SetUserSkillEnabled",
	"ImportSkillsFromFile",
	"ImportSkillsFromFolder",
	"ExportSkillsZip",
	"ExportSkillMarkdown",
	"ExportConfigBackup",
	"ImportConfigBackup",
	"PickAutoBackupDir",
	"RunAutoBackupNow",
	"TestMCPProxy",
	"SaveBuiltinAISettings",
	"TestBuiltinAI",
	"NewBuiltinAISession",
	"DeleteBuiltinAISession",
	"DeleteBuiltinAISessions",
	"StartBuiltinAIChat",
	"StartBuiltinAIChatNow",
	"RenameBuiltinAISession",
	"SetBuiltinAISessionPinned",
	"RegenerateBuiltinAIChat",
	"EditAndResendBuiltinAIChat",
	"RetryBuiltinAIChat",
	"ContinueBuiltinAIChat",
	"SaveBuiltinAIChatAsSkill",
	"SaveBuiltinAIChatAsPipelineDraft",
	"StartApprovalAIReview",
	"SetVaultMasterPassword",
	"ChangeVaultMasterPassword",
	"DisableVaultMasterPassword",
	"SetVaultIdleLockMinutes",
	"TrustHostKey",
	"UpdateWebConsoleSettings",
	"CreateWebUser",
	"UpdateWebUser",
	"DeleteWebUser",
	"TestWebUserWebhook",
	"RevokeWebUserSessions",
}

// ListVaultGuardedMethods 供前端 safeInvoke 对齐
func (a *App) ListVaultGuardedMethods() []string {
	out := make([]string, len(vaultGuardedMethods))
	copy(out, vaultGuardedMethods)
	return out
}

func (a *App) requireUnlocked() error {
	if crypto.CheckIdleLock() {
		a.onVaultLocked()
	}
	if crypto.IsLocked() {
		return fmt.Errorf("凭据库已锁定，请先解锁")
	}
	return nil
}

func (a *App) onVaultLocked() {
	if a.mcpSvc != nil {
		a.mcpSvc.CloseAllConnectionsOnLock()
		a.mcpSvc.ClearBuiltinAISessionsOnLock()
	}
	a.emitVaultStatus()
}
