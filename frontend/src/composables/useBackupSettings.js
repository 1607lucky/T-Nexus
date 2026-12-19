import { computed, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import {
  autoBackupGuard,
  buildBackupPayload,
  exportFileName,
  formFromBackupSettings,
  lastBackupLabel,
  sanitizeBackupLabel,
  s3OptionLabel,
} from '../utils/backupDigest'
import * as App from '@/api/app'

/** 用户取消文件选择/导出时后端抛的错误里含「取消」 */
function isCancelled(e) {
  return String(e?.message || e || '').includes('取消')
}

/**
 * 备份页状态与动作。
 *
 * 状态源有两个：备份态势（GetBackupStatus，决定状态条）与 MCP 设置里的备份段
 * （决定表单）。两者分开拉，任一失败都不影响另一块显示。
 *
 * @param {{onNavigate?: Function}} opts 页面跳转回调（去 S3 登记）
 * @returns {object} 状态、表单与动作
 */
export function useBackupSettings({ onNavigate } = {}) {
  const status = ref({ due: false, hint: '', lastBackupAt: '', remindDays: 14 })
  const form = reactive(formFromBackupSettings(null))
  const s3List = ref([])
  const autoFiles = ref([])
  const autoRunning = ref(false)
  const importing = ref(false)
  const restoringPath = ref('')

  // 导出对话框
  const exportDlg = ref(false)
  const includeAudit = ref(false)
  const exporting = ref(false)

  const lastBackupText = computed(() => lastBackupLabel(status.value?.lastBackupAt))
  const exportNamePreview = computed(() => exportFileName(form.backupLabel))

  /** 拉齐态势、设置、S3 列表、自动备份产物 */
  async function refresh() {
    try {
      status.value = (await App.GetBackupStatus()) || {}
    } catch {
      status.value = {}
    }
    try {
      const st = (await App.GetMCPSettings()) || {}
      Object.assign(form, formFromBackupSettings(st))
    } catch {
      // 设置读不到就保留上次表单，不打断页面
    }
    try {
      s3List.value = (await App.ListS3Storages()) || []
    } catch {
      s3List.value = []
    }
    try {
      autoFiles.value = (await App.ListAutoBackups()) || []
    } catch {
      autoFiles.value = []
    }
  }

  /**
   * 保存备份设置
   * @returns {Promise<boolean>} 是否保存成功
   */
  async function saveSettings() {
    try {
      if (form.backupLabel) form.backupLabel = sanitizeBackupLabel(form.backupLabel)
      const guard = autoBackupGuard(form)
      if (!guard.ok) {
        form.autoBackupEnabled = false
        ElMessage.warning(guard.message)
        return false
      }
      const cur = await App.GetMCPSettings()
      await App.SaveMCPSettings(buildBackupPayload(cur, form))
      await refresh()
      return true
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
      return false
    }
  }

  /** 切换自动备份开关：没标识就回滚，避免存成「开着但备份不出文件」 */
  async function onToggleAuto() {
    if (form.autoBackupEnabled && !sanitizeBackupLabel(form.backupLabel)) {
      form.autoBackupEnabled = false
      ElMessage.warning('启用自动备份前请先填写标识')
      return
    }
    await saveSettings()
  }

  /** 选本机目录 */
  async function pickDir() {
    try {
      const path = await App.PickAutoBackupDir()
      if (!path) return
      form.autoBackupDir = path
      await saveSettings()
    } catch (e) {
      if (isCancelled(e)) return
      ElMessage.error(friendlyError(e, '选择目录失败'))
    }
  }

  /** 打开导出对话框（每次重置为「仅配置」） */
  function openExportDlg() {
    includeAudit.value = false
    exportDlg.value = true
  }

  /** 确认导出 */
  async function confirmExport() {
    const label = sanitizeBackupLabel(form.backupLabel)
    if (!label) {
      ElMessage.warning('请先填写备份标识')
      return
    }
    form.backupLabel = label
    exporting.value = true
    try {
      await saveSettings()
      const st = await App.GetVaultStatus()
      if (st && !(st.hasMasterPassword || st.mode === 'master')) {
        ElMessage.warning('未启用主密码：请妥善保管备份文件（持有文件即可恢复凭据）')
      }
      const path = await App.ExportConfigBackup(!!includeAudit.value)
      exportDlg.value = false
      if (path) ElMessage.success(`已导出：${path}`)
      await refresh()
    } catch (e) {
      if (isCancelled(e)) {
        exportDlg.value = false
        return
      }
      ElMessage.error(friendlyError(e, '导出失败'))
    } finally {
      exporting.value = false
    }
  }

  /** 导入备份（覆盖当前配置，可能要求主密码） */
  async function importBackup() {
    try {
      await ElMessageBox.confirm(
        '将覆盖当前配置（导入前另存为 mcp.pre-import-*）。若备份启用了主密码，导入后需用该密码解锁。',
        '导入配置备份',
        { type: 'warning', confirmButtonText: '选择 zip', cancelButtonText: '取消' },
      )
    } catch {
      return
    }
    importing.value = true
    try {
      const res = (await App.ImportConfigBackup()) || {}
      await refresh()
      if (res.warning) {
        ElMessage.warning(res.warning)
      } else if (res.needsUnlock) {
        ElMessage.success(
          res.preImportBackup
            ? `已导入，请输入备份时的主密码解锁。原配置：${res.preImportBackup}`
            : '已导入，请输入备份时的主密码解锁',
        )
      } else {
        ElMessage.success(res.preImportBackup ? `已导入；原配置：${res.preImportBackup}` : '已导入')
      }
    } catch (e) {
      if (isCancelled(e)) return
      ElMessage.error(friendlyError(e, '导入失败'))
    } finally {
      importing.value = false
    }
  }

  /** 从对象存储自动备份一键下载并恢复 */
  async function restoreFromS3(file) {
    if (!file?.path) return
    try {
      await ElMessageBox.confirm(
        `将从对象存储下载「${file.name}」并覆盖当前配置（恢复前自动保留 .pre-import-* 副本）。确认继续？`,
        '从对象存储恢复',
        { type: 'warning', confirmButtonText: '确认恢复', cancelButtonText: '取消' },
      )
    } catch {
      return
    }
    restoringPath.value = file.path
    try {
      const res = (await App.RestoreAutoBackupFromS3(file.path)) || {}
      await refresh()
      if (res.warning) {
        ElMessage.warning(res.warning)
      } else if (res.needsUnlock) {
        ElMessage.success('已从对象存储恢复，请输入备份时的主密码解锁')
      } else {
        ElMessage.success(res.preImportBackup ? `已恢复；原配置：${res.preImportBackup}` : '已从对象存储恢复')
      }
    } catch (e) {
      ElMessage.error(friendlyError(e, '恢复失败'))
    } finally {
      restoringPath.value = ''
    }
  }

  /** 立即执行一次自动备份 */
  async function runAutoNow() {
    const label = sanitizeBackupLabel(form.backupLabel)
    if (!label) {
      ElMessage.warning('请先填写备份标识')
      return
    }
    form.backupLabel = label
    autoRunning.value = true
    try {
      const ok = await saveSettings()
      if (!ok) return
      const path = await App.RunAutoBackupNow()
      if (path) ElMessage.success(`已完成：${path}`)
      await refresh()
    } catch (e) {
      ElMessage.error(friendlyError(e, '自动备份失败'))
    } finally {
      autoRunning.value = false
    }
  }

  /** 跳去 S3 登记 */
  function goS3() {
    if (onNavigate) onNavigate({ view: 's3' })
  }

  return {
    status,
    form,
    s3List,
    autoFiles,
    autoRunning,
    importing,
    restoringPath,
    exportDlg,
    includeAudit,
    exporting,
    lastBackupText,
    exportNamePreview,
    s3OptionLabel,
    refresh,
    saveSettings,
    onToggleAuto,
    pickDir,
    openExportDlg,
    confirmExport,
    importBackup,
    restoreFromS3,
    runAutoNow,
    goS3,
  }
}
