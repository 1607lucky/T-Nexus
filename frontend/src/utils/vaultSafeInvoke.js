/**
 * 凭据库锁定状态 + Wails safeInvoke 拦截器。
 * 与后端 ListVaultGuardedMethods / vaultGuardedMethods 对齐。
 */
import { reactive } from 'vue'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { GetVaultStatus, ListVaultGuardedMethods } from '@/api/app'

const state = reactive({
  hasMasterPassword: false,
  unlocked: true,
  ready: false,
})

const LOCKED_MSG = '凭据库已锁定，请先解锁'

const FALLBACK_GUARDED = [
  'TestServerConnection', 'TestDatabaseConnection',
  'SaveServer', 'DeleteServer', 'ApplyServerPolicyTemplate', 'ApplyDatabasePolicyTemplate',
  'SaveDatabase', 'DeleteDatabase',
  'SaveVaultItem', 'DeleteVaultItem',
  'RevealSensitiveItem', 'DiscardSensitiveItem', 'PromoteSensitiveItem', 'PurgeSensitiveItems',
  'SaveMCPSettings', 'IssueMCPToken', 'UpdateMCPToken', 'RevokeMCPToken',
  'InstallCursorMCP', 'InstallMCPClient', 'UninstallMCPClient', 'WriteMCPGuidance',
  'SaveMCPCustomDangerPatterns', 'AddMCPOutboundHost',
  'SaveUserSkill', 'DeleteUserSkill', 'SetUserSkillEnabled',
  'ImportSkillsFromFile', 'ImportSkillsFromFolder', 'ExportSkillsZip', 'ExportSkillMarkdown',
  'ExportConfigBackup', 'ImportConfigBackup', 'PickAutoBackupDir', 'RunAutoBackupNow', 'TestMCPProxy',
  'SaveBuiltinAISettings', 'TestBuiltinAI', 'NewBuiltinAISession',
  'DeleteBuiltinAISession', 'DeleteBuiltinAISessions',
  'StartBuiltinAIChat', 'StartBuiltinAIChatNow',
  'RenameBuiltinAISession', 'SetBuiltinAISessionPinned',
  'RegenerateBuiltinAIChat', 'EditAndResendBuiltinAIChat', 'RetryBuiltinAIChat', 'ContinueBuiltinAIChat',
  'SaveBuiltinAIChatAsSkill', 'SaveBuiltinAIChatAsPipelineDraft',
  'StartApprovalAIReview',
  'SetVaultMasterPassword', 'ChangeVaultMasterPassword', 'DisableVaultMasterPassword',
  'SetVaultIdleLockMinutes', 'TrustHostKey',
]

export function isVaultLocked() {
  return !!(state.hasMasterPassword && !state.unlocked)
}

export function useVaultLockState() {
  return state
}

function applyStatus(st) {
  if (!st) return
  state.hasMasterPassword = !!st.hasMasterPassword
  state.unlocked = !!st.unlocked
  state.ready = true
}

async function refreshStatus() {
  try {
    applyStatus(await GetVaultStatus())
  } catch {
    state.ready = true
  }
}

function wrapGuarded(api, names) {
  const set = new Set(names || FALLBACK_GUARDED)
  for (const name of set) {
    const orig = api[name]
    if (typeof orig !== 'function') continue
    if (orig.__vaultGuarded) continue
    const wrapped = function (...args) {
      if (isVaultLocked()) {
        return Promise.reject(new Error(LOCKED_MSG))
      }
      return orig.apply(this, args)
    }
    wrapped.__vaultGuarded = true
    api[name] = wrapped
  }
}

export async function installVaultSafeInvoke() {
  await refreshStatus()
  EventsOn('vault:status', applyStatus)

  let guarded = FALLBACK_GUARDED
  try {
    const list = await ListVaultGuardedMethods()
    if (Array.isArray(list) && list.length) guarded = list
  } catch {
    /* 绑定未刷新时用兜底清单 */
  }

  const tryWrap = () => {
    const api = window?.go?.app?.App
    if (!api) return false
    wrapGuarded(api, guarded)
    return true
  }
  if (!tryWrap()) {
    const t = setInterval(() => {
      if (tryWrap()) clearInterval(t)
    }, 200)
    setTimeout(() => clearInterval(t), 15000)
  }

  let lastTouch = 0
  const touch = () => {
    if (isVaultLocked()) return
    const now = Date.now()
    if (now - lastTouch < 30000) return
    lastTouch = now
    try {
      window.go?.app?.App?.VaultTouchActivity?.()
    } catch { /* ignore */ }
  }
  window.addEventListener('pointerdown', touch, { passive: true })
  window.addEventListener('keydown', touch, { passive: true })
}
