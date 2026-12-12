<template>
  <section class="app-card">
    <div v-if="chips.length" class="duty-bar">
      <button
        v-for="chip in chips"
        :key="chip.text"
        type="button"
        class="duty-chip"
        :class="chip.tone"
        :title="chip.hint"
        @click="emit('filter', chip.filter)"
      >{{ chip.text }}</button>
    </div>

    <ApprovalsFilterBar
      :filters="filters"
      :options="options"
      :items="items"
      :total="total"
      :has-filter="hasFilter"
      :selected-count="selectedCount"
      @update:filter="(patch) => emit('update:filter', patch)"
      @select-all="emit('select-all')"
      @clear-selection="emit('clear-selection')"
    />

    <el-table
      ref="tableRef"
      :data="items"
      size="small"
      row-key="id"
      empty-text="没有符合条件的待审批"
      highlight-current-row
      :row-class-name="rowClass"
      @selection-change="(rows) => emit('selection-change', rows)"
      @row-click="(row) => emit('select', row)"
    >
      <el-table-column type="selection" width="40" />
      <el-table-column label="风险" width="78">
        <template #default="{ row }">
          <span v-if="row.isDanger" class="badge danger">高风险</span>
          <span v-else class="badge">普通</span>
        </template>
      </el-table-column>
      <el-table-column label="影响面" min-width="280" show-overflow-tooltip>
        <template #default="{ row }">
          <span :class="{ 'intent-missing': !row.intent }">{{ impactOf(row) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="来源" width="96" show-overflow-tooltip>
        <template #default="{ row }">{{ row.source || 'MCP' }}</template>
      </el-table-column>
      <el-table-column label="剩余" width="80">
        <template #default="{ row }">
          <span class="remain" :class="{ urgent: remainOf(row) < 60 }">{{ formatRemain(remainOf(row)) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="150" fixed="right">
        <template #default="{ row }">
          <el-button text size="small" type="primary" @click.stop="emit('resolve', { id: row.id, allow: true })">放行</el-button>
          <el-button text size="small" type="danger" @click.stop="emit('resolve', { id: row.id, allow: false })">拒绝</el-button>
        </template>
      </el-table-column>
    </el-table>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import ApprovalsFilterBar from './ApprovalsFilterBar.vue'
import { SOON_SECONDS, impactOf, formatRemain } from '../../utils/approvalsQueue'

// 待审列表：信号芯片 + 筛选条 + 表格。
// 表格的「全选结果」需要命令式调用表格实例，所以表实例留在这里，
// 对外暴露 selectAll 供页面通过 ref 触发。
const props = defineProps({
  items: { type: Array, default: () => [] },
  total: { type: Number, default: 0 },
  filters: { type: Object, required: true },
  options: { type: Object, default: () => ({ tools: [], servers: [], sources: [] }) },
  hasFilter: { type: Boolean, default: false },
  selectedCount: { type: Number, default: 0 },
  /** 当前详情项 id，用于高亮 */
  currentId: { type: String, default: '' },
  /** 每条审批的剩余秒数计算（页面按本地时钟重算后传入） */
  remainOf: { type: Function, required: true },
  /** 表格行 class 计算 */
  rowClassOf: { type: Function, required: true },
})

const emit = defineEmits([
  'filter',
  'update:filter',
  'select-all',
  'clear-selection',
  'selection-change',
  'select',
  'resolve',
])

const tableRef = ref(null)

/** 把「即将超时 / 高风险 / 缺 intent」变成可点击的快捷筛选 */
const chips = computed(() => {
  const list = props.items || []
  const soon = list.filter((r) => props.remainOf(r) < SOON_SECONDS).length
  const danger = list.filter((r) => r.isDanger).length
  const noIntent = list.filter((r) => !String(r.intent || '').trim()).length
  const out = []
  if (soon) out.push({ text: `${soon} 条将超时`, tone: 'warn', hint: '只看即将超时的', filter: { risk: 'all' } })
  if (danger) out.push({ text: `${danger} 条高风险`, tone: 'warn', hint: '只看高风险', filter: { risk: 'danger' } })
  if (noIntent) out.push({ text: `${noIntent} 条缺 intent`, tone: 'muted', hint: '只看缺 intent', filter: { risk: 'nointent' } })
  return out
})

/**
 * 表格行 class（由页面传入的纯函数决定）
 * @param {{ row: object }} ctx Element 表格上下文
 * @returns {string} class 串
 */
function rowClass(ctx) {
  return props.rowClassOf(ctx.row)
}

/** 勾选当前筛选出的全部行（命令式操作表格实例） */
function selectAll() {
  const tbl = tableRef.value
  if (!tbl) return
  tbl.clearSelection()
  for (const row of props.items) tbl.toggleRowSelection(row, true)
}

/** 清空表格勾选 */
function clearSelection() {
  tableRef.value?.clearSelection()
}

defineExpose({ selectAll, clearSelection })
</script>
