<template>
  <nav
    id="app-sidebar"
    class="sidebar"
    :class="{ expanded }"
    aria-label="主导航"
  >
    <button
      type="button"
      class="sb-brand"
      :title="expanded ? '收起侧栏' : '展开侧栏'"
      :aria-label="expanded ? '收起侧栏' : '展开侧栏'"
      :aria-expanded="expanded"
      @click="toggleExpanded"
    >
      <BrandMark :size="24" :radius="7" />
      <span class="sb-brand-text">
        <span class="sb-brand-name">T-Nexus</span>
        <span class="sb-brand-sub">MCP 智能中枢</span>
      </span>
      <span class="sb-toggle" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M14 6l-6 6 6 6" />
        </svg>
      </span>
    </button>

    <div class="sb-groups">
      <div v-for="group in NAV" :key="group.title" class="sb-group">
        <div class="sb-group-row">
          <span class="sb-group-label">{{ group.title }}</span>
        </div>
        <button
          v-for="item in group.items"
          :key="item.id"
          type="button"
          class="sb-item"
          :class="{ active: activeView === item.id }"
          :data-label="item.label"
          :title="expanded ? shortcutTip(item) : shortcutTip(item, true)"
          :aria-label="item.label"
          :aria-current="activeView === item.id ? 'page' : undefined"
          @click="$emit('change-view', item.id)"
        >
          <span class="sb-icon">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
              <path v-for="(d, i) in item.paths" :key="i" :d="d" />
            </svg>
          </span>
          <span class="sb-label">{{ item.label }}</span>
          <span v-if="badges[item.id]" class="sb-badge">{{ badges[item.id] > 99 ? '99+' : badges[item.id] }}</span>
        </button>
      </div>
    </div>

    <div class="sb-foot">
      <button
        type="button"
        class="sb-item"
        :class="{ active: activeView === 'appearance' }"
        data-label="设置"
        title="设置"
        aria-label="设置"
        @click="$emit('change-view', 'appearance')"
      >
        <span class="sb-icon">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <path d="M12 15.2a3.2 3.2 0 100-6.4 3.2 3.2 0 000 6.4z" />
            <path d="M19.4 15a1.7 1.7 0 00.34 1.87l.06.06a2 2 0 11-2.83 2.83l-.06-.06a1.7 1.7 0 00-1.87-.34 1.7 1.7 0 00-1 1.56V21a2 2 0 11-4 0v-.09a1.7 1.7 0 00-1.11-1.56 1.7 1.7 0 00-1.87.34l-.06.06a2 2 0 11-2.83-2.83l.06-.06a1.7 1.7 0 00.34-1.87 1.7 1.7 0 00-1.56-1H3a2 2 0 110-4h.09a1.7 1.7 0 001.56-1.11 1.7 1.7 0 00-.34-1.87l-.06-.06a2 2 0 112.83-2.83l.06.06a1.7 1.7 0 001.87.34H9a1.7 1.7 0 001-1.56V3a2 2 0 114 0v.09a1.7 1.7 0 001 1.56 1.7 1.7 0 001.87-.34l.06-.06a2 2 0 112.83 2.83l-.06.06a1.7 1.7 0 00-.34 1.87V10a1.7 1.7 0 001.56 1H21a2 2 0 110 4h-.09a1.7 1.7 0 00-1.51 1z" />
          </svg>
        </span>
        <span class="sb-label">设置</span>
      </button>
      <button
        type="button"
        class="sb-item"
        :data-label="isDark ? '浅色模式' : '深色模式'"
        :title="isDark ? '切换到浅色' : '切换到深色'"
        :aria-label="isDark ? '切换到浅色' : '切换到深色'"
        @click="toggleTheme"
      >
        <span class="sb-icon">
          <svg v-if="isDark" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 12.8A9 9 0 1111.2 3a7 7 0 009.8 9.8z" />
          </svg>
          <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <path d="M12 16.5a4.5 4.5 0 100-9 4.5 4.5 0 000 9z" />
            <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
          </svg>
        </span>
        <span class="sb-label">{{ isDark ? '浅色模式' : '深色模式' }}</span>
      </button>
    </div>
  </nav>
</template>

<script setup>
import { computed, ref } from 'vue'
import BrandMark from '../ui/BrandMark.vue'
import { useTheme } from '../../composables/useTheme'
import { isMacPlatform } from '../../utils/platform'

const SHORTCUT_NUM = {
  overview: '1',
  approvals: '2',
  ai: '3',
  pipelines: '4',
  servers: '5',
  databases: '6',
}
const modSymbol = isMacPlatform() ? '⌘' : 'Ctrl+'
function shortcutTip(item, includeLabel = false) {
  const n = SHORTCUT_NUM[item.id]
  if (includeLabel) return n ? `${item.label} (${modSymbol}${n})` : item.label
  return n ? `${modSymbol}${n}` : undefined
}

const props = defineProps({
  activeView: { type: String, default: 'overview' },
  pendingCount: { type: Number, default: 0 },
})
defineEmits(['change-view'])

// 待处理数量直接提示在对应菜单上，不再汇总到通知中心
const badges = computed(() => ({
  approvals: props.pendingCount,
}))

const { isDark, saveTheme } = useTheme()

const NAV = [
  {
    title: '工作台',
    items: [
      {
        id: 'overview',
        label: '概览',
        paths: ['M4 4h6v6H4z', 'M14 4h6v6h-6z', 'M4 14h6v6H4z', 'M14 14h6v6h-6z'],
      },
      {
        id: 'ai',
        label: '内置 AI',
        paths: ['M12 3l1.5 4.5L18 9l-4.5 1.5L12 15l-1.5-4.5L6 9l4.5-1.5L12 3z', 'M5 19h14', 'M8 19v2', 'M16 19v2'],
      },
    ],
  },
  {
    title: '接入',
    items: [
      {
        id: 'mcp',
        label: 'MCP 接入',
        paths: ['M7 7h10v10H7z', 'M10 10h4v4h-4z', 'M12 3v4M12 17v4M3 12h4M17 12h4'],
      },
      {
        id: 'servers',
        label: '服务器',
        paths: ['M4 5h16v5H4z', 'M4 14h16v5H4z', 'M7.5 7.5h.5', 'M7.5 16.5h.5'],
      },
      {
        id: 'databases',
        label: '数据库',
        paths: [
          'M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3z',
          'M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6',
          'M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6',
        ],
      },
      {
        id: 's3',
        label: 'S3 存储',
        paths: ['M6 18a4 4 0 01-.7-7.9A6 6 0 0117 8.5 4.5 4.5 0 0117.5 18H6z', 'M12 12v5', 'M9.5 14.5L12 12l2.5 2.5'],
      },
      {
        id: 'vault',
        label: '凭据库',
        paths: ['M5 11h14v9H5z', 'M8 11V7a4 4 0 018 0v4', 'M12 15v2'],
      },
      {
        id: 'skills',
        label: 'Skills',
        paths: ['M4 19.5A2.5 2.5 0 016.5 17H20', 'M6.5 2H20v20H6.5A2.5 2.5 0 014 19.5v-15A2.5 2.5 0 016.5 2z', 'M8 7h8', 'M8 11h6'],
      },
    ],
  },
  {
    title: '执行',
    items: [
      {
        id: 'pipelines',
        label: '流水线',
        paths: ['M4 5h5', 'M4 12h9', 'M4 19h5', 'M18 3.6a2 2 0 100 4 2 2 0 100-4z', 'M18 16.4a2 2 0 100 4 2 2 0 100-4z', 'M18 7v9'],
      },
    ],
  },
  {
    title: '治理',
    items: [
      {
        id: 'approvals',
        label: '审批',
        paths: ['M9 11l3 3L22 4', 'M21 12v7a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11'],
      },
      {
        id: 'audit',
        label: '审计',
        paths: ['M8 6h13', 'M8 12h13', 'M8 18h13', 'M3.5 6h.5', 'M3.5 12h.5', 'M3.5 18h.5'],
      },
      {
        id: 'web',
        label: '远程审核',
        paths: [
          'M12 3a9 9 0 100 18 9 9 0 000-18z',
          'M3 12h18',
          'M12 3c2.5 3 2.5 15 0 18',
          'M12 3c-2.5 3-2.5 15 0 18',
        ],
      },
      {
        id: 'backup',
        label: '备份',
        paths: [
          'M4 7h16v12H4z',
          'M8 7V5a2 2 0 012-2h4a2 2 0 012 2v2',
          'M12 12v4',
          'M9.5 14.5L12 12l2.5 2.5',
        ],
      },
    ],
  },
]

// 展开态由点击品牌区切换并持久化，不再跟随鼠标移入/移出
const expanded = ref(false)
try {
  // 兼容上一版「固定侧栏」的存储键
  const saved = localStorage.getItem('tn-sidebar-expanded') ?? localStorage.getItem('tn-sidebar-pinned')
  expanded.value = saved === '1'
} catch (_) { /* ignore */ }

function toggleExpanded() {
  expanded.value = !expanded.value
  try {
    localStorage.setItem('tn-sidebar-expanded', expanded.value ? '1' : '0')
  } catch (_) { /* ignore */ }
}

function toggleTheme() {
  saveTheme({ mode: isDark.value ? 'light' : 'dark' })
}
</script>

<style scoped>
.sidebar {
  position: relative;
  z-index: 30;
  flex: 0 0 var(--sidebar-w);
  width: var(--sidebar-w);
  display: flex;
  flex-direction: column;
  padding: 8px 8px 10px;
  background: color-mix(in oklch, var(--surface) 74%, transparent);
  backdrop-filter: blur(20px) saturate(1.3);
  -webkit-backdrop-filter: blur(20px) saturate(1.3);
  border-right: 1px solid var(--hairline);
  overflow: hidden;
  /* 展开/收起必须重排内容，只能用 width/flex-basis；
     曲线换成抽屉曲线，收尾干脆，不做多余回弹 */
  transition:
    width var(--dur) var(--ease-drawer),
    flex-basis var(--dur) var(--ease-drawer),
    box-shadow var(--dur) var(--ease-out);
}
.sidebar.expanded {
  width: var(--sidebar-w-open);
  /* flex-basis 必须同步放大，否则 flex 容器仍按收起宽度裁剪内容 */
  flex-basis: var(--sidebar-w-open);
  box-shadow: 8px 0 24px oklch(0% 0 0 / 0.16);
}

.sb-brand {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 38px;
  padding: 0 9px;
  margin-bottom: 10px;
  border-radius: var(--r-md);
  flex: 0 0 auto;
  /* 与导航项一致：收起时保持展开宽度，避免文字挤压换行 */
  min-width: calc(var(--sidebar-w-open) - 16px);
  transition: background var(--dur-fast) var(--ease-out);
}
.sb-brand:hover { background: color-mix(in oklch, var(--fg) 7%, transparent); }
.sb-brand-text {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  opacity: 0;
  transform: translateX(-3px);
  transition: opacity var(--dur-fast) var(--ease-out), transform var(--dur) var(--ease-out);
}
.sidebar.expanded .sb-brand-text { opacity: 1; transform: none; }

/* 展开时的收起指示箭头 */
.sb-toggle {
  margin-left: auto;
  width: 20px;
  height: 20px;
  flex: 0 0 20px;
  display: grid;
  place-items: center;
  border-radius: var(--r-sm);
  color: var(--muted);
  opacity: 0;
  transform: translateX(-3px);
  transition: opacity var(--dur-fast) var(--ease-out), transform var(--dur) var(--ease-out), color var(--dur-fast) var(--ease-out);
}
.sidebar.expanded .sb-toggle { opacity: 1; transform: none; }
.sb-brand:hover .sb-toggle { color: var(--fg-2); }
.sb-toggle svg { width: 14px; height: 14px; }
.sb-brand-name {
  font-size: 13px;
  font-weight: 650;
  letter-spacing: -0.012em;
  line-height: 1.15;
  color: var(--fg);
  white-space: nowrap;
}
.sb-brand-sub {
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.08em;
  line-height: 1.15;
  text-transform: uppercase;
  color: var(--muted);
  white-space: nowrap;
}
.sb-groups {
  display: flex;
  flex-direction: column;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-width: none;
}
.sb-groups::-webkit-scrollbar { width: 0; }

.sb-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-bottom: 4px;
}
.sidebar.expanded .sb-group + .sb-group,
.sidebar:not(.expanded) .sb-group + .sb-group {
  margin-top: 6px;
  padding-top: 6px;
  border-top: 1px solid var(--hairline);
}

.sb-group-row {
  display: flex;
  align-items: center;
  height: 22px;
  padding: 0 9px;
  min-width: var(--sidebar-w-open);
}
.sb-group-label {
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.1em;
  text-transform: uppercase;
  color: color-mix(in oklch, var(--muted) 82%, transparent);
  opacity: 0;
  white-space: nowrap;
  transition: opacity var(--dur-fast) var(--ease-out);
}
.sidebar.expanded .sb-group-label { opacity: 1; }
.sidebar:not(.expanded) .sb-group-row { height: 6px; padding: 0; }

.sb-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 34px;
  padding: 0 9px;
  border-radius: var(--r-md);
  color: var(--muted);
  white-space: nowrap;
  transition:
    background var(--dur-fast) var(--ease-out),
    color var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.sb-item:hover { background: color-mix(in oklch, var(--fg) 7%, transparent); color: var(--fg); }
.sb-item:active { transform: scale(0.98); }
.sb-item.active {
  background: color-mix(in oklch, var(--accent) 13%, transparent);
  color: var(--accent);
}
.sb-item.active::before {
  content: "";
  position: absolute;
  left: -8px;
  top: 9px;
  bottom: 9px;
  width: 2px;
  border-radius: 0 2px 2px 0;
  background: var(--accent);
}
/* 收起态悬停浮出中文名，降低只看图标的认知成本。
   延迟 120ms 再浮出：鼠标只是扫过侧栏时不会一路闪出名字。 */
.sidebar:not(.expanded) .sb-item:hover::after,
.sidebar:not(.expanded) .sb-item:focus-visible::after {
  content: attr(data-label);
  position: absolute;
  left: calc(100% + 10px);
  top: 50%;
  transform: translateY(-50%);
  z-index: 40;
  padding: 5px 10px;
  border-radius: var(--r-sm);
  border: 1px solid var(--hairline);
  background: var(--surface);
  color: var(--fg);
  font-size: 12px;
  font-weight: 550;
  white-space: nowrap;
  box-shadow: var(--shadow-md);
  pointer-events: none;
  animation: sb-label-in 0.09s var(--ease-out) 0.12s both;
}
@keyframes sb-label-in {
  from { opacity: 0; transform: translateY(-50%) translateX(-2px); }
  to { opacity: 1; transform: translateY(-50%); }
}
.sb-icon {
  width: 18px;
  height: 18px;
  flex: 0 0 18px;
  display: grid;
  place-items: center;
}
.sb-icon svg { width: 18px; height: 18px; }

.sb-label {
  font-size: 13px;
  font-weight: 500;
  letter-spacing: -0.005em;
  opacity: 0;
  transform: translateX(-3px);
  transition: opacity var(--dur-fast) var(--ease-out), transform var(--dur) var(--ease-out);
}
.sidebar.expanded .sb-label { opacity: 1; transform: none; }

.sb-badge {
  margin-left: auto;
  min-width: 18px;
  height: 17px;
  padding: 0 5px;
  border-radius: var(--r-full);
  background: var(--accent);
  color: var(--on-accent);
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 700;
  line-height: 17px;
  text-align: center;
  flex: 0 0 auto;
}
.sidebar:not(.expanded) .sb-badge {
  position: absolute;
  top: 3px;
  right: 3px;
  min-width: 14px;
  height: 14px;
  padding: 0 3px;
  font-size: 9px;
  line-height: 14px;
}

.sb-foot {
  margin-top: auto;
  padding-top: 6px;
  border-top: 1px solid var(--hairline);
  display: flex;
  flex-direction: column;
  gap: 2px;
}
</style>
