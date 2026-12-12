<template>
  <div class="audit-toolbar">
    <div class="audit-toolbar-left">
      <el-input
        :model-value="filter.keyword"
        size="small"
        clearable
        placeholder="关键词"
        style="width: 140px"
        @update:model-value="(v) => emit('filter', { keyword: v })"
        @clear="emit('reload')"
        @keyup.enter="emit('reload')"
      />
      <el-select
        :model-value="filter.decision"
        size="small"
        clearable
        placeholder="决策"
        style="width: 110px"
        @update:model-value="(v) => emit('filter', { decision: v })"
        @change="emit('reload')"
      >
        <el-option v-for="o in DECISION_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
      </el-select>
      <el-input
        :model-value="filter.tool"
        size="small"
        clearable
        placeholder="工具"
        style="width: 120px"
        @update:model-value="(v) => emit('filter', { tool: v })"
        @clear="emit('reload')"
        @keyup.enter="emit('reload')"
      />
      <el-input
        :model-value="filter.server"
        size="small"
        clearable
        placeholder="服务器/库"
        style="width: 110px"
        @update:model-value="(v) => emit('filter', { server: v })"
        @clear="emit('reload')"
        @keyup.enter="emit('reload')"
      />
      <el-button size="small" type="primary" @click="emit('reload')">查询</el-button>
      <el-button size="small" @click="emit('reload')">刷新</el-button>
      <el-button v-if="liveCount > 0" size="small" type="warning" plain @click="emit('reload')">
        {{ liveCount }} 条新记录
      </el-button>
      <span class="audit-size-pill">{{ storageLabel }}</span>
    </div>
    <div class="audit-toolbar-right">
      <el-button size="small" :loading="exporting" @click="emit('export', 'csv')">导出 CSV</el-button>
      <el-button size="small" :loading="exporting" @click="emit('export', 'jsonl')">导出 JSONL</el-button>
      <span class="audit-hint">保留（天，0=永久）</span>
      <el-input-number
        :model-value="retentionDays"
        :min="0"
        :max="999"
        size="small"
        controls-position="right"
        @update:model-value="(v) => emit('retention', v)"
        @change="emit('save-retention')"
      />
      <el-button size="small" :loading="purging" @click="emit('purge')">立即清理过期</el-button>
    </div>
  </div>
</template>

<script setup>
import { DECISION_OPTIONS } from '../../utils/auditDigest'

// 审计工具条：左过滤、右导出与保留策略。
// 逐字段回抛，由页面写入 filter 再决定是否重查（回车/清空才查，输入过程不查）。
defineProps({
  filter: { type: Object, required: true },
  liveCount: { type: Number, default: 0 },
  storageLabel: { type: String, default: '' },
  retentionDays: { type: Number, default: 90 },
  exporting: { type: Boolean, default: false },
  purging: { type: Boolean, default: false },
})
const emit = defineEmits([
  'filter',
  'reload',
  'export',
  'retention',
  'save-retention',
  'purge',
])
</script>
