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
          <el-button size="small" type="primary" @click="batchDecideAll(true)">
            {{ hasFilter ? '筛选全放' : '全部放行' }}
          </el-button>
          <el-button size="small" type="danger" plain @click="batchDecideAll(false)">
            {{ hasFilter ? '筛选全拒' : '全部拒绝' }}
          </el-button>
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
          <h3 class="block-label">
            待审批 <span class="count-chip">{{ filteredItems.length }}</span>
            <span v-if="hasFilter" class="filter-note">共 {{ items.length }} 条，已筛选</span>
          </h3>
          <div class="approval-filter">
            <el-select v-model="filterRisk" size="small" style="width:118px">
              <el-option label="全部风险" value="all" />
              <el-option label="仅高风险" value="danger" />
              <el-option label="缺 intent" value="nointent" />
              <el-option label="有 intent" value="intent" />
            </el-select>
            <el-select v-model="filterTool" size="small" placeholder="全部工具" style="width:146px">
              <el-option label="全部工具" value="" />
              <el-option v-for="t in toolOptions" :key="t" :label="t" :value="t" />
            </el-select>
            <el-select v-model="filterServer" size="small" placeholder="全部目标" style="width:150px">
              <el-option label="全部目标" value="" />
              <el-option v-for="s in serverOptions" :key="s" :label="s" :value="s" />
            </el-select>
            <el-input
              v-model="filterText"
              size="small"
              clearable
              placeholder="搜索 intent / 摘要"
              style="width:200px"
            />
            <el-button size="small" :disabled="!filteredItems.length" @click="selectFiltered">全选结果</el-button>
            <el-button size="small" :disabled="!selectedIds.length" @click="clearSelection">取消选择</el-button>
          </div>
        </div>
        <el-table
          ref="tableRef"
          :data="filteredItems"
          size="small"
          row-key="id"
          empty-text="没有符合条件的待审批"
          @selection-change="onSelChange"
          @row-click="onRowClick"
          highlight-current-row
          :row-class-name="rowClass"
        >
          <el-table-column type="selection" width="40" />
          <el-table-column label="风险" width="88">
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
              <span class="remain" :class="{ urgent: remainOf(row) < 60 }">{{ fmtRemain(remainOf(row)) }}</span>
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
          <span class="countdown" :class="{ urgent: remainOf(current) < 60 }">
            剩余 {{ fmtRemain(remainOf(current)) }} · 超时自动拒绝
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
        <template v-if="current.pipeline">
          <div class="preview-label">流水线预览（变更标记：绿=新增 / 橙=修改 / 红=删除）</div>
          <PipelinePreview :preview="current.pipeline" />
        </template>
        <template v-else>
          <div class="preview-label">命令 / SQL 预览</div>
          <CodePreview :tool="current.tool" :text="current.preview" :danger="!!current.isDanger" />
        </template>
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
import { computed, onUnmounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import * as App from '../../wailsjs/go/app/App'
import { formatTime } from '../utils/formatTime'
import CodePreview from '../components/CodePreview.vue'
import PipelinePreview from '../components/pipeline/PipelinePreview.vue'

const props = defineProps({ active: { type: Boolean, default: false } })
const emit = defineEmits(['changed'])
const items = ref([])
const selectedIds = ref([])
const current = ref(null)
const contextRows = ref([])
const tableRef = ref(null)
// 倒计时不再靠每秒轮询后端：本地 tick 从 expiresAt 重算，
// 新审批 / 审批结果由 App.vue 的 approval:queued / approval:resolved 事件转发触发 load()
const nowMs = ref(Date.now())
let tickTimer = null
let fallbackTimer = null

// 筛选：风险 / 工具 / 目标 / 关键字。批量操作只作用于筛选结果，避免误放行看不到的项。
const filterRisk = ref('all')
const filterTool = ref('')
const filterServer = ref('')
const filterText = ref('')

const toolOptions = computed(() => [...new Set((items.value || []).map((x) => x.tool).filter(Boolean))].sort())
const serverOptions = computed(() => [...new Set((items.value || []).map((x) => x.server).filter(Boolean))].sort())
const hasFilter = computed(
  () => filterRisk.value !== 'all' || !!filterTool.value || !!filterServer.value || !!filterText.value.trim(),
)

const filteredItems = computed(() => {
  const kw = filterText.value.trim().toLowerCase()
  return (items.value || []).filter((r) => {
    if (filterRisk.value === 'danger' && !r.isDanger) return false
    if (filterRisk.value === 'nointent' && r.intent) return false
    if (filterRisk.value === 'intent' && !r.intent) return false
    if (filterTool.value && r.tool !== filterTool.value) return false
    if (filterServer.value && r.server !== filterServer.value) return false
    if (kw) {
      const hay = [r.tool, r.intent, r.summary, r.preview, r.server, r.toolDesc].filter(Boolean).join(' ').toLowerCase()
      if (!hay.includes(kw)) return false
    }
    return true
  })
})

function remainOf(row) {
  const t = Date.parse(row?.expiresAt || '')
  if (!Number.isFinite(t)) return Math.max(0, Number(row?.remainingSecs) || 0)
  return Math.max(0, Math.round((t - nowMs.value) / 1000))
}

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
  if (remainOf(row) < 60) cls.push('row-urgent')
  if (current.value?.id === row.id) cls.push('row-current')
  return cls.join(' ')
}

function onSelChange(rows) {
  selectedIds.value = (rows || []).map((r) => r.id)
}

function selectFiltered() {
  const tbl = tableRef.value
  if (!tbl) return
  tbl.clearSelection()
  for (const row of filteredItems.value) tbl.toggleRowSelection(row, true)
}

function clearSelection() {
  tableRef.value?.clearSelection()
  selectedIds.value = []
}

// 筛选条件变化后丢弃旧选择，避免批量操作命中已经隐藏的行
watch([filterRisk, filterTool, filterServer, filterText], () => clearSelection())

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
  await tryFocusPending()
}

// 从概览跳转过来时选中指定审批。审批可能已超时/被其他窗口处理，
// 找不到就留在列表页，不弹错误
let pendingFocusId = ''

function focusApproval(id) {
  const key = String(id || '')
  if (!key) return
  const hit = (items.value || []).find((x) => x.id === key)
  if (hit) {
    onRowClick(hit)
    return
  }
  // 切页时列表可能还没加载完，记下来由 load 结束后补选
  pendingFocusId = key
  load()
}

async function tryFocusPending() {
  const id = pendingFocusId
  if (!id) return
  pendingFocusId = ''
  const hit = (items.value || []).find((x) => x.id === id)
  if (hit) await onRowClick(hit)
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
    ElMessage.error(friendlyError(e, '审批失败'))
  }
}

// 批量审批结果：部分项可能已被其他窗口处理或已超时，逐条统计而不是整批失败
function reportBatch(res, allow) {
  const verb = allow ? '放行' : '拒绝'
  const ok = Number(res?.resolved) || 0
  const fail = Number(res?.failed) || 0
  if (!fail) {
    ElMessage.success(`已${verb} ${ok} 条`)
    return
  }
  const detail = res?.errors?.length ? `（${friendlyError(res.errors[0])}）` : ''
  if (ok > 0) ElMessage.warning(`已${verb} ${ok} 条，${fail} 条未处理${detail}`)
  else ElMessage.error(`${fail} 条均未处理${detail}`)
}

// 批量放行前确认，高风险项单独点名
async function confirmBatch(ids, allow, scope) {
  if (allow) {
    const danger = (items.value || []).filter((x) => ids.includes(x.id) && x.isDanger).length
    const msg = danger
      ? `${scope}共 ${ids.length} 条，其中高风险 ${danger} 条，确认全部放行？`
      : `${scope}共 ${ids.length} 条，确认全部放行？`
    try {
      await ElMessageBox.confirm(msg, '批量放行', { type: danger ? 'warning' : 'info' })
    } catch {
      return false
    }
  }
  return true
}

async function batchDecide(allow) {
  const ids = [...selectedIds.value]
  if (!ids.length) return
  if (!(await confirmBatch(ids, allow, '选中'))) return
  let reason = ''
  if (!allow) {
    try {
      reason = await promptReject()
    } catch {
      return
    }
  }
  try {
    const res = await App.ResolveMCPApprovalBatch(ids, allow, reason)
    reportBatch(res, allow)
    clearSelection()
    await load()
  } catch (e) {
    ElMessage.error(friendlyError(e, '批量审批失败'))
  }
}

async function batchDecideAll(allow) {
  const ids = filteredItems.value.map((x) => x.id)
  if (!ids.length) return
  if (!(await confirmBatch(ids, allow, hasFilter.value ? '筛选结果' : '全部待审批'))) return
  let reason = ''
  if (!allow) {
    try {
      reason = await promptReject()
    } catch {
      return
    }
  }
  try {
    const res = await App.ResolveMCPApprovalBatch(ids, allow, reason)
    reportBatch(res, allow)
    clearSelection()
    await load()
  } catch (e) {
    ElMessage.error(friendlyError(e, '批量审批失败'))
  }
}

// 切到审批页时拉一次快照；之后靠事件刷新，30s 低频兜底防止事件丢失后一直显示旧条目
function stopTimers() {
  if (tickTimer) { clearInterval(tickTimer); tickTimer = null }
  if (fallbackTimer) { clearInterval(fallbackTimer); fallbackTimer = null }
}

watch(() => props.active, (v) => {
  stopTimers()
  if (!v) return
  nowMs.value = Date.now()
  load()
  tickTimer = setInterval(() => { nowMs.value = Date.now() }, 1000)
  fallbackTimer = setInterval(() => { if (props.active) load() }, 30000)
}, { immediate: true })

onUnmounted(stopTimers)
defineExpose({ load, focusApproval })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: transparent; color: var(--app-text); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); }
.panel-head {
  margin-bottom: 10px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}
.approval-filter { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.filter-note { font-size: 11.5px; font-weight: 400; color: var(--app-text-muted); }
.badge {
  display: inline-flex; align-items: center; height: 20px; padding: 0 8px; border-radius: var(--r-full);
  font-size: var(--fs-micro); font-weight: 600; background: var(--surface-2); color: var(--muted); border: 1px solid var(--hairline);
  white-space: nowrap;
}
.badge.danger {
  background: color-mix(in oklch, var(--danger) 14%, transparent);
  color: var(--danger);
  border-color: color-mix(in oklch, var(--danger) 32%, transparent);
}
.badge.approved, .badge.auto { color: var(--accent); }
.badge.denied, .badge.blocked { color: var(--danger); }
.remain { font-variant-numeric: tabular-nums; font-size: var(--fs-sm); color: var(--muted); }
.remain.urgent { color: var(--danger); font-weight: 600; }
.detail-card { border-left: 3px solid var(--accent); }
.detail-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; flex-wrap: wrap; }
.countdown { font-size: var(--fs-sm); color: var(--muted); font-variant-numeric: tabular-nums; }
.countdown.urgent { color: var(--danger); font-weight: 600; }
.meta-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 8px 16px; margin-bottom: 10px; font-size: 13px; }
.mk { color: var(--app-text-muted); margin-right: 8px; }
.intent-banner {
  display: flex; align-items: flex-start; gap: 10px; margin: 0 0 12px;
  padding: 10px 12px; border-radius: var(--app-radius-md);
  background: color-mix(in srgb, var(--app-accent-color) 10%, var(--app-inset-bg));
  border: 1px solid color-mix(in srgb, var(--app-accent-color) 28%, var(--app-border));
}
.intent-banner.missing {
  background: color-mix(in oklch, var(--warning) 12%, var(--surface-2));
  border-color: color-mix(in oklch, var(--warning) 35%, var(--hairline));
}
.intent-label {
  flex-shrink: 0; font-size: 11px; font-weight: 700; color: var(--app-accent-color);
  text-transform: uppercase; letter-spacing: 0.02em; padding-top: 1px;
}
.intent-banner.missing .intent-label { color: var(--warning); }
.intent-text { font-size: 14px; font-weight: 600; line-height: 1.4; color: var(--app-text); }
.intent-cell { font-weight: 600; color: var(--app-text); }
.intent-missing { color: var(--warning); font-size: var(--fs-sm); }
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
.diff { border-left: 3px solid var(--accent); padding-left: 12px; }
.diff.danger { border-left-color: var(--danger); }
.params-collapse { margin-top: 8px; }
.ctx-block { margin-top: 12px; }
.ctx-list { list-style: none; margin: 0; padding: 0; font-size: 12px; }
.ctx-list li { display: flex; gap: 8px; align-items: center; padding: 4px 0; border-bottom: 1px solid var(--app-border); }
.ctx-time { color: var(--app-text-muted); width: 160px; flex-shrink: 0; }
.ctx-tool { flex: 1; font-family: ui-monospace, monospace; }
.detail-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 14px; }
:deep(.row-danger) { --el-table-tr-bg-color: color-mix(in oklch, var(--danger) 6%, transparent); }
:deep(.row-urgent td .remain) { color: var(--warning); font-weight: 600; }
</style>
