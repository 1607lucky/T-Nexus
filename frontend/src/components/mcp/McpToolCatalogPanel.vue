<template>
  <section class="app-card">
    <div class="section-bar">
      <div>
        <h3 class="block-label" style="margin:0">AI 可用工具</h3>
        <p class="section-hint" style="margin:4px 0 0">
          风险档与 MCP tool annotations 同源：只读可自动放行；改动型一律人工审批且必须填 intent。
        </p>
      </div>
      <div class="row" style="gap:8px">
        <el-input
          :model-value="keyword"
          size="small"
          clearable
          placeholder="搜索工具"
          style="width:150px"
          @update:model-value="(v) => emit('update:keyword', v)"
        />
        <el-select :model-value="kind" size="small" style="width:110px" @change="(v) => emit('update:kind', v)">
          <el-option label="全部" value="" />
          <el-option label="只读" value="readonly" />
          <el-option label="改动" value="mutating" />
          <el-option label="元工具" value="meta" />
        </el-select>
        <span class="size-pill">{{ filtered.length }} / {{ total }}</span>
      </div>
    </div>
    <el-table :data="filtered" size="small" style="width:100%" max-height="460" empty-text="暂无工具">
      <el-table-column label="工具" min-width="200">
        <template #default="{ row }">
          <div class="tool-cell">
            <code class="mono">{{ row.name }}</code>
            <span class="tool-title">{{ row.title }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="风险档" width="96">
        <template #default="{ row }">
          <span class="kbadge" :class="row.kind">{{ kindLabel(row.kind) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="作用域" width="92">
        <template #default="{ row }">{{ scopeLabel(row.scope) }}</template>
      </el-table-column>
      <el-table-column label="说明" min-width="260" show-overflow-tooltip>
        <template #default="{ row }"><span class="tool-desc">{{ row.description }}</span></template>
      </el-table-column>
    </el-table>
  </section>

  <section class="app-card" style="margin-top:12px">
    <div class="section-bar">
      <div>
        <h3 class="block-label" style="margin:0">提示词模板</h3>
        <p class="section-hint" style="margin:4px 0 0">
          MCP Prompts：客户端「提示词」面板里可直接选用；模板只负责把任务说清楚，命令仍按当前策略走工具与审批。
        </p>
      </div>
      <span class="size-pill">{{ prompts.length }} 个</span>
    </div>
    <el-table :data="prompts" size="small" style="width:100%" empty-text="暂无提示词">
      <el-table-column label="提示词" min-width="200">
        <template #default="{ row }">
          <div class="tool-cell">
            <code class="mono">{{ row.name }}</code>
            <span class="tool-title">{{ row.title }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="参数" width="200">
        <template #default="{ row }">
          <span class="tool-desc">{{ (row.arguments || []).join(' / ') || '—' }}</span>
        </template>
      </el-table-column>
      <el-table-column label="说明" min-width="260" show-overflow-tooltip>
        <template #default="{ row }"><span class="tool-desc">{{ row.description }}</span></template>
      </el-table-column>
    </el-table>
  </section>
</template>

<script setup>
import { kindLabel, scopeLabel } from '../../utils/mcpCatalog'

// 工具目录与提示词模板：只读浏览。过滤结果由页面用 filterTools() 算好传下来，
// 组件只管受控输入（关键字/风险档回抛）。
defineProps({
  filtered: { type: Array, default: () => [] },
  total: { type: Number, default: 0 },
  prompts: { type: Array, default: () => [] },
  keyword: { type: String, default: '' },
  kind: { type: String, default: '' },
})
const emit = defineEmits(['update:keyword', 'update:kind'])
</script>
