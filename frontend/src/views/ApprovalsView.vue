<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">审批</h2>
          <p class="page-desc">AI 操作待人确认 · 超时自动拒绝 · 拒绝可填批注</p>
        </div>
        <div class="head-actions" v-if="items.length">
          <el-button size="small" type="primary" plain :disabled="!selectedIds.length" @click="batchDecide(true)">
            选中放行 ({{ selectedIds.length }})
          </el-button>
          <el-button size="small" type="danger" plain :disabled="!selectedIds.length" @click="batchDecide(false)">
            选中拒绝
          </el-button>
          <el-button size="small" type="primary" @click="batchDecideAll(true)">全部放行</el-button>
          <el-button size="small" type="danger" plain @click="batchDecideAll(false)">全部拒绝</el-button>
        </div>
      </div>
    </header>
    <div class="page-scroll">
      <div v-if="!items.length" class="app-empty">
        <div class="app-empty-title">暂无待审批</div>
        <div class="app-empty-desc">策略要求审批的工具调用会出现在这里（ssh_exec / db_exec 等）</div>
      </div>

      <section v-else class="app-card">
        <div class="panel-head">
          <h3 class="block-label">待审批 <span class="count-chip">{{ items.length }}</span></h3>
        </div>
        <el-table
          :data="items"
          size="small"
          row-key="id"
          @selection-change="onSelChange"
          @row-click="onRowClick"
          highlight-current-row
          :row-class-name="rowClass"
        >
          <el-table-column type="selection" width="40" />
          <el-table-column label="风险" width="70">
            <template #default="{ row }">
              <span v-if="row.isDanger" class="badge danger">高风险</span>
              <span v-else class="badge">普通</span>
            </template>
          </el-table-column>
          <el-table-column prop="tool" label="工具" width="120" />
          <el-table-column label="目的 intent" min-width="160" show-overflow-tooltip>
            <template #default="{ row }">
              <span v-if="row.intent" class="intent-cell">{{ row.intent }}</span>
              <span v-else class="intent-missing">未填写</span>
            </template>
          </el-table-column>
          <el-table-column label="说明" min-width="120" show-overflow-tooltip>
            <template #default="{ row }">{{ row.toolDesc || row.reason || '—' }}</template>
          </el-table-column>
          <el-table-column prop="server" label="目标" width="110" show-overflow-tooltip />
          <el-table-column label="摘要" min-width="180" show-overflow-tooltip>
            <template #default="{ row }">{{ row.summary || row.preview }}</template>
          </el-table-column>
          <el-table-column label="剩余" width="80">
            <template #default="{ row }">
              <span class="remain" :class="{ urgent: row.remainingSecs < 60 }">{{ fmtRemain(row.remainingSecs) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="150" fixed="right">
            <template #default="{ row }">
              <el-button text size="small" type="primary" @click.stop="resolve(row.id, true)">放行</el-button>
              <el-button text size="small" type="danger" @click.stop="resolve(row.id, false)">拒绝</el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>

      <section v-if="current" class="app-card detail-card">
        <div class="detail-head">
          <h3 class="block-label" style="margin:0">详情</h3>
          <span class="countdown" :class="{ urgent: current.remainingSecs < 60 }">
            剩余 {{ fmtRemain(current.remainingSecs) }} · 超时自动拒绝
          </span>
        </div>
        <div class="meta-grid">
          <div><span class="mk">时间</span>{{ formatTime(current.createdAt) }}</div>
          <div><span class="mk">工具</span><code>{{ current.tool }}</code></div>
          <div><span class="mk">目标</span><code>{{ current.server || '—' }}</code></div>
          <div><span class="mk">来源</span>{{ current.source || 'MCP' }}</div>
        </div>
        <div class="intent-banner" :class="{ missing: !current.intent }">
          <span class="intent-label">目的 intent</span>
          <span class="intent-text">{{ current.intent || '（未填写 — 改动型应被拒绝）' }}</span>
        </div>
        <p v-if="current.reason" class="reason">{{ current.reason }}</p>
        <div class="preview-label">命令 / SQL 预览</div>
        <CodePreview :tool="current.tool" :text="current.preview" :danger="!!current.isDanger" />
        <el-collapse v-if="current.paramsJson" class="params-collapse">
          <el-collapse-item title="参数（已脱敏）" name="params">
            <pre class="mono pre">{{ prettyJson(current.paramsJson) }}</pre>
          </el-collapse-item>
        </el-collapse>
        <div v-if="contextRows.length" class="ctx-block">
          <div class="preview-label">该目标最近审计</div>
          <ul class="ctx-list">
            <li v-for="r in contextRows" :key="r.id || (r.time + r.tool)">
              <span class="ctx-time">{{ formatTime(r.time) }}</span>
              <span class="ctx-tool">{{ r.tool }}</span>
              <span class="badge" :class="r.decision">{{ r.decision || '—' }}</span>
            </li>
          </ul>
        </div>
        <div class="detail-actions">
          <el-button type="danger" plain @click="resolve(current.id, false)">拒绝</el-button>
          <el-button type="primary" @click="resolve(current.id, true)">放行</el-button>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import { onUnmounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '../../wailsjs/go/app/App'
import { formatTime } from '../utils/formatTime'
import CodePreview from '../components/CodePreview.vue'

const props = defineProps({ active: { type: Boolean, default: false } })
const emit = defineEmits(['changed'])
const items = ref([])
const selectedIds = ref([])
const current = ref(null)
const contextRows = ref([])
let timer = null

function fmtRemain(sec) {
  const s = Math.max(0, Number(sec) || 0)
  const m = Math.floor(s / 60)
  const r = s % 60
  return `${m}:${String(r).padStart(2, '0')}`
}

function prettyJson(raw) {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw || ''
  }
}

function rowClass({ row }) {
  const cls = []
  if (row.isDanger) cls.push('row-danger')
  if (row.remainingSecs < 60) cls.push('row-urgent')
  if (current.value?.id === row.id) cls.push('row-current')
  return cls.join(' ')
}

function onSelChange(rows) {
  selectedIds.value = (rows || []).map((r) => r.id)
}

async function onRowClick(row) {
  current.value = row
  contextRows.value = []
  if (row?.server) {
    try {
      contextRows.value = (await App.GetMCPApprovalContext(row.server)) || []
    } catch {
      contextRows.value = []
    }
  }
}

async function load() {
  items.value = (await App.ListMCPApprovals()) || []
  emit('changed', items.value.length)
  if (current.value) {
    const still = items.value.find((x) => x.id === current.value.id)
    if (still) {
      current.value = still
    } else {
      current.value = items.value[0] || null
      if (current.value) await onRowClick(current.value)
      else contextRows.value = []
    }
  } else if (items.value.length) {
    await onRowClick(items.value[0])
  }
}

async function promptReject() {
  const { value } = await ElMessageBox.prompt('拒绝原因（可选批注，写入审计并返回调用方）', '拒绝操作', {
    confirmButtonText: '确认拒绝',
    cancelButtonText: '取消',
    inputPlaceholder: '例如：范围过大 / 应先只读确认',
    inputType: 'textarea',
  })
  return (value || '').trim() || '用户拒绝'
}

async function resolve(id, allow) {
  let reason = ''
  if (!allow) {
    try {
      reason = await promptReject()
    } catch {
      return
    }
  }
  try {
    await App.ResolveMCPApproval(id, allow, reason)
    ElMessage.success(allow ? '已放行' : '已拒绝')
    await load()
  } catch (e) {
    ElMessage.error(String(e?.message || e || '审批失败'))
  }
}

async function batchDecide(allow) {
  const ids = [...selectedIds.value]
  if (!ids.length) return
  let reason = ''
  if (!allow) {
    try {
      reason = await promptReject()
    } catch {
      return
    }
  }
  try {
    await App.ResolveMCPApprovalBatch(ids, allow, reason)
    ElMessage.success(allow ? `已放行 ${ids.length} 条` : `已拒绝 ${ids.length} 条`)
    selectedIds.value = []
    await load()
  } catch (e) {
    ElMessage.error(String(e?.message || e || '批量审批失败'))
  }
}

async function batchDecideAll(allow) {
  const ids = items.value.map((x) => x.id)
  if (!ids.length) return
  try {
    await ElMessageBox.confirm(
      allow ? `确认放行全部 ${ids.length} 条？` : `确认拒绝全部 ${ids.length} 条？`,
      allow ? '全部放行' : '全部拒绝',
      { type: allow ? 'warning' : 'warning' },
    )
  } catch {
    return
  }
  let reason = ''
  if (!allow) {
    try {
      reason = await promptReject()
    } catch {
      return
    }
  }
  try {
    await App.ResolveMCPApprovalBatch(ids, allow, reason)
    ElMessage.success(allow ? '已全部放行' : '已全部拒绝')
    selectedIds.value = []
    await load()
  } catch (e) {
    ElMessage.error(String(e?.message || e || '批量审批失败'))
  }
}

watch(() => props.active, (v) => {
  if (timer) { clearInterval(timer); timer = null }
  if (v) {
    load()
    timer = setInterval(load, 1000)
  }
}, { immediate: true })

onUnmounted(() => { if (timer) clearInterval(timer) })
defineExpose({ load })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: var(--app-bg); color: var(--app-text); }
.page-head { padding: var(--app-space-panel-head); border-bottom: 1px solid var(--app-border); background: var(--app-panel-bg); }
.head-row { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; flex-wrap: wrap; }
.head-actions { display: flex; flex-wrap: wrap; gap: 6px; }
.hub-main-title { margin: 0; font-size: 15px; font-weight: 600; }
.page-desc { margin: 6px 0 0; font-size: 12px; color: var(--app-text-muted); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); }
.app-card {
  background: var(--app-panel-bg);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-panel);
  padding: 14px 16px;
  margin-bottom: 12px;
  box-shadow: var(--app-surface-shadow);
}
.panel-head { margin-bottom: 10px; }
.block-label { margin: 0; font-size: 13px; font-weight: 600; display: flex; align-items: center; gap: 8px; }
.count-chip {
  display: inline-flex; align-items: center; height: 20px; padding: 0 8px; border-radius: 999px;
  font-size: 11px; font-weight: 700; background: color-mix(in srgb, var(--app-accent-color) 14%, transparent);
  color: var(--app-accent-color); border: 1px solid color-mix(in srgb, var(--app-accent-color) 30%, var(--app-border));
}
.badge {
  display: inline-flex; align-items: center; height: 20px; padding: 0 8px; border-radius: 999px;
  font-size: 10px; font-weight: 700; background: var(--app-bg); color: var(--app-text-muted); border: 1px solid var(--app-border);
}
.badge.danger { background: #dc2626; color: #fff; border-color: #dc2626; }
.badge.approved, .badge.auto { color: #16a34a; }
.badge.denied, .badge.blocked { color: #ef4444; }
.remain { font-variant-numeric: tabular-nums; font-size: 12px; color: var(--app-text-muted); }
.remain.urgent { color: #d97706; font-weight: 600; }
.detail-card { border-left: 3px solid var(--app-accent-color, #3b82f6); }
.detail-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; flex-wrap: wrap; }
.countdown { font-size: 12px; color: var(--app-text-muted); font-variant-numeric: tabular-nums; }
.countdown.urgent { color: #d97706; font-weight: 600; }
.meta-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px 16px; margin-bottom: 10px; font-size: 13px; }
.mk { color: var(--app-text-muted); margin-right: 8px; }
.intent-banner {
  display: flex; align-items: flex-start; gap: 10px; margin: 0 0 12px;
  padding: 10px 12px; border-radius: var(--app-radius-md);
  background: color-mix(in srgb, var(--app-accent-color) 10%, var(--app-inset-bg));
  border: 1px solid color-mix(in srgb, var(--app-accent-color) 28%, var(--app-border));
}
.intent-banner.missing {
  background: color-mix(in srgb, #d97706 12%, var(--app-inset-bg));
  border-color: color-mix(in srgb, #d97706 35%, var(--app-border));
}
.intent-label {
  flex-shrink: 0; font-size: 11px; font-weight: 700; color: var(--app-accent-color);
  text-transform: uppercase; letter-spacing: 0.02em; padding-top: 1px;
}
.intent-banner.missing .intent-label { color: #d97706; }
.intent-text { font-size: 14px; font-weight: 600; line-height: 1.4; color: var(--app-text); }
.intent-cell { font-weight: 600; color: var(--app-text); }
.intent-missing { color: #d97706; font-size: 12px; }
.reason { margin: 0 0 10px; font-size: 13px; color: var(--el-color-warning); }
.preview-label { font-size: 11px; color: var(--app-text-muted); margin-bottom: 4px; }
.mono { font-family: var(--app-font-mono, ui-monospace, Menlo, monospace); font-size: 12px; }
.pre {
  background: var(--app-inset-bg);
  padding: 10px;
  border-radius: var(--app-radius-md);
  white-space: pre-wrap;
  word-break: break-word;
  margin: 0;
  max-height: 220px;
  overflow: auto;
}
.diff { border-left: 3px solid var(--app-accent-color, #3b82f6); padding-left: 12px; }
.diff.danger { border-left-color: #dc2626; }
.params-collapse { margin-top: 8px; }
.ctx-block { margin-top: 12px; }
.ctx-list { list-style: none; margin: 0; padding: 0; font-size: 12px; }
.ctx-list li { display: flex; gap: 8px; align-items: center; padding: 4px 0; border-bottom: 1px solid var(--app-border); }
.ctx-time { color: var(--app-text-muted); width: 160px; flex-shrink: 0; }
.ctx-tool { flex: 1; font-family: ui-monospace, monospace; }
.detail-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 14px; }
.app-empty { text-align: center; padding: 48px 16px; color: var(--app-text-muted); }
.app-empty-title { font-size: 14px; font-weight: 600; color: var(--app-text); margin-bottom: 6px; }
.app-empty-desc { font-size: 12px; }
:deep(.row-danger) { --el-table-tr-bg-color: color-mix(in srgb, #dc2626 6%, transparent); }
:deep(.row-urgent td .remain) { color: #d97706; font-weight: 600; }
</style>
