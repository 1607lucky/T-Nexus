<template>
  <!-- Element Plus 按需引入后，语言/尺寸上下文由 ConfigProvider 提供；
       它不产生额外 DOM，不影响 .app-container 的根节点定位与布局 -->
  <el-config-provider :locale="zhCn">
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

        <main class="view active">
          <!-- 概览与带 ref 命令式调用（审批/流水线/审计/MCP）的页面保持常驻，
               其余页面首次进入才拉 chunk，进入后继续常驻以保留切换不丢状态的观感。
               v-if 管首次加载，v-show 管之后只切隐藏。 -->
          <OverviewView
            v-show="activeView === 'overview'"
            :active="activeView === 'overview'"
            ref="overviewRef"
            @navigate="onOverviewNavigate"
          />
          <BuiltinAIView
            v-if="visited.ai"
            v-show="activeView === 'ai'"
            :active="activeView === 'ai'"
            @navigate="onOverviewNavigate"
          />
          <McpAccessView v-show="activeView === 'mcp'" :active="activeView === 'mcp'" ref="mcpRef" />
          <ServersView v-if="visited.servers" v-show="activeView === 'servers'" :active="activeView === 'servers'" />
          <DatabasesView
            v-if="visited.databases"
            v-show="activeView === 'databases'"
            :active="activeView === 'databases'"
          />
          <S3View v-if="visited.s3" v-show="activeView === 's3'" :active="activeView === 's3'" />
          <VaultView
            v-if="visited.vault"
            v-show="activeView === 'vault'"
            :active="activeView === 'vault'"
            @goto-audit="onGotoAudit"
          />
          <SkillsView v-if="visited.skills" v-show="activeView === 'skills'" :active="activeView === 'skills'" />
          <PipelinesView v-show="activeView === 'pipelines'" :active="activeView === 'pipelines'" ref="pipelinesRef" />
          <ApprovalsView
            v-show="activeView === 'approvals'"
            :active="activeView === 'approvals'"
            ref="approvalsRef"
            @changed="onPending"
          />
          <AuditView v-show="activeView === 'audit'" :active="activeView === 'audit'" ref="auditRef" />
          <AppearanceView
            v-if="visited.appearance"
            v-show="activeView === 'appearance'"
            :active="activeView === 'appearance'"
            @request-quit="handleConfirmQuit"
          />
          <WebConsoleView
            v-if="visited.web"
            v-show="activeView === 'web'"
            :active="activeView === 'web'"
          />
          <BackupView
            v-if="visited.backup"
            v-show="activeView === 'backup'"
            :active="activeView === 'backup'"
            ref="backupRef"
            @navigate="onOverviewNavigate"
          />
        </main>
      </div>

      <VaultUnlockOverlay />
      <CommandPalette ref="cmdkRef" @navigate="onPaletteNavigate" @action="onPaletteAction" />
    </div>
  </el-config-provider>
</template>

<script setup>
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted, reactive, ref } from 'vue'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import AppSidebar from './components/layout/AppSidebar.vue'
import AppTopbar from './components/layout/AppTopbar.vue'
import CommandPalette from './components/CommandPalette.vue'
import OverviewView from './views/OverviewView.vue'
import McpAccessView from './views/McpAccessView.vue'
import PipelinesView from './views/PipelinesView.vue'
import ApprovalsView from './views/ApprovalsView.vue'
import AuditView from './views/AuditView.vue'
import AppearanceView from './views/AppearanceView.vue'
// 冷页面按需加载：首屏只解析概览/常用页，其余视图各自成 chunk。
// 设置页同步引入：桌面壳对「先空白再异步挂载」偶发不重绘，表现为点设置后整页黑屏。
const BuiltinAIView = defineAsyncComponent(() => import('./views/BuiltinAIView.vue'))
const ServersView = defineAsyncComponent(() => import('./views/ServersView.vue'))
const DatabasesView = defineAsyncComponent(() => import('./views/DatabasesView.vue'))
const S3View = defineAsyncComponent(() => import('./views/S3View.vue'))
const VaultView = defineAsyncComponent(() => import('./views/VaultView.vue'))
const SkillsView = defineAsyncComponent(() => import('./views/SkillsView.vue'))
const WebConsoleView = defineAsyncComponent(() => import('./views/WebConsoleView.vue'))
const BackupView = defineAsyncComponent(() => import('./views/BackupView.vue'))
import VaultUnlockOverlay from './components/VaultUnlockOverlay.vue'
import { useTheme } from './composables/useTheme'
import { isQuitShortcut } from './utils/quitShortcut'
import { EventsOn, WindowShow, WindowUnminimise } from '../wailsjs/runtime/runtime'
import { ElMessageBox, ElNotification } from 'element-plus'
import * as App from '@/api/app'

const activeView = ref('overview')
// 已访问过的页面：真实渲染过就一直留着（v-show），首次进入才拉 chunk（v-if）
const visited = reactive({ overview: true })
const pendingCount = ref(0)
const mcpStatus = ref({})
const overviewRef = ref(null)
const mcpRef = ref(null)
const approvalsRef = ref(null)
const auditRef = ref(null)
const pipelinesRef = ref(null)
const backupRef = ref(null)
const cmdkRef = ref(null)
const { isDark, loadTheme, applyThemeSettings } = useTheme()

const mcpOnline = computed(() => !!mcpStatus.value?.online)
const mcpHttpUrl = computed(() => mcpStatus.value?.httpUrl || '')

let offTheme = null
let offQueued = null
let offQueuedCompat = null
let offResolved = null
let offStatus = null
let offVault = null
let offConfirmQuit = null
let offUpdateAvailable = null
let offSessionStale = null
let statusTimer = 0
let quitConfirmOpen = false

// 切页统一入口：先标记已访问，保证 v-if 与 activeView 在同一帧内生效
// （先赋值 activeView 再置 visited 会让视图错过一次 active 边沿）
function go(id) {
  if (!id) return
  visited[id] = true
  activeView.value = id
}

function setView(id) {
  go(id)
}

const onPending = (n) => { pendingCount.value = n }

const onGotoAudit = async (payload) => {
  go('audit')
  // 等审计页 active 钩子跑完再定位，避免被并发 load 冲掉展开态
  await new Promise((r) => setTimeout(r, 50))
  await auditRef.value?.focusEntry?.(payload || {})
}

const onPaletteNavigate = async (target) => {
  if (!target?.view) return
  go(target.view)
  await new Promise((r) => setTimeout(r, 40))
  if (target.view === 'pipelines' && target.targetId) {
    await pipelinesRef.value?.openTarget?.({ pipelineId: target.targetId })
  } else if (target.view === 'approvals' && target.targetId) {
    approvalsRef.value?.focusApproval?.(target.targetId)
  }
}

const onPaletteAction = async (it) => {
  if (it?.id === 'action-quit') {
    handleConfirmQuit()
    return
  }
  if (it?.id === 'action-backup') {
    go('backup')
    await new Promise((r) => setTimeout(r, 40))
    try {
      const path = await App.ExportConfigBackup(false)
      if (path) {
        ElNotification({ title: '备份完成', message: path, type: 'success' })
        backupRef.value?.refresh?.()
      }
    } catch (e) {
      /* 取消或失败由调用方提示 */
    }
  }
}

// 概览卡片点击：切到对应页并定位到具体审批或运行
const onOverviewNavigate = async (target) => {
  if (!target?.view) return
  if (target.from === 'ai' || target.view === 'ai') {
    // 从内置 AI「去审批」进来时，记一笔以便审批结束后跳回
    if (target.view === 'approvals') pendingAIApprovals = Math.max(pendingAIApprovals, 1)
  }
  go(target.view)
  if (target.view === 'mcp' && target.tab) {
    await new Promise((r) => setTimeout(r, 40))
    mcpRef.value?.openTab?.(target.tab)
  } else if (target.view === 'pipelines') {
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

const QUICK_VIEW_KEYS = {
  1: 'overview',
  2: 'approvals',
  3: 'ai',
  4: 'pipelines',
  5: 'servers',
  6: 'databases',
}

const onGlobalKeydown = (e) => {
  if (e.isComposing || e.keyCode === 229) return
  if (isQuitShortcut(e)) {
    e.preventDefault()
    handleConfirmQuit()
    return
  }
  const meta = e.metaKey || e.ctrlKey
  if (meta && !e.altKey && !e.shiftKey && QUICK_VIEW_KEYS[e.key]) {
    e.preventDefault()
    go(QUICK_VIEW_KEYS[e.key])
  }
}

const refreshPending = async () => {
  try {
    const list = await App.ListMCPApprovals()
    pendingCount.value = list?.length || 0
  } catch (_) { /* ignore */ }
}

const bringToFront = () => {
  try {
    WindowUnminimise()
    WindowShow()
  } catch (_) { /* ignore */ }
}

// 内置 AI 触发的审批：处理完后自动回到 AI 会话，避免来回手点
let pendingAIApprovals = 0

const onApprovalQueued = (item) => {
  const fromAI = item?.source === '内置 AI' || activeView.value === 'ai'
  if (fromAI) pendingAIApprovals += 1
  go('approvals')
  bringToFront()
  refreshPending()
  approvalsRef.value?.load?.()
  if (item?.id) {
    nextTick(() => approvalsRef.value?.focusApproval?.(item.id))
  }
}

const onApprovalResolved = async (ev) => {
  refreshPending()
  approvalsRef.value?.load?.()
  const fromAI = ev?.source === '内置 AI' || pendingAIApprovals > 0
  if (!fromAI) return
  if (pendingAIApprovals > 0) pendingAIApprovals -= 1
  // 同会话连续多条审批时等全部处理完再回去
  try {
    const list = await App.ListMCPApprovals()
    const moreAI = (list || []).some((x) => (x.source || '') === '内置 AI')
    if (moreAI) return
  } catch (_) { /* 拉列表失败仍尝试回到 AI */ }
  pendingAIApprovals = 0
  if (activeView.value === 'approvals') {
    go('ai')
    bringToFront()
  }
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
      go('appearance')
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
      go('mcp')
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
  // 解锁后概览自检/今日动作需重拉，否则会留着锁定时的告警
  offVault = EventsOn('vault:status', (st) => {
    if (st?.unlocked) {
      overviewRef.value?.refresh?.()
      refreshPending()
      refreshMcpStatus()
    }
  })
  offConfirmQuit = EventsOn('app:confirm-quit', handleConfirmQuit)
  offUpdateAvailable = EventsOn('update:available', onUpdateAvailable)
  offSessionStale = EventsOn('mcp:session-stale', onSessionStale)
  window.addEventListener('keydown', onGlobalKeydown)
})

onUnmounted(() => {
  window.clearInterval(statusTimer)
  window.removeEventListener('keydown', onGlobalKeydown)
  offTheme?.()
  offQueued?.()
  offQueuedCompat?.()
  offResolved?.()
  offStatus?.()
  offVault?.()
  offConfirmQuit?.()
  offUpdateAvailable?.()
  offSessionStale?.()
})
</script>
