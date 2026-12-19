<template>
  <el-tab-pane :label="`运行历史（${runs.length}）`" name="history">
    <section class="app-card">
      <div class="hist-filter">
        <el-select v-model="status" size="small" style="width: 118px">
          <el-option label="全部状态" value="all" />
          <el-option label="成功" value="success" />
          <el-option label="失败" value="failed" />
          <el-option label="运行中" value="running" />
          <el-option label="待确认" value="waiting" />
          <el-option label="已取消" value="cancelled" />
          <el-option label="已跳过" value="skipped" />
        </el-select>
        <el-select v-model="trigger" size="small" style="width: 110px">
          <el-option label="全部来源" value="all" />
          <el-option label="界面" value="ui" />
          <el-option label="AI" value="mcp" />
          <el-option label="定时" value="schedule" />
          <el-option label="补跑" value="catchup" />
        </el-select>
        <el-select v-model="range" size="small" style="width: 118px">
          <el-option label="全部时间" value="all" />
          <el-option label="今天" value="today" />
          <el-option label="近 7 天" value="7d" />
          <el-option label="近 30 天" value="30d" />
        </el-select>
        <el-input v-model="text" size="small" clearable placeholder="流水线 / 运行 ID / 错误" style="width: 200px" />
        <span class="pl-hint">{{ rows.length }} / {{ runs.length }} 条</span>
        <el-button size="small" text @click="emit('reset-filter')">重置</el-button>
      </div>

      <el-table :data="rows" size="small" empty-text="没有符合条件的运行记录" @row-click="(row) => emit('open-run', row)">
        <el-table-column label="状态" width="86">
          <template #default="{ row }">
            <el-tag size="small" :type="statusMeta(row.status).type" effect="light">
              {{ statusMeta(row.status).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="流水线" prop="pipelineName" min-width="150" show-overflow-tooltip />
        <el-table-column label="运行" width="110">
          <template #default="{ row }">
            <span class="pl-mono">#{{ row.id.slice(-8) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="来源" width="76">
          <template #default="{ row }">{{ triggerLabel(row.trigger) }}</template>
        </el-table-column>
        <el-table-column label="变量" width="90">
          <template #default="{ row }">
            <el-tooltip
              v-if="row.overriddenVars?.length"
              :content="`本次运行覆盖：${row.overriddenVars.join('、')}`"
              placement="top"
            >
              <span class="pl-var-chip">覆盖 {{ row.overriddenVars.length }} 项</span>
            </el-tooltip>
            <span v-else class="pl-muted">—</span>
          </template>
        </el-table-column>
        <el-table-column label="开始时间" width="180">
          <template #default="{ row }">{{ fmtTime(row.startedAt) }}</template>
        </el-table-column>
        <el-table-column label="结果" min-width="140" show-overflow-tooltip>
          <template #default="{ row }">
            <span :class="{ 'pl-err': row.status === 'failed' }" :title="row.error || ''">
              {{ row.error ? friendlyError(row.error) : '—' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="" width="136" fixed="right">
          <template #default="{ row }">
            <template v-if="row.status === 'failed' || row.status === 'cancelled'">
              <el-button text size="small" type="primary" @click.stop="emit('resume', row)">续跑</el-button>
              <el-button text size="small" type="warning" @click.stop="emit('review', row)">复盘</el-button>
            </template>
          </template>
        </el-table-column>
      </el-table>
    </section>
  </el-tab-pane>
</template>

<script setup>
import { statusMeta } from '../../utils/pipelineModel'
import { triggerLabel } from '../../utils/pipelineRuns'
import { friendlyError } from '../../utils/errorMessage'

defineProps({
  /** 全部运行摘要（用于计数） */
  runs: { type: Array, default: () => [] },
  /** 筛选后的行 */
  rows: { type: Array, default: () => [] },
  fmtTime: { type: Function, required: true },
})

// 筛选条件全部双向绑定回页面：组件不留自己的副本，避免与「重置」打架
const status = defineModel('status', { type: String, default: 'all' })
const trigger = defineModel('trigger', { type: String, default: 'all' })
const range = defineModel('range', { type: String, default: 'all' })
const text = defineModel('text', { type: String, default: '' })

const emit = defineEmits(['reset-filter', 'open-run', 'review', 'resume'])

// 组件名用于 devtools 与错误栈定位，避免只显示匿名组件
</script>

<style scoped>
.hist-filter {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 10px;
}
.pl-hint {
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.pl-muted {
  color: var(--app-text-muted);
}
.pl-mono {
  font-family: var(--app-font-mono, ui-monospace, monospace);
}
.pl-err {
  color: var(--danger);
}
.pl-var-chip {
  font-size: 10px;
  font-weight: 600;
  padding: 0 6px;
  border-radius: 9px;
  color: var(--warning);
  background: color-mix(in oklch, var(--warning) 14%, transparent);
  border: 1px solid color-mix(in oklch, var(--warning) 36%, transparent);
}
</style>
