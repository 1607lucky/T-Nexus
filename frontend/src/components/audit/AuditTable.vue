<template>
  <section class="app-card audit-table-card">
    <el-table
      :data="rows"
      size="small"
      empty-text="暂无审计"
      :row-key="rowKey"
      :expand-row-keys="expandedKeys"
      @row-click="(row, column, event) => emit('row-click', row, column, event)"
      @expand-change="(row, expandedRows) => emit('expand-change', row, expandedRows)"
    >
      <el-table-column type="expand">
        <template #default="{ row }">
          <AuditDetail :row="row" :state="previews[rowKey(row)]" @copy="(t) => emit('copy', t)" />
        </template>
      </el-table-column>
      <el-table-column label="时间" width="170">
        <template #default="{ row }">{{ formatTime(row.time) }}</template>
      </el-table-column>
      <el-table-column prop="tool" label="工具" width="130" show-overflow-tooltip />
      <el-table-column prop="server" label="服务器" width="100" show-overflow-tooltip>
        <template #default="{ row }">{{ row.server || '—' }}</template>
      </el-table-column>
      <el-table-column label="决策" width="110">
        <template #default="{ row }">
          <span class="audit-badge" :class="normalizeDecision(row.decision)">{{ decisionLabel(row.decision) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="结果" min-width="160" show-overflow-tooltip>
        <template #default="{ row }"><span class="audit-result-text">{{ resultPreview(row) }}</span></template>
      </el-table-column>
    </el-table>

    <div class="audit-pager">
      <el-pagination
        :current-page="page"
        :page-size="pageSize"
        :page-sizes="[50, 100, 200]"
        layout="total, sizes, prev, pager, next"
        :total="total"
        size="small"
        @update:current-page="(v) => emit('page', v)"
        @update:page-size="(v) => emit('page-size', v)"
      />
    </div>
  </section>
</template>

<script setup>
import AuditDetail from './AuditDetail.vue'
import { formatTime } from '../../utils/formatTime'
import { auditRowKey, decisionLabel, normalizeDecision, resultPreview } from '../../utils/auditDigest'

// 审计表：列定义与展开行在这里，取数与分页状态留在页面。
// 行点击/展开变化都回抛，页面据此调预览接口——表格不自行请求。
defineProps({
  rows: { type: Array, default: () => [] },
  previews: { type: Object, default: () => ({}) },
  expandedKeys: { type: Array, default: () => [] },
  page: { type: Number, default: 1 },
  pageSize: { type: Number, default: 100 },
  total: { type: Number, default: 0 },
})
const emit = defineEmits(['row-click', 'expand-change', 'copy', 'page', 'page-size'])

/**
 * 行主键：展开状态、预览缓存都用它当键，必须与页面一致
 * @param {object} row 审计行
 * @returns {string}
 */
function rowKey(row) {
  return auditRowKey(row)
}
</script>
