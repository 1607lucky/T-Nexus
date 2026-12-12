<template>
  <div class="view-page audit-page">
    <header class="page-head">
      <h2 class="hub-main-title">审计</h2>
      <p class="page-desc">调用放行与拦截记录 · 已脱敏 · 最新在前</p>
    </header>
    <div class="page-scroll">
      <AuditToolbar
        :filter="filter"
        :live-count="liveCount"
        :storage-label="storageLabel"
        :retention-days="retentionDays"
        :exporting="exporting"
        :purging="purging"
        @filter="applyFilter"
        @reload="reload"
        @export="exportAudit"
        @retention="onRetentionInput"
        @save-retention="saveRetention"
        @purge="purgeNow"
      />

      <AuditStatsPanel
        :stats="stats"
        :view="statsView"
        :stat-days="statDays"
        :headline="headline"
        :brief="brief"
        @set-days="setDays"
      />

      <AuditTable
        :rows="rows"
        :previews="previews"
        :expanded-keys="expandedKeys"
        :page="page"
        :page-size="pageSize"
        :total="total"
        @row-click="onRowClick"
        @expand-change="onExpandChange"
        @copy="copyText"
        @page="onPageChange"
        @page-size="onPageSizeChange"
      />
    </div>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, watch } from 'vue'
import AuditTable from '../components/audit/AuditTable.vue'
import AuditToolbar from '../components/audit/AuditToolbar.vue'
import AuditStatsPanel from '../components/audit/AuditStatsPanel.vue'
import { useAuditLog, useAuditStats } from '../composables/useAuditLog'

// 审计页只做装配：
// - useAuditStats：时间窗与聚合统计（统计失败不影响列表）
// - useAuditLog：筛选/分页/展开预览/实时追加/导出
// - 三个区块组件：工具条、统计面板、表格
const props = defineProps({ active: { type: Boolean, default: false } })

const {
  statDays,
  stats,
  view: statsView,
  headline,
  brief,
  loadStats,
  scheduleRefresh,
  setDays,
  dispose,
} = useAuditStats()

const {
  rows,
  filter,
  expandedKeys,
  previews,
  liveCount,
  retentionDays,
  exporting,
  purging,
  storageLabel,
  total,
  page,
  pageSize,
  load,
  reload,
  onPageSize,
  onRowClick,
  onExpandChange,
  copyText,
  exportAudit,
  saveRetention,
  purgeNow,
  focusEntry,
  subscribe,
  unsubscribe,
} = useAuditLog({ stats: { loadStats, scheduleRefresh } })

/**
 * 工具条逐字段回抛：写进筛选表单；重查由子组件在回车/清空/切换后自己发起
 * @param {object} patch 字段补丁
 */
function applyFilter(patch) {
  Object.assign(filter, patch)
}

/**
 * 保留天数输入：null 视为「永久」，避免把 null 存成 0 以外的脏值
 * @param {number|null} v 输入值
 */
function onRetentionInput(v) {
  retentionDays.value = v ?? 0
}

/**
 * 翻页：收起展开行并重拉
 * @param {number} next 目标页码
 */
function onPageChange(next) {
  page.value = Number(next) || 1
  expandedKeys.value = []
  load()
}

/**
 * 改每页条数：回到第一页，避免 offset 越界
 * @param {number} next 目标每页条数
 */
function onPageSizeChange(next) {
  pageSize.value = Number(next) || 100
  onPageSize()
}

onMounted(() => {
  subscribe()
})

onUnmounted(() => {
  unsubscribe()
  dispose()
})

watch(
  () => props.active,
  (v) => {
    if (v) load()
  },
  { immediate: true },
)

defineExpose({ load, focusEntry })
</script>
