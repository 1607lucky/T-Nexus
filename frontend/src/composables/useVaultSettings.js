import { computed, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { vaultSummary } from '../utils/settingsDigest'
import * as App from '@/api/app'

const PASSWORD_INPUT = { inputType: 'password' }

/**
 * 凭据库安全设置：解锁 / 锁定 / 主密码开关 / 空闲自动锁定。
 *
 * 所有写操作都遵循「先问后端要状态、再刷本地快照」的顺序，
 * 不靠本地推测解锁态——后端可能因空闲超时自己锁上。
 *
 * @returns {object} 状态快照、摘要文案与动作
 */
export function useVaultSettings() {
  const vault = ref({ unlocked: false, mode: 'basic', keyringBackend: '', idleLockMinutes: 0 })
  const idleMinutes = ref(0)

  const summary = computed(() => vaultSummary(vault.value))
  const isMaster = computed(() => vault.value.mode === 'master')

  /** 重新拉取凭据库状态 */
  async function refreshVault() {
    try {
      vault.value = (await App.GetVaultStatus()) || vault.value
      idleMinutes.value = Number(vault.value.idleLockMinutes || 0)
    } catch {
      // 读不到就保留上次快照，不打断设置页
    }
  }

  /** 解锁（弹框取消时静默返回） */
  async function unlockVault() {
    if (vault.value.unlocked) return
    let value = ''
    try {
      const res = await ElMessageBox.prompt('请输入主密码', '解锁凭据库', {
        ...PASSWORD_INPUT,
        confirmButtonText: '解锁',
      })
      value = res.value || ''
    } catch {
      return
    }
    try {
      await App.UnlockVault(value)
      ElMessage.success('已解锁')
    } catch (e) {
      ElMessage.error(friendlyError(e, '解锁失败'))
    }
    await refreshVault()
  }

  /** 锁定 */
  async function lockVault() {
    try {
      await App.LockVault()
      ElMessage.success('已锁定')
    } catch (e) {
      ElMessage.error(friendlyError(e, '锁定失败'))
    }
    await refreshVault()
  }

  /** 启用主密码：两次输入一致才提交 */
  async function enableMaster() {
    let p1 = ''
    let p2 = ''
    try {
      const a = await ElMessageBox.prompt('设置主密码', '启用主密码', PASSWORD_INPUT)
      p1 = a.value || ''
      const b = await ElMessageBox.prompt('再次确认主密码', '启用主密码', PASSWORD_INPUT)
      p2 = b.value || ''
    } catch {
      return
    }
    try {
      await App.SetVaultMasterPassword(p1, p2)
      ElMessage.success('已启用主密码')
    } catch (e) {
      ElMessage.error(friendlyError(e, '启用主密码失败'))
    }
    await refreshVault()
  }

  /** 关闭主密码 */
  async function disableMaster() {
    let value = ''
    try {
      const res = await ElMessageBox.prompt('请输入主密码以关闭', '关闭主密码', PASSWORD_INPUT)
      value = res.value || ''
    } catch {
      return
    }
    try {
      await App.DisableVaultMasterPassword(value)
      ElMessage.success('已关闭主密码')
    } catch (e) {
      ElMessage.error(friendlyError(e, '关闭主密码失败'))
    }
    await refreshVault()
  }

  /** 修改主密码：旧密码 + 新密码 + 确认 */
  async function changeMaster() {
    let oldPass = ''
    let newPass = ''
    let confirm = ''
    try {
      const a = await ElMessageBox.prompt('当前主密码', '修改主密码', PASSWORD_INPUT)
      oldPass = a.value || ''
      const b = await ElMessageBox.prompt('新主密码', '修改主密码', PASSWORD_INPUT)
      newPass = b.value || ''
      const c = await ElMessageBox.prompt('确认新主密码', '修改主密码', PASSWORD_INPUT)
      confirm = c.value || ''
    } catch {
      return
    }
    try {
      await App.ChangeVaultMasterPassword(oldPass, newPass, confirm)
      ElMessage.success('主密码已修改')
    } catch (e) {
      ElMessage.error(friendlyError(e, '修改主密码失败'))
    }
    await refreshVault()
  }

  /**
   * 保存空闲自动锁定分钟数
   * @param {number|undefined} v 输入框回抛的分钟数
   */
  async function saveIdleLock(v) {
    try {
      await App.SetVaultIdleLockMinutes(Number(v) || 0)
      ElMessage.success('空闲锁定已更新')
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    }
    await refreshVault()
  }

  return {
    vault,
    idleMinutes,
    summary,
    isMaster,
    refreshVault,
    unlockVault,
    lockVault,
    enableMaster,
    disableMaster,
    changeMaster,
    saveIdleLock,
  }
}
