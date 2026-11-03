<template>
  <div class="app-container app" :class="{ dark: isDark }">
    <AppTopbar
      :online="mcpOnline"
      :http-url="mcpHttpUrl"
      @change-view="setView"
    />

    <div class="app-body">
      <AppSidebar
        :active-view="activeView"
        :pending-count="pendingCount"
        @change-view="setView"
      />

      <main class="view active page-anim">
        <OverviewView
          v-show="activeView === 'overview'"
          :active="activeView === 'overview'"
          ref="overviewRef"
          @navigate="onOverviewNavigate"
        />
        <McpAccessView v-show="activeView === 'mcp'" :active="activeView === 'mcp'" ref="mcpRef" />
        <ServersView v-show="activeView === 'servers'" :active="activeView === 'servers'" />
        <DatabasesView v-show="activeView === 'databases'" :active="activeView === 'databases'" />
        <S3View v-show="activeView === 's3'" :active="activeView === 's3'" />
        <VaultView v-show="activeView === 'vault'" :active="activeView === 'vault'" @goto-audit="onGotoAudit" />
        <SkillsView v-show="activeView === 'skills'" :active="activeView === 'skills'" />
        <PipelinesView v-show="activeView === 'pipelines'" :active="activeView === 'pipelines'" ref="pipelinesRef" />
        <ApprovalsView v-show="activeView === 'approvals'" :active="activeView === 'approvals'" ref="approvalsRef" @changed="onPending" />
        <AuditView v-show="activeView === 'audit'" :active="activeView === 'audit'" ref="auditRef" />
        <AppearanceView v-show="activeView === 'appearance'" :active="activeView === 'appearance'" />
      </main>
    </div>

    <VaultUnlockOverlay />
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import AppSidebar from './components/layout/AppSidebar.vue'
import AppTopbar from './components/layout/AppTopbar.vue'
import OverviewView from './views/OverviewView.vue'
import McpAccessView from './views/McpAccessView.vue'
import ServersView from './views/ServersView.vue'
import DatabasesView from './views/DatabasesView.vue'
import S3View from './views/S3View.vue'
import VaultView from './views/VaultView.vue'
import SkillsView from './views/SkillsView.vue'
import PipelinesView from './views/PipelinesView.vue'
import ApprovalsView from './views/ApprovalsView.vue'
import AuditView from './views/AuditView.vue'
import AppearanceView from './views/AppearanceView.vue'
import VaultUnlockOverlay from './components/VaultUnlockOverlay.vue'
import { useTheme } from './composables/useTheme'
import { EventsOn, WindowShow, WindowUnminimise } from '../wailsjs/runtime/runtime'
import { ElMessageBox, ElNotification } from 'element-plus'
import * as App from '../wailsjs/go/app/App'

const activeView = ref('overview')
const pendingCount = ref(0)
const mcpStatus = ref({})
const overviewRef = ref(null)
const mcpRef = ref(null)
const approvalsRef = ref(null)
const auditRef = ref(null)
const pipelinesRef = ref(null)
const { isDark, loadTheme, applyThemeSettings } = useTheme()

const mcpOnline = computed(() => !!mcpStatus.value?.online)
const mcpHttpUrl = computed(() => mcpStatus.value?.httpUrl || '')

let offTheme = null
let offQueued = null
let offQueuedCompat = null
let offResolved = null
let offStatus = null
let offConfirmQuit = null
let offUpdateAvailable = null
let offSessionStale = null
let statusTimer = 0
let quitConfirmOpen = false

function setView(id) {
  if (!id) return
  activeView.value = id
}

const onPending = (n) => { pendingCount.value = n }

const onGotoAudit = async (payload) => {
  activeView.value = 'audit'
  // 等审计页 active 钩子跑完再定位，避免被并发 load 冲掉展开态
  await new Promise((r) => setTimeout(r, 50))
  await auditRef.value?.focusEntry?.(payload || {})
}

// 概览卡片点击：切到对应页并定位到具体审批或运行
const onOverviewNavigate = async (target) => {
  if (!target?.view) return
  activeView.value = target.view
  if (target.view === 'pipelines') {
    // 子页的 active 钩子会先拉列表，等一拍再展开运行详情，避免互相覆盖
    await new Promise((r) => setTimeout(r, 50))
    await pipelinesRef.value?.openTarget?.(target)
  } else if (target.view === 'approvals' && target.approvalId) {
    await new Promise((r) => setTimeout(r, 50))
    approvalsRef.value?.focusApproval?.(target.approvalId)
  } else if (target.view === 'audit') {
    await new Promise((r) => setTimeout(r, 50))
    if (target.auditId) await auditRef.value?.focusEntry?.({ auditId: target.auditId, sensitiveId: target.sensitiveId })
  }
}

const refreshMcpStatus = async () => {
  try {
    mcpStatus.value = (await App.GetMCPStatus()) || {}
  } catch (_) {
    mcpStatus.value = {}
  }
}

const handleConfirmQuit = async () => {
  if (quitConfirmOpen) return
  quitConfirmOpen = true
  bringToFront()
  // 再前置一次，确保从程序坞退出时确认框可见
  setTimeout(() => bringToFront(), 50)
  try {
    await ElMessageBox.confirm('确定要退出 T-Nexus 吗？', '退出应用', {
      confirmButtonText: '退出',
      cancelButtonText: '取消',
      type: 'warning',
      appendTo: document.body,
    })
    await App.ConfirmQuit()
  } catch {
    /* 取消 */
  } finally {
    quitConfirmOpen = false
  }
}

const refreshPending = async () => {
  try {
    const list = await App.ListMCPApprovals()
    pendingCount.value = list?.length || 0
  } catch (_) {}
}

const bringToFront = () => {
  try {
    WindowUnminimise()
    WindowShow()
  } catch (_) {}
}

const onApprovalQueued = () => {
  activeView.value = 'approvals'
  bringToFront()
  refreshPending()
  approvalsRef.value?.load?.()
}

const onApprovalResolved = () => {
  refreshPending()
  approvalsRef.value?.load?.()
}

// 后台检查到新版本时，无论用户在哪个页面都能看到提示
const onUpdateAvailable = (res) => {
  if (!res?.hasUpdate || res?.skipped) return
  const forced = !!res?.forced
  ElNotification({
    title: forced ? `需要升级到 v${res.latestVersion}` : `发现新版本 v${res.latestVersion}`,
    message: forced ? '当前版本必须升级后才能继续使用，点击前往下载。' : '点击前往「外观 · 应用升级」下载安装包。',
    type: forced ? 'warning' : 'info',
    duration: forced ? 0 : 8000,
    onClick: () => {
      activeView.value = 'appearance'
      bringToFront()
    },
  })
}

// 客户端（Qoder / Cursor）还拿着应用重启前的旧会话：已自动兜底，但仍建议它重新 initialize
const onSessionStale = (res) => {
  const client = res?.client || 'MCP 客户端'
  ElNotification({
    title: `${client} 仍在使用重启前的会话`,
    message: `已在后台自动接管（工具可继续调用）。若该客户端仍提示异常，请在 ${client} 里重新加载 MCP，让它重新 initialize。`,
    type: 'warning',
    duration: 10000,
    onClick: () => {
      activeView.value = 'mcp'
      bringToFront()
    },
  })
}

onMounted(async () => {
  await loadTheme()
  await Promise.all([refreshPending(), refreshMcpStatus()])
  // 顶栏状态灯保持新鲜，同时避免频繁轮询
  statusTimer = window.setInterval(refreshMcpStatus, 30000)
  offTheme = EventsOn('theme:changed', applyThemeSettings)
  offQueued = EventsOn('approval:queued', onApprovalQueued)
  offQueuedCompat = EventsOn('mcp:approval', onApprovalQueued)
  offResolved = EventsOn('approval:resolved', onApprovalResolved)
  offStatus = EventsOn('mcp:status-changed', () => {
    refreshMcpStatus()
    mcpRef.value?.refresh?.()
  })
  offConfirmQuit = EventsOn('app:confirm-quit', handleConfirmQuit)
  offUpdateAvailable = EventsOn('update:available', onUpdateAvailable)
  offSessionStale = EventsOn('mcp:session-stale', onSessionStale)
})

onUnmounted(() => {
  window.clearInterval(statusTimer)
  offTheme?.()
  offQueued?.()
  offQueuedCompat?.()
  offResolved?.()
  offStatus?.()
  offConfirmQuit?.()
  offUpdateAvailable?.()
  offSessionStale?.()
})
</script>
