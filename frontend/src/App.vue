<template>
  <div class="app-container app" :class="{ dark: isDark }">
    <div class="app-titlebar" aria-hidden="true" />
    <div class="app-body">
      <AppRail
        :active-view="activeView"
        :pending-count="pendingCount"
        @change-view="activeView = $event"
      />
      <main class="view active">
        <McpAccessView v-show="activeView === 'mcp'" :active="activeView === 'mcp'" ref="mcpRef" />
        <ServersView v-show="activeView === 'servers'" :active="activeView === 'servers'" />
        <DatabasesView v-show="activeView === 'databases'" :active="activeView === 'databases'" />
        <VaultView v-show="activeView === 'vault'" :active="activeView === 'vault'" @goto-audit="onGotoAudit" />
        <SkillsView v-show="activeView === 'skills'" :active="activeView === 'skills'" />
        <ApprovalsView v-show="activeView === 'approvals'" :active="activeView === 'approvals'" ref="approvalsRef" @changed="onPending" />
        <AuditView v-show="activeView === 'audit'" :active="activeView === 'audit'" ref="auditRef" />
        <AppearanceView v-show="activeView === 'appearance'" :active="activeView === 'appearance'" />
      </main>
    </div>
    <VaultUnlockOverlay />
  </div>
</template>

<script>
import { onMounted, onUnmounted, ref } from 'vue'
import AppRail from './components/layout/AppRail.vue'
import McpAccessView from './views/McpAccessView.vue'
import ServersView from './views/ServersView.vue'
import DatabasesView from './views/DatabasesView.vue'
import VaultView from './views/VaultView.vue'
import SkillsView from './views/SkillsView.vue'
import ApprovalsView from './views/ApprovalsView.vue'
import AuditView from './views/AuditView.vue'
import AppearanceView from './views/AppearanceView.vue'
import VaultUnlockOverlay from './components/VaultUnlockOverlay.vue'
import { useTheme } from './composables/useTheme'
import { EventsOn, WindowShow, WindowUnminimise } from '../wailsjs/runtime/runtime'
import { ElMessageBox } from 'element-plus'
import * as App from '../wailsjs/go/app/App'

export default {
  name: 'App',
  components: {
    AppRail,
    McpAccessView,
    ServersView,
    DatabasesView,
    VaultView,
    SkillsView,
    ApprovalsView,
    AuditView,
    AppearanceView,
    VaultUnlockOverlay,
  },
  setup() {
    const activeView = ref('mcp')
    const pendingCount = ref(0)
    const mcpRef = ref(null)
    const approvalsRef = ref(null)
    const auditRef = ref(null)
    const { isDark, loadTheme, applyThemeSettings } = useTheme()

    let offTheme = null
    let offQueued = null
    let offQueuedCompat = null
    let offResolved = null
    let offStatus = null
    let offConfirmQuit = null
    let quitConfirmOpen = false

    const onPending = (n) => { pendingCount.value = n }

    const onGotoAudit = async (payload) => {
      activeView.value = 'audit'
      // 等审计页 active 钩子跑完再定位，避免被并发 load 冲掉展开态
      await new Promise((r) => setTimeout(r, 50))
      await auditRef.value?.focusEntry?.(payload || {})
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

    onMounted(async () => {
      await loadTheme()
      await refreshPending()
      offTheme = EventsOn('theme:changed', applyThemeSettings)
      offQueued = EventsOn('approval:queued', onApprovalQueued)
      offQueuedCompat = EventsOn('mcp:approval', onApprovalQueued)
      offResolved = EventsOn('approval:resolved', onApprovalResolved)
      offStatus = EventsOn('mcp:status-changed', () => mcpRef.value?.refresh?.())
      offConfirmQuit = EventsOn('app:confirm-quit', handleConfirmQuit)
    })

    onUnmounted(() => {
      offTheme?.()
      offQueued?.()
      offQueuedCompat?.()
      offResolved?.()
      offStatus?.()
      offConfirmQuit?.()
    })

    return { activeView, pendingCount, mcpRef, approvalsRef, auditRef, isDark, onPending, onGotoAudit }
  },
}
</script>

<style scoped>
.app-container {
  height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--app-bg);
  color: var(--app-text);
  overflow: hidden;
}
.app-titlebar {
  display: none;
  flex: 0 0 auto;
  height: var(--mac-titlebar-height, 38px);
  background: var(--app-panel-bg);
  border-bottom: 1px solid var(--app-border);
  --wails-draggable: drag;
  -webkit-app-region: drag;
}
.app-body {
  flex: 1;
  min-height: 0;
  display: flex;
  --wails-draggable: no-drag;
  -webkit-app-region: no-drag;
}
.view {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
</style>
