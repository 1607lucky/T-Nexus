import { computed, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { assetMetaText, checkedAtText, downloadSources, progressText, updatePanel } from '../utils/settingsDigest'
import * as App from '@/api/app'

const DEFAULT_SOURCE = 'GitHub'

/**
 * 应用升级：检查 / 下载 / 安装 / 跳过版本，以及进度事件回写。
 *
 * 面板显示哪一块不写在模板里，而是由纯函数 updatePanel 判定，
 * 这样「下载中覆盖待安装」这类优先级规则有单测兜底。
 *
 * @param {{onProgress?: Function, onAvailable?: Function}} hooks 事件订阅回调
 *        （订阅本身由页面在 mounted 时接、unmounted 时退，composable 只管状态）
 * @returns {object} 升级状态、派生文案与动作
 */
export function useUpdateSettings() {
  const checking = ref(false)
  const checkResult = ref(null)
  const checkError = ref('')
  const downloading = ref(false)
  const installing = ref(false)
  const updateSettings = reactive({
    autoCheck: true,
    skippedVersion: '',
    preferredDownloadSource: DEFAULT_SOURCE,
    customProxyBase: '',
  })
  const selectedDownloadSource = ref(DEFAULT_SOURCE)
  const customProxyBase = ref('')
  const progress = reactive({ stage: '', received: 0, total: 0, percent: 0, message: '', filePath: '' })

  const sources = computed(() => downloadSources(checkResult.value?.downloadSources, customProxyBase.value))
  const progressLabel = computed(() => progressText(progress))
  const checkedAtLabel = computed(() => checkedAtText(checkResult.value?.checkedAt))
  const assetMeta = computed(() => assetMetaText(checkResult.value?.asset))
  const panel = computed(() =>
    updatePanel({
      downloading: downloading.value,
      progress,
      result: checkResult.value,
      error: checkError.value,
    }),
  )

  /** 读取升级偏好（自动检查 / 跳过版本 / 下载源） */
  async function refreshUpdateSettings() {
    try {
      const s = await App.GetUpdateSettings()
      updateSettings.autoCheck = s?.autoCheck !== false
      updateSettings.skippedVersion = s?.skippedVersion || ''
      updateSettings.preferredDownloadSource = s?.preferredDownloadSource || DEFAULT_SOURCE
      updateSettings.customProxyBase = s?.customProxyBase || ''
      selectedDownloadSource.value = updateSettings.preferredDownloadSource
      customProxyBase.value = updateSettings.customProxyBase
    } catch {
      // 读不到就用默认值，不打断页面
    }
  }

  /** 开关「启动时自动检查」 */
  async function saveAutoCheck() {
    try {
      await App.SetUpdateAutoCheck(!!updateSettings.autoCheck)
      ElMessage.success(updateSettings.autoCheck ? '已开启启动时自动检查' : '已关闭启动时自动检查')
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    }
  }

  /** 保存下载源与自定义代理（代理去掉尾部斜杠，避免拼出双斜杠） */
  async function saveDownloadPrefs() {
    try {
      await App.SetUpdateDownloadPrefs(selectedDownloadSource.value || DEFAULT_SOURCE, customProxyBase.value || '')
      updateSettings.preferredDownloadSource = selectedDownloadSource.value || DEFAULT_SOURCE
      updateSettings.customProxyBase = String(customProxyBase.value || '').trim().replace(/\/+$/, '')
      customProxyBase.value = updateSettings.customProxyBase
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存下载源失败'))
    }
  }

  /** 检查更新 */
  async function checkUpdate() {
    if (checking.value || downloading.value) return
    checking.value = true
    checkError.value = ''
    try {
      const res = await App.CheckAppUpdate(true)
      checkResult.value = res
      if (!res?.ok) {
        checkError.value = friendlyError(res?.error, '检查更新失败')
        return
      }
      const labels = sources.value.map((s) => s.label)
      if (labels.length && !labels.includes(selectedDownloadSource.value)) {
        selectedDownloadSource.value = labels[0]
      }
    } catch (e) {
      checkError.value = friendlyError(e, '检查更新失败')
    } finally {
      checking.value = false
    }
  }

  /** 开始下载（先落盘下载源，保证后端用同一份偏好） */
  async function startDownload() {
    if (downloading.value) return
    downloading.value = true
    progress.stage = 'download'
    progress.received = 0
    progress.total = Number(checkResult.value?.asset?.size || 0)
    progress.percent = 0
    try {
      await saveDownloadPrefs()
      await App.StartUpdateDownload(selectedDownloadSource.value || '')
    } catch (e) {
      downloading.value = false
      progress.stage = ''
      ElMessage.error(friendlyError(e, '开始下载失败'))
    }
  }

  /** 取消下载 */
  async function cancelDownload() {
    try {
      await App.CancelUpdateDownload()
    } catch {
      // 取消失败不额外提示，等事件回写状态
    }
  }

  /** 安装已下载的包并重启（二次确认后执行） */
  async function installDownloaded() {
    try {
      await ElMessageBox.confirm(
        '将用已下载的安装包覆盖当前应用程序。安装过程中应用会退出并自动重启，配置目录 ~/.t-nexus 不受影响。',
        '安装新版本',
        { type: 'warning', confirmButtonText: '安装并重启', cancelButtonText: '取消' },
      )
    } catch {
      return
    }
    installing.value = true
    try {
      const res = await App.InstallDownloadedUpdate()
      if (res?.success) ElMessage.success(res.message || '正在安装并重启…')
      else ElMessage.error(friendlyError(res?.message, '安装失败'))
    } catch (e) {
      ElMessage.error(friendlyError(e, '安装失败'))
    } finally {
      installing.value = false
    }
  }

  /**
   * 跳过某个版本
   * @param {string} version 版本号
   */
  async function skipVersion(version) {
    try {
      await App.SkipUpdateVersion(version || '')
      if (checkResult.value) checkResult.value = { ...checkResult.value, skipped: true }
      updateSettings.skippedVersion = version || ''
      ElMessage.success('已跳过该版本')
    } catch (e) {
      ElMessage.error(friendlyError(e, '操作失败'))
    }
  }

  /** 取消跳过，允许再次提示该版本 */
  async function clearSkip() {
    try {
      await App.ClearSkippedUpdateVersion()
      updateSettings.skippedVersion = ''
      if (checkResult.value) checkResult.value = { ...checkResult.value, skipped: false }
    } catch (e) {
      ElMessage.error(friendlyError(e, '操作失败'))
    }
  }

  /**
   * 下载进度事件回调（由页面订阅 update:progress 后转发）
   * @param {object} p 进度事件载荷
   */
  function onUpdateProgress(p) {
    if (!p) return
    progress.stage = p.stage || ''
    progress.received = Number(p.received || 0)
    progress.total = Number(p.total || 0)
    progress.percent = Number(p.percent || 0)
    progress.message = p.message || ''
    progress.filePath = p.filePath || ''
    if (p.stage === 'download' || p.stage === 'verify') {
      downloading.value = true
      return
    }
    downloading.value = false
    if (p.stage === 'error') {
      progress.stage = ''
      ElMessage.error(friendlyError(p.message, '下载失败'))
    } else if (p.stage === 'cancelled') {
      progress.stage = ''
    }
  }

  /**
   * 后台自动检查发现新版本时的事件回调
   * @param {object} res 检查结果
   */
  function onUpdateAvailable(res) {
    if (!res?.hasUpdate) return
    checkResult.value = res
  }

  /** 页面重新可见时恢复进行中的下载进度 */
  async function restoreDownloadState() {
    try {
      const st = await App.GetUpdateDownloadState()
      if (!st || !st.stage) return
      progress.stage = st.stage
      progress.received = Number(st.received || 0)
      progress.total = Number(st.total || 0)
      progress.percent = Number(st.percent || 0)
      progress.filePath = st.filePath || ''
      downloading.value = st.stage === 'download' || st.stage === 'verify'
    } catch {
      // 忽略：恢复失败就当没有进行中的下载
    }
  }

  return {
    checking,
    checkResult,
    checkError,
    downloading,
    installing,
    updateSettings,
    selectedDownloadSource,
    customProxyBase,
    progress,
    sources,
    progressLabel,
    checkedAtLabel,
    assetMeta,
    panel,
    refreshUpdateSettings,
    saveAutoCheck,
    saveDownloadPrefs,
    checkUpdate,
    startDownload,
    cancelDownload,
    installDownloaded,
    skipVersion,
    clearSkip,
    onUpdateProgress,
    onUpdateAvailable,
    restoreDownloadState,
  }
}
