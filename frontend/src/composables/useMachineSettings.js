import { reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { autoStartSaveNotice } from '../utils/settingsDigest'
import * as App from '@/api/app'

/**
 * 本机偏好：应用信息（版本）、窗口关闭行为、开机自启。
 * 三项都是「读一次 → 用户改 → 写回 → 再读一次」，放在一起是因为
 * 它们共享同一个刷新时机（切回设置页 / 首次挂载）。
 *
 * @returns {object} 状态与动作
 */
export function useMachineSettings() {
  const appVersion = ref('v0.0.0')
  const appSettings = reactive({ closeAction: 'minimize' })
  const autoStart = reactive({ supported: true, enabled: false, needsApproval: false, target: '', location: '', hint: '' })
  const autoStartSaving = ref(false)

  /** 读当前版本 */
  async function refreshVersion() {
    try {
      appVersion.value = (await App.GetAppVersion()) || 'v0.0.0'
    } catch {
      appVersion.value = 'v0.0.0'
    }
  }

  /** 读窗口设置；非法值一律回落最小化 */
  async function refreshAppSettings() {
    try {
      const s = await App.GetAppSettings()
      appSettings.closeAction = s?.closeAction === 'quit' ? 'quit' : 'minimize'
    } catch {
      appSettings.closeAction = 'minimize'
    }
  }

  /** 保存窗口关闭行为 */
  async function saveAppSettings() {
    try {
      await App.SaveAppSettings({ closeAction: appSettings.closeAction === 'quit' ? 'quit' : 'minimize' })
      ElMessage.success('窗口设置已保存')
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    }
  }

  /** 读开机自启状态 */
  async function refreshAutoStart() {
    try {
      const s = await App.GetAutoStart()
      autoStart.supported = !!s?.supported
      autoStart.enabled = !!s?.enabled
      autoStart.needsApproval = !!s?.needsApproval
      autoStart.target = s?.target || ''
      autoStart.location = s?.location || ''
      autoStart.hint = s?.hint || ''
    } catch (e) {
      autoStart.supported = false
      autoStart.hint = friendlyError(e, '读取开机自启状态失败')
    }
  }

  /** 打开系统登录项设置（部分系统需要用户手动批准） */
  async function openAutoStartSettings() {
    try {
      await App.OpenAutoStartSettings()
    } catch (e) {
      ElMessage.error(friendlyError(e, '打开系统设置失败'))
    }
  }

  /**
   * 切换开机自启并回读真实状态
   * @param {boolean} value 开关目标值
   */
  async function saveAutoStart(value) {
    autoStartSaving.value = true
    try {
      await App.SetAutoStart(!!value)
      await refreshAutoStart()
      const notice = autoStartSaveNotice(autoStart, !!value)
      if (notice.type === 'success') ElMessage.success(notice.message)
      else ElMessage.warning(notice.message)
    } catch (e) {
      ElMessage.error(friendlyError(e, '设置失败'))
      await refreshAutoStart()
    } finally {
      autoStartSaving.value = false
    }
  }

  return {
    appVersion,
    appSettings,
    autoStart,
    autoStartSaving,
    refreshVersion,
    refreshAppSettings,
    saveAppSettings,
    refreshAutoStart,
    openAutoStartSettings,
    saveAutoStart,
  }
}
