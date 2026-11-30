<template>
  <div class="view-page">
    <header class="page-head">
      <h2 class="hub-main-title">设置</h2>
      <p class="page-desc">外观与本机偏好 · 远程审核 / 备份在侧栏</p>
      <nav class="settings-jump" aria-label="设置分组">
        <button
          v-for="j in settingsJump"
          :key="j.id"
          type="button"
          class="settings-jump-chip"
          @click="scrollToSection(j.id)"
        >{{ j.label }}</button>
      </nav>
    </header>
    <div class="page-scroll" ref="scrollRef">
      <section id="settings-appearance" class="settings-block">
        <h3 class="section-title">外观</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">外观模式</span>
              <div class="setting-control">
                <el-select v-model="form.mode" size="small" style="width:200px" @change="persist">
                  <el-option label="浅色" value="light" />
                  <el-option label="深色" value="dark" />
                  <el-option label="跟随系统" value="system" />
                </el-select>
              </div>
            </div>
            <p class="setting-desc">切换浅色、深色，或跟随操作系统外观。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">强调色</span>
              <div class="setting-control accents">
                <button
                  v-for="a in accents"
                  :key="a.id"
                  type="button"
                  class="accent-swatch"
                  :class="{ active: form.uiAccent === a.id }"
                  :style="{ background: isDark ? a.dark.accent : a.light.accent }"
                  :title="a.label"
                  @click="pickAccent(a.id)"
                />
              </div>
            </div>
            <p class="setting-desc">用于按钮、链接与高亮的主题色，可选预设主题色。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">界面字体</span>
              <div class="setting-control">
                <el-select v-model="form.uiFontFamily" size="small" style="width:200px" @change="persist">
                  <el-option v-for="f in fonts" :key="f.id" :label="f.label" :value="f.id" />
                </el-select>
              </div>
            </div>
            <p class="setting-desc">设置页与列表等界面文字的字体族。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">界面字号</span>
              <div class="setting-control">
                <el-input-number v-model="form.uiFontSize" :min="12" :max="20" size="small" controls-position="right" @change="persist" />
              </div>
            </div>
            <p class="setting-desc">界面正文字号，范围 12–20。</p>
          </div>
        </div>
      </section>

      <section id="settings-vault" class="settings-block">
        <h3 class="section-title">凭据库安全</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">当前状态</span>
              <div class="setting-control vault-actions">
                <el-button v-if="vault.unlocked && vault.mode === 'master'" size="small" @click="lockVault">锁定</el-button>
                <el-button v-if="!vault.unlocked" type="primary" size="small" @click="unlockVault">解锁</el-button>
                <el-button v-if="vault.unlocked && vault.mode === 'basic'" size="small" @click="enableMaster">启用主密码</el-button>
                <el-button v-if="vault.unlocked && vault.mode === 'master'" size="small" type="danger" plain @click="disableMaster">关闭主密码</el-button>
              </div>
            </div>
            <p class="setting-desc">
              {{ vault.unlocked ? '已解锁' : '已锁定' }}
              · {{ vault.mode === 'master' ? '主密码模式' : '基础模式' }}
              · 密钥存储：{{ keyringBackendLabel }}
            </p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">空闲自动锁定</span>
              <div class="setting-control idle-lock">
                <el-input-number
                  v-model="idleMinutes"
                  :min="0"
                  :max="1440"
                  size="small"
                  controls-position="right"
                  :disabled="vault.mode !== 'master'"
                  @change="saveIdleLock"
                />
                <span class="unit">分钟</span>
              </div>
            </div>
            <p class="setting-desc">主密码模式下，空闲达到设定分钟后自动锁定；设为 0 表示关闭。</p>
          </div>
          <div v-if="vault.unlocked && vault.mode === 'master'" class="setting-item">
            <div class="setting-head">
              <span class="setting-label">修改主密码</span>
              <div class="setting-control">
                <el-button size="small" type="primary" plain @click="changeMaster">修改</el-button>
              </div>
            </div>
            <p class="setting-desc">更换主密码后仍使用同一数据密钥（DEK），无需重加密全部凭据。</p>
          </div>
        </div>
      </section>

      <section id="settings-startup" class="settings-block">
        <h3 class="section-title">启动</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">开机自启</span>
              <div class="setting-control">
                <el-switch
                  v-model="autoStart.enabled"
                  size="small"
                  :loading="autoStartSaving"
                  :disabled="!autoStart.supported"
                  active-text="登录后自动打开"
                  @change="saveAutoStart"
                />
              </div>
            </div>
            <p class="setting-desc">{{ autoStartDesc }}</p>
            <el-button
              v-if="autoStart.needsApproval"
              link
              type="primary"
              size="small"
              class="setting-action"
              @click="openAutoStartSettings"
            >
              打开系统登录项设置
            </el-button>
          </div>
        </div>
      </section>

      <section id="settings-window" class="settings-block">
        <h3 class="section-title">窗口</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">点击关闭按钮</span>
              <div class="setting-control">
                <el-select v-model="appSettings.closeAction" size="small" style="width:200px" @change="saveAppSettings">
                  <el-option label="最小化窗口" value="minimize" />
                  <el-option label="退出应用" value="quit" />
                </el-select>
              </div>
            </div>
            <p class="setting-desc">仅影响窗口标题栏的关闭按钮。菜单「退出」与退出快捷键始终退出应用（会先二次确认）。</p>
          </div>
        </div>
      </section>

      <section id="settings-update" class="settings-block">
        <h3 class="section-title">应用升级</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">当前版本 {{ appVersion }}</span>
              <div class="setting-control">
                <el-button size="small" :loading="checking" :disabled="downloading || installing" @click="checkUpdate">
                  检查更新
                </el-button>
              </div>
            </div>
            <p class="setting-desc">检查新版本并下载安装包覆盖更新；配置与凭据目录 ~/.t-nexus 不会被删除。</p>
            <div class="update-auto-check">
              <el-switch v-model="updateSettings.autoCheck" size="small" active-text="启动时自动检查新版本" @change="saveAutoCheck" />
            </div>
            <div class="update-source-row">
              <span class="update-source-label">下载源</span>
              <el-select
                v-model="selectedDownloadSource"
                size="small"
                class="update-source-select"
                :disabled="downloading || installing"
                placeholder="下载源"
                @change="saveDownloadPrefs"
              >
                <el-option v-for="src in downloadSources" :key="src.label" :label="src.label" :value="src.label" />
              </el-select>
            </div>
            <div class="update-source-row">
              <span class="update-source-label">自定义代理</span>
              <el-input
                v-model="customProxyBase"
                size="small"
                class="update-proxy-input"
                clearable
                placeholder="https://mirror.example.com"
                :disabled="downloading || installing"
                @change="saveDownloadPrefs"
              />
            </div>
            <p class="setting-desc update-proxy-hint">可选。填写后会出现「自定义」下载源，按「代理前缀 + 资源地址」拼装下载链接。</p>

            <div v-if="downloading" class="update-panel">
              <div class="update-line">
                <span>{{ progressText }}</span>
                <el-button link size="small" @click="cancelDownload">取消</el-button>
              </div>
              <el-progress :percentage="progress.percent || 0" :stroke-width="6" :show-text="false" />
            </div>

            <div v-else-if="progress.stage === 'ready'" class="update-panel">
              <div class="update-line">
                <span>安装包已下载完成，安装时应用会退出并自动重启。</span>
                <div class="update-actions">
                  <el-button size="small" type="primary" :loading="installing" @click="installDownloaded">立即安装并重启</el-button>
                </div>
              </div>
            </div>

            <div v-else-if="checkResult && checkResult.hasUpdate && !checkResult.skipped" class="update-panel">
              <div class="update-line">
                <span class="update-version">发现新版本 v{{ checkResult.latestVersion }}</span>
                <span v-if="assetMetaText" class="update-muted">{{ assetMetaText }}</span>
                <div class="update-actions">
                  <el-button size="small" type="primary" @click="startDownload">下载并安装</el-button>
                  <el-button link size="small" @click="skipVersion(checkResult.latestVersion)">跳过此版本</el-button>
                </div>
              </div>
              <p v-if="checkResult.notes" class="update-notes">{{ checkResult.notes }}</p>
            </div>

            <div v-else-if="checkResult && checkResult.ok && checkResult.skipped" class="update-panel">
              <div class="update-line">
                <span class="update-muted">v{{ checkResult.latestVersion }} 已被跳过</span>
                <div class="update-actions">
                  <el-button link size="small" @click="clearSkip">仍然更新</el-button>
                </div>
              </div>
            </div>

            <div v-else-if="checkResult && checkResult.ok" class="update-panel">
              <span class="update-muted">已是最新版本{{ checkedAtText }}</span>
            </div>

            <div v-else-if="checkError" class="update-panel">
              <span class="update-muted">检查失败：{{ checkError }}</span>
            </div>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>


<script setup>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { useTheme } from '../composables/useTheme'
import { UI_ACCENTS, UI_FONTS } from '../utils/themePresets'
import * as App from '@/api/app'
import { EventsOn } from '../../wailsjs/runtime/runtime'

const props = defineProps({ active: { type: Boolean, default: false } })
const { isDark, loadTheme, saveTheme, themeMode, uiAccent, uiFontFamily, uiFontSize } = useTheme()
const accents = UI_ACCENTS
const fonts = UI_FONTS

const scrollRef = ref(null)
const settingsJump = [
  { id: 'settings-appearance', label: '外观' },
  { id: 'settings-vault', label: '凭据库' },
  { id: 'settings-startup', label: '启动' },
  { id: 'settings-window', label: '窗口' },
  { id: 'settings-update', label: '升级' },
]

function scrollToSection(id) {
  nextTick(() => {
    const root = scrollRef.value
    const el = root?.querySelector?.(`#${id}`) || document.getElementById(id)
    el?.scrollIntoView?.({ behavior: 'smooth', block: 'start' })
  })
}

const form = reactive({
  mode: 'light',
  uiAccent: 'blue',
  uiFontFamily: 'system',
  uiFontSize: 14,
})

const vault = ref({ unlocked: true, mode: 'basic', keyringBackend: '', idleLockMinutes: 0 })
// 后端 keyringBackend 存的是原始标识（keyring / file），直接展示会让人误以为是模式
const keyringBackendLabel = computed(() => {
  const b = String(vault.value?.keyringBackend || '')
  if (b === 'keyring') return '系统钥匙串'
  if (b === 'file') return '本地加密文件'
  return '—'
})
const idleMinutes = ref(0)
const appVersion = ref('v0.0.0')
const appSettings = reactive({ closeAction: 'minimize' })
const autoStart = reactive({ supported: true, enabled: false, needsApproval: false, target: '', location: '', hint: '' })
const autoStartSaving = ref(false)
const autoStartDesc = computed(() => {
  if (!autoStart.supported) return autoStart.hint || '当前系统暂不支持开机自启。'
  if (autoStart.needsApproval) return autoStart.hint || '已提交给系统，需在「系统设置 → 通用 → 登录项与扩展」中允许。'
  if (autoStart.hint) return autoStart.hint
  if (autoStart.enabled) return '已登记为系统登录项，下次登录会自动打开 T-Nexus；在「系统设置 → 通用 → 登录项与扩展」里也能看到它。'
  return '登录系统后自动打开 T-Nexus。定时调度依赖应用进程，开启后不会因为忘了打开应用而错过夜间任务；点关闭按钮最小化不影响后台运行。'
})

// ---------- 在线升级 ----------
const checking = ref(false)
const checkResult = ref(null)
const checkError = ref('')
const downloading = ref(false)
const installing = ref(false)
const updateSettings = reactive({ autoCheck: true, skippedVersion: '', preferredDownloadSource: 'GitHub', customProxyBase: '' })
const selectedDownloadSource = ref('GitHub')
const customProxyBase = ref('')
const DEFAULT_DOWNLOAD_SOURCES = [
  { label: 'GitHub' },
  { label: 'ghfast.top' },
  { label: 'ghproxy.net' },
  { label: 'gitclone.com' },
  { label: 'githubproxy.cc' },
  { label: 'github.abskoop.workers.dev' },
]
const progress = reactive({ stage: '', received: 0, total: 0, percent: 0, message: '', filePath: '' })
let offUpdateProgress = null
let offUpdateAvailable = null

const downloadSources = computed(() => {
  const list = checkResult.value?.downloadSources
  const base = Array.isArray(list) && list.length
    ? list.map((s) => ({ label: String(s?.label || '').trim() })).filter((s) => s.label)
    : DEFAULT_DOWNLOAD_SOURCES.map((s) => ({ ...s }))
  const custom = String(customProxyBase.value || '').trim()
  if (custom && !base.some((s) => s.label === '自定义')) {
    base.push({ label: '自定义' })
  }
  return base
})

const progressText = computed(() => {
  const mb = (n) => (Number(n || 0) / 1024 / 1024).toFixed(1)
  if (progress.stage === 'verify') return '正在校验安装包…'
  if (progress.total > 0) return `正在下载 ${mb(progress.received)} / ${mb(progress.total)} MB`
  return `正在下载 ${mb(progress.received)} MB`
})

const checkedAtText = computed(() => {
  const t = checkResult.value?.checkedAt
  if (!t) return ''
  const d = new Date(t)
  if (Number.isNaN(d.getTime())) return ''
  return `（${d.toLocaleString()} 检查）`
})

// 安装包大小与发布日期，帮助判断这次升级值不值得立刻做
const assetMetaText = computed(() => {
  const parts = []
  const size = Number(checkResult.value?.asset?.size || 0)
  if (size > 0) parts.push(`${(size / 1024 / 1024).toFixed(1)} MB`)
  const pub = checkResult.value?.pubDate
  if (pub) {
    const d = new Date(pub)
    parts.push(Number.isNaN(d.getTime()) ? pub : d.toLocaleDateString())
  }
  return parts.join(' · ')
})

async function refreshUpdateSettings() {
  try {
    const s = await App.GetUpdateSettings()
    updateSettings.autoCheck = s?.autoCheck !== false
    updateSettings.skippedVersion = s?.skippedVersion || ''
    updateSettings.preferredDownloadSource = s?.preferredDownloadSource || 'GitHub'
    updateSettings.customProxyBase = s?.customProxyBase || ''
    selectedDownloadSource.value = updateSettings.preferredDownloadSource
    customProxyBase.value = updateSettings.customProxyBase
  } catch {
    // 读不到就用默认值，不打断页面
  }
}

async function saveAutoCheck() {
  try {
    await App.SetUpdateAutoCheck(!!updateSettings.autoCheck)
    ElMessage.success(updateSettings.autoCheck ? '已开启启动时自动检查' : '已关闭启动时自动检查')
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  }
}

async function saveDownloadPrefs() {
  try {
    await App.SetUpdateDownloadPrefs(selectedDownloadSource.value || 'GitHub', customProxyBase.value || '')
    updateSettings.preferredDownloadSource = selectedDownloadSource.value || 'GitHub'
    updateSettings.customProxyBase = String(customProxyBase.value || '').trim().replace(/\/+$/, '')
    customProxyBase.value = updateSettings.customProxyBase
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存下载源失败'))
  }
}

async function checkUpdate() {
  if (checking.value || downloading.value) return
  checking.value = true
  checkError.value = ''
  try {
    const res = await App.CheckAppUpdate(true)
    checkResult.value = res
    if (!res?.ok) {
      checkError.value = friendlyError(res?.error, '检查更新失败')
    } else {
      const labels = downloadSources.value.map((s) => s.label)
      if (!labels.includes(selectedDownloadSource.value) && labels.length) {
        selectedDownloadSource.value = labels[0]
      }
    }
  } catch (e) {
    checkError.value = friendlyError(e, '检查更新失败')
  } finally {
    checking.value = false
  }
}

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

async function cancelDownload() {
  try {
    await App.CancelUpdateDownload()
  } catch {
    // 取消失败不额外提示，等事件回写状态
  }
}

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
    if (res?.success) {
      ElMessage.success(res.message || '正在安装并重启…')
    } else {
      ElMessage.error(friendlyError(res?.message, '安装失败'))
    }
  } catch (e) {
    ElMessage.error(friendlyError(e, '安装失败'))
  } finally {
    installing.value = false
  }
}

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

async function clearSkip() {
  try {
    await App.ClearSkippedUpdateVersion()
    updateSettings.skippedVersion = ''
    if (checkResult.value) checkResult.value = { ...checkResult.value, skipped: false }
  } catch (e) {
    ElMessage.error(friendlyError(e, '操作失败'))
  }
}

// 下载进度 / 后台自动检查结果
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

onUnmounted(() => {
  if (typeof offUpdateProgress === 'function') offUpdateProgress()
  if (typeof offUpdateAvailable === 'function') offUpdateAvailable()
})

function syncFromComposable() {
  form.mode = themeMode.value
  form.uiAccent = uiAccent.value
  form.uiFontFamily = uiFontFamily.value
  form.uiFontSize = uiFontSize.value
}

async function refreshVault() {
  vault.value = (await App.GetVaultStatus()) || vault.value
  idleMinutes.value = vault.value.idleLockMinutes || 0
}

async function persist() {
  await saveTheme({
    mode: form.mode,
    uiAccent: form.uiAccent,
    uiFontFamily: form.uiFontFamily,
    uiFontSize: form.uiFontSize,
  })
  ElMessage.success('外观已保存')
}

function pickAccent(id) {
  form.uiAccent = id
  persist()
}

async function unlockVault() {
  const { value } = await ElMessageBox.prompt('请输入主密码', '解锁凭据库', {
    inputType: 'password',
    confirmButtonText: '解锁',
  })
  await App.UnlockVault(value || '')
  await refreshVault()
  ElMessage.success('已解锁')
}

async function lockVault() {
  await App.LockVault()
  await refreshVault()
  ElMessage.success('已锁定')
}

async function enableMaster() {
  const { value: p1 } = await ElMessageBox.prompt('设置主密码', '启用主密码', { inputType: 'password' })
  const { value: p2 } = await ElMessageBox.prompt('再次确认主密码', '启用主密码', { inputType: 'password' })
  await App.SetVaultMasterPassword(p1 || '', p2 || '')
  await refreshVault()
  ElMessage.success('已启用主密码')
}

async function disableMaster() {
  const { value } = await ElMessageBox.prompt('请输入主密码以关闭', '关闭主密码', { inputType: 'password' })
  await App.DisableVaultMasterPassword(value || '')
  await refreshVault()
  ElMessage.success('已关闭主密码')
}

async function changeMaster() {
  try {
    const { value: oldPass } = await ElMessageBox.prompt('当前主密码', '修改主密码', { inputType: 'password' })
    const { value: newPass } = await ElMessageBox.prompt('新主密码', '修改主密码', { inputType: 'password' })
    const { value: confirm } = await ElMessageBox.prompt('确认新主密码', '修改主密码', { inputType: 'password' })
    await App.ChangeVaultMasterPassword(oldPass || '', newPass || '', confirm || '')
    await refreshVault()
    ElMessage.success('主密码已修改')
  } catch (e) {
    if (e !== 'cancel') ElMessage.error(friendlyError(e))
  }
}

async function saveIdleLock(v) {
  await App.SetVaultIdleLockMinutes(Number(v) || 0)
  await refreshVault()
  ElMessage.success('空闲锁定已更新')
}

async function refreshVersion() {
  try {
    appVersion.value = (await App.GetAppVersion()) || 'v0.0.0'
  } catch {
    appVersion.value = 'v0.0.0'
  }
}

async function refreshAppSettings() {
  try {
    const s = await App.GetAppSettings()
    appSettings.closeAction = s?.closeAction === 'quit' ? 'quit' : 'minimize'
  } catch {
    appSettings.closeAction = 'minimize'
  }
}

async function saveAppSettings() {
  try {
    await App.SaveAppSettings({
      closeAction: appSettings.closeAction === 'quit' ? 'quit' : 'minimize',
    })
    ElMessage.success('窗口设置已保存')
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  }
}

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

async function openAutoStartSettings() {
  try {
    await App.OpenAutoStartSettings()
  } catch (e) {
    ElMessage.error(friendlyError(e, '打开系统设置失败'))
  }
}

async function saveAutoStart(value) {
  autoStartSaving.value = true
  try {
    await App.SetAutoStart(!!value)
    await refreshAutoStart()
    if (autoStart.needsApproval) {
      ElMessage.warning('已提交给系统，请在「登录项与扩展」中允许后生效')
    } else if (value && autoStart.enabled) {
      ElMessage.success('已登记为系统登录项')
    } else if (!value && !autoStart.enabled) {
      ElMessage.success('已关闭开机自启')
    } else {
      ElMessage.warning('系统还没有把这个应用标记为登录项，请稍后刷新再试')
    }
  } catch (e) {
    ElMessage.error(friendlyError(e, '设置失败'))
    await refreshAutoStart()
  } finally {
    autoStartSaving.value = false
  }
}

// 桌面壳偶发：从 display:none 切回可见后不重绘，读一次布局强制刷新
function kickPaint() {
  nextTick(() => {
    const el = scrollRef.value
    if (el) void el.offsetHeight
  })
}

watch(() => props.active, async (v) => {
  if (!v) return
  kickPaint()
  await loadTheme()
  syncFromComposable()
  await refreshVault()
  await refreshVersion()
  await refreshAppSettings()
  await refreshAutoStart()
  await refreshUpdateSettings()
  await restoreDownloadState()
  kickPaint()
}, { immediate: true })

onMounted(async () => {
  kickPaint()
  await loadTheme()
  syncFromComposable()
  await refreshVault()
  await refreshVersion()
  await refreshAppSettings()
  await refreshAutoStart()
  await refreshUpdateSettings()
  await restoreDownloadState()
  offUpdateProgress = EventsOn('update:progress', onUpdateProgress)
  offUpdateAvailable = EventsOn('update:available', (res) => {
    if (!res?.hasUpdate) return
    checkResult.value = res
  })
  kickPaint()
})
</script>

<style scoped>
.view-page {
  height: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: transparent;
  color: var(--app-text);
}
.page-scroll {
  flex: 1;
  overflow: auto;
  padding: var(--app-space-panel-body);
  display: flex;
  flex-direction: column;
  gap: 22px;
}
.settings-jump {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
}
.settings-jump-chip {
  height: 26px;
  padding: 0 10px;
  border-radius: var(--r-full);
  border: 1px solid var(--hairline);
  background: var(--surface-2);
  color: var(--fg-2);
  font-size: 12px;
  font-weight: 550;
  cursor: pointer;
  transition: border-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out), background var(--dur-fast) var(--ease-out);
}
.settings-jump-chip:hover {
  border-color: color-mix(in oklch, var(--accent) 40%, var(--hairline));
  color: var(--accent);
  background: color-mix(in oklch, var(--accent) 10%, transparent);
}
.settings-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: 100%;
}
.section-title {
  margin: 0;
  padding: 0 2px;
  font-size: 16px;
  font-weight: 650;
  letter-spacing: 0.01em;
  color: var(--app-text);
}
.setting-item {
  padding: 14px 0;
  border-bottom: 1px solid var(--app-border);
}
.setting-item:last-child { border-bottom: none; }
.setting-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
}
.setting-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text);
  min-width: 0;
}
.setting-desc {
  margin: 8px 0 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--app-text-muted);
  max-width: 72%;
}
.setting-action {
  margin-top: 4px;
  padding: 0;
}
.setting-control {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
}
.accents {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  max-width: 280px;
  justify-content: flex-end;
}
.accent-swatch {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 2px solid transparent;
  cursor: pointer;
  padding: 0;
}
.accent-swatch.active {
  outline: 2px solid var(--app-accent-color);
  outline-offset: 1px;
}
.vault-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  justify-content: flex-end;
}
.idle-lock { gap: 8px; }
.unit { font-size: 12px; color: var(--app-text-muted); }
.update-panel {
  margin-top: 10px;
  padding: 10px 12px;
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-panel);
  background: var(--app-bg);
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.update-line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 12px;
  color: var(--app-text);
}
.update-version { font-weight: 600; color: var(--app-accent-color); }
.update-muted { font-size: 12px; color: var(--app-text-muted); }
.update-forced-hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--el-color-danger);
}
.update-notes {
  margin: 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--app-text-muted);
  white-space: pre-wrap;
  max-height: 120px;
  overflow: auto;
}
.update-actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
.update-auto-check { margin-top: 10px; }
.update-source-row {
  margin-top: 10px;
  display: flex;
  align-items: center;
  gap: 10px;
}
.update-source-label {
  flex: 0 0 72px;
  font-size: 12px;
  color: var(--app-text-muted);
}
.update-source-select { width: 220px; }
.update-proxy-input { flex: 1; max-width: 360px; }
.update-proxy-hint { margin-top: 6px; max-width: 100%; }
</style>
