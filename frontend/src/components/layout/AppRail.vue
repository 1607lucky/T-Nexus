<template>
  <nav class="rail" aria-label="主导航">
    <button type="button" class="nav-item" :class="{ active: activeView === 'mcp' }" title="MCP 接入" aria-label="MCP 接入" @click="$emit('change-view', 'mcp')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M12 2v4M12 18v4M4.9 4.9l2.8 2.8M16.3 16.3l2.8 2.8M2 12h4M18 12h4M4.9 19.1l2.8-2.8M16.3 7.7l2.8-2.8" />
        <circle cx="12" cy="12" r="3" />
      </svg>
    </button>
    <button type="button" class="nav-item" :class="{ active: activeView === 'servers' }" title="服务器" aria-label="服务器" @click="$emit('change-view', 'servers')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <rect x="3" y="4" width="18" height="6" rx="1.5" /><rect x="3" y="14" width="18" height="6" rx="1.5" /><path d="M7 7h.01M7 17h.01" />
      </svg>
    </button>
    <button type="button" class="nav-item" :class="{ active: activeView === 'databases' }" title="数据库" aria-label="数据库" @click="$emit('change-view', 'databases')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <ellipse cx="12" cy="6" rx="8" ry="3" /><path d="M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6" /><path d="M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6" />
      </svg>
    </button>
    <button type="button" class="nav-item" :class="{ active: activeView === 'vault' }" title="凭据库" aria-label="凭据库" @click="$emit('change-view', 'vault')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <rect x="5" y="11" width="14" height="10" rx="2" /><path d="M8 11V7a4 4 0 018 0v4" /><circle cx="12" cy="16" r="1.2" />
      </svg>
    </button>
    <button type="button" class="nav-item" :class="{ active: activeView === 'skills' }" title="Skills" aria-label="Skills" @click="$emit('change-view', 'skills')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M4 19.5A2.5 2.5 0 016.5 17H20" /><path d="M6.5 2H20v20H6.5A2.5 2.5 0 014 19.5v-15A2.5 2.5 0 016.5 2z" /><path d="M8 7h8M8 11h6" />
      </svg>
    </button>
    <button type="button" class="nav-item" :class="{ active: activeView === 'approvals' }" title="审批" aria-label="审批" @click="$emit('change-view', 'approvals')">
      <span v-if="pendingCount > 0" class="ncount">{{ pendingCount }}</span>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M9 11l3 3L22 4" /><path d="M21 12v7a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11" />
      </svg>
    </button>
    <button type="button" class="nav-item" :class="{ active: activeView === 'audit' }" title="审计" aria-label="审计" @click="$emit('change-view', 'audit')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01" />
      </svg>
    </button>

    <div class="rail-gap" />
    <span class="rail-tip">T-Nexus</span>
    <div class="rail-sep" aria-hidden="true" />

    <button type="button" class="nav-item" :class="{ active: activeView === 'appearance' }" title="设置" aria-label="设置" @click="$emit('change-view', 'appearance')">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <circle cx="12" cy="12" r="3" /><path d="M12.22 2h-.44a2 2 0 00-2 2v.18a2 2 0 01-1 1.73l-.43.25a2 2 0 01-2 0l-.15-.08a2 2 0 00-2.73.73l-.22.38a2 2 0 00.73 2.73l.15.1a2 2 0 011 1.72v.51a2 2 0 01-1 1.74l-.15.09a2 2 0 00-.73 2.73l.22.38a2 2 0 002.73.73l.15-.08a2 2 0 012 0l.43.25a2 2 0 011 1.73V20a2 2 0 002 2h.44a2 2 0 002-2v-.18a2 2 0 011-1.73l.43-.25a2 2 0 012 0l.15.08a2 2 0 002.73-.73l.22-.39a2 2 0 00-.73-2.73l-.15-.08a2 2 0 01-1-1.74v-.5a2 2 0 011-1.74l.15-.09a2 2 0 00.73-2.73l-.22-.38a2 2 0 00-2.73-.73l-.15.08a2 2 0 01-2 0l-.43-.25a2 2 0 01-1-1.73V4a2 2 0 00-2-2z" />
      </svg>
    </button>
    <button type="button" class="rail-mode" title="切换界面模式" aria-label="切换界面模式" :aria-pressed="isDark ? 'true' : 'false'" @click="toggleTheme">
      <svg class="i-sun" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <circle cx="12" cy="12" r="4" /><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
      </svg>
      <svg class="i-moon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M21 12.8A9 9 0 1111.2 3a7 7 0 009.8 9.8z" />
      </svg>
    </button>
  </nav>
</template>

<script>
import { useTheme } from '../../composables/useTheme'

export default {
  name: 'AppRail',
  props: {
    activeView: {
      type: String,
      default: 'mcp',
      validator: (v) => ['mcp', 'servers', 'databases', 'vault', 'skills', 'approvals', 'audit', 'appearance'].includes(v),
    },
    pendingCount: { type: Number, default: 0 },
  },
  emits: ['change-view'],
  setup() {
    const { isDark, themeMode, saveTheme } = useTheme()
    const toggleTheme = () => {
      const next = isDark.value ? 'light' : 'dark'
      saveTheme({ mode: next })
    }
    return { isDark, themeMode, toggleTheme }
  },
}
</script>
