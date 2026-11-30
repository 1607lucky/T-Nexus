package app

import (
	"fmt"

	"TNexus/app/vaultguard"
	"TNexus/crypto"
)

// ListVaultGuardedMethods 供前端 safeInvoke 对齐
func (a *App) ListVaultGuardedMethods() []string {
	return vaultguard.Methods()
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
