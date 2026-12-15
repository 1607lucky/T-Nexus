<template>
  <div class="view-page settings-page">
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
    <div ref="scrollRef" class="page-scroll">
      <SettingsAppearanceSection
        :form="appearance.form"
        :is-dark="appearance.isDark.value"
        @update="appearance.applyPatch"
        @pick-accent="appearance.pickAccent"
      />

      <SettingsVaultSection
        :vault="vaultSettings.vault.value"
        :idle-minutes="vaultSettings.idleMinutes.value"
        :summary="vaultSettings.summary.value"
        @lock="vaultSettings.lockVault"
        @unlock="vaultSettings.unlockVault"
        @enable-master="vaultSettings.enableMaster"
        @disable-master="vaultSettings.disableMaster"
        @change-master="vaultSettings.changeMaster"
        @save-idle="vaultSettings.saveIdleLock"
      />

      <SettingsStartupSection
        :auto-start="machine.autoStart"
        :saving="machine.autoStartSaving.value"
        @change="machine.saveAutoStart"
        @open-settings="machine.openAutoStartSettings"
      />

      <SettingsWindowSection
        :close-action="machine.appSettings.closeAction"
        @change="onCloseActionChange"
        @quit="emit('request-quit')"
      />

      <SettingSection id="settings-update" title="应用升级">
        <SettingsUpdateSection
          :app-version="machine.appVersion.value"
          :checking="update.checking.value"
          :installing="update.installing.value"
          :busy="update.downloading.value || update.installing.value"
          :panel="update.panel.value"
          :result="update.checkResult.value || {}"
          :error="update.checkError.value"
          :settings="update.updateSettings"
          :sources="update.sources.value"
          :selected-source="update.selectedDownloadSource.value"
          :custom-proxy="update.customProxyBase.value"
          :progress="update.progress"
          :progress-label="update.progressLabel.value"
          :checked-at-label="update.checkedAtLabel.value"
          :asset-meta="update.assetMeta.value"
          @check="update.checkUpdate"
          @toggle-auto-check="update.saveAutoCheck"
          @change-source="onSourceChange"
          @input-custom-proxy="(v) => (update.customProxyBase.value = v)"
          @save-prefs="update.saveDownloadPrefs"
          @cancel="update.cancelDownload"
          @install="update.installDownloaded"
          @download="update.startDownload"
          @skip="update.skipVersion"
          @clear-skip="update.clearSkip"
        />
      </SettingSection>
    </div>
  </div>
</template>

<script setup>
import { nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { kickPaint } from '../utils/pagePaint'
import { useAppearanceSettings } from '../composables/useAppearanceSettings'
import { useVaultSettings } from '../composables/useVaultSettings'
import { useUpdateSettings } from '../composables/useUpdateSettings'
import { useMachineSettings } from '../composables/useMachineSettings'
import SettingsAppearanceSection from '../components/settings/SettingsAppearanceSection.vue'
import SettingsVaultSection from '../components/settings/SettingsVaultSection.vue'
import SettingsStartupSection from '../components/settings/SettingsStartupSection.vue'
import SettingsWindowSection from '../components/settings/SettingsWindowSection.vue'
import SettingsUpdateSection from '../components/settings/SettingsUpdateSection.vue'
import SettingSection from '../components/settings/SettingSection.vue'

// 设置页只做装配：
// 外观 / 凭据库 / 窗口与自启 / 升级 各自一个 composable 管状态，一个组件管排版。
// 页面剩下的只有「页头分组跳转」和「切页时统一刷新」两件事。
const props = defineProps({ active: { type: Boolean, default: false } })
const emit = defineEmits(['request-quit'])

const scrollRef = ref(null)
const settingsJump = [
  { id: 'settings-appearance', label: '外观' },
  { id: 'settings-vault', label: '凭据库' },
  { id: 'settings-startup', label: '启动' },
  { id: 'settings-window', label: '窗口' },
  { id: 'settings-update', label: '升级' },
]

const appearance = useAppearanceSettings()
const vaultSettings = useVaultSettings()
const machine = useMachineSettings()
const update = useUpdateSettings()

let offUpdateProgress = null
let offUpdateAvailable = null

/**
 * 跳转到某个设置分组
 * @param {string} id 分组锚点
 */
function scrollToSection(id) {
  nextTick(() => {
    const root = scrollRef.value
    const el = root?.querySelector?.(`#${id}`) || document.getElementById(id)
    el?.scrollIntoView?.({ behavior: 'smooth', block: 'start' })
  })
}

/**
 * 切换下载源：即选即存，避免用户改完没下载就丢
 * @param {string} v 下载源标签
 */
function onSourceChange(v) {
  update.selectedDownloadSource.value = v
  update.saveDownloadPrefs()
}

/**
 * 切换窗口关闭行为
 * @param {string} v 'minimize' | 'quit'
 */
function onCloseActionChange(v) {
  machine.appSettings.closeAction = v
  machine.saveAppSettings()
}

/** 一次性把本页需要的后端状态拉齐（切回本页与首次挂载共用） */
async function refreshAll() {
  await appearance.loadTheme()
  appearance.syncFromTheme()
  await Promise.all([
    vaultSettings.refreshVault(),
    machine.refreshVersion(),
    machine.refreshAppSettings(),
    machine.refreshAutoStart(),
    update.refreshUpdateSettings(),
    update.restoreDownloadState(),
  ])
}

watch(
  () => props.active,
  async (v) => {
    if (!v) return
    kickPaint(scrollRef)
    await refreshAll()
    kickPaint(scrollRef)
  },
  { immediate: true },
)

onMounted(async () => {
  kickPaint(scrollRef)
  await refreshAll()
  offUpdateProgress = EventsOn('update:progress', update.onUpdateProgress)
  offUpdateAvailable = EventsOn('update:available', update.onUpdateAvailable)
  kickPaint(scrollRef)
})

onUnmounted(() => {
  if (typeof offUpdateProgress === 'function') offUpdateProgress()
  if (typeof offUpdateAvailable === 'function') offUpdateAvailable()
})
</script>
