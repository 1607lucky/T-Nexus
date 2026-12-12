<template>
  <div class="panel-head">
    <h3 class="block-label">
      待审批 <span class="count-chip">{{ items.length }}</span>
      <span v-if="hasFilter" class="filter-note">共 {{ total }} 条，已筛选</span>
    </h3>
    <div class="approval-filter">
      <el-select :model-value="filters.risk" size="small" style="width: 118px" @update:model-value="(v) => emit('update:filter', { risk: v })">
        <el-option v-for="o in RISK_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
      </el-select>
      <el-select :model-value="filters.source" size="small" style="width: 128px" @update:model-value="(v) => emit('update:filter', { source: v })">
        <el-option label="全部来源" value="" />
        <el-option label="内置 AI" value="内置 AI" />
        <el-option v-for="s in options.sources" :key="s" :label="s" :value="s" />
      </el-select>
      <el-select :model-value="filters.tool" size="small" placeholder="全部工具" style="width: 146px" @update:model-value="(v) => emit('update:filter', { tool: v })">
        <el-option label="全部工具" value="" />
        <el-option v-for="t in options.tools" :key="t" :label="t" :value="t" />
      </el-select>
      <el-select :model-value="filters.server" size="small" placeholder="全部目标" style="width: 150px" @update:model-value="(v) => emit('update:filter', { server: v })">
        <el-option label="全部目标" value="" />
        <el-option v-for="s in options.servers" :key="s" :label="s" :value="s" />
      </el-select>
      <el-input
        :model-value="filters.keyword"
        size="small"
        clearable
        placeholder="搜索 intent / 摘要"
        style="width: 200px"
        @update:model-value="(v) => emit('update:filter', { keyword: v })"
      />
      <el-button size="small" :disabled="!items.length" @click="emit('select-all')">全选结果</el-button>
      <el-button size="small" :disabled="!selectedCount" @click="emit('clear-selection')">取消选择</el-button>
    </div>
  </div>
</template>

<script setup>
import { RISK_OPTIONS } from '../../utils/approvalsQueue'

// 筛选条：五个条件 + 全选/取消。
// 状态由 composable 持有，这里只把每次变更抛上去（单一数据源，避免父子各存一份）。
defineProps({
  /** 当前筛选值 */
  filters: { type: Object, required: true },
  /** 下拉可选项（工具 / 目标 / 来源） */
  options: { type: Object, default: () => ({ tools: [], servers: [], sources: [] }) },
  /** 筛选后的条数 */
  items: { type: Array, default: () => [] },
  /** 未筛选总条数 */
  total: { type: Number, default: 0 },
  hasFilter: { type: Boolean, default: false },
  selectedCount: { type: Number, default: 0 },
})

const emit = defineEmits(['update:filter', 'select-all', 'clear-selection'])
</script>
