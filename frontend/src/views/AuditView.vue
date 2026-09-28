<template>
  <div class="view-page">
    <header class="page-head">
      <h2 class="hub-main-title">审计</h2>
      <p class="page-desc">MCP 调用记录（已脱敏），最新在前</p>
    </header>
    <div class="page-scroll">
      <div class="toolbar">
        <div class="toolbar-left">
          <el-input v-model="filter.keyword" size="small" clearable placeholder="关键词" style="width:140px" @clear="reload" @keyup.enter="reload" />
          <el-select v-model="filter.decision" size="small" clearable placeholder="决策" style="width:110px" @change="reload">
            <el-option label="auto" value="auto" />
            <el-option label="approved" value="approved" />
            <el-option label="denied" value="denied" />
            <el-option label="blocked" value="blocked" />
            <el-option label="cancelled" value="cancelled" />
          </el-select>
          <el-input v-model="filter.tool" size="small" clearable placeholder="工具" style="width:120px" @clear="reload" @keyup.enter="reload" />
          <el-input v-model="filter.server" size="small" clearable placeholder="服务器/库" style="width:110px" @clear="reload" @keyup.enter="reload" />
          <el-button size="small" type="primary" @click="reload">查询</el-button>
          <el-button size="small" @click="load">刷新</el-button>
          <span class="size-pill">{{ storageLabel }}</span>
        </div>
        <div class="toolbar-right">
          <el-button size="small" @click="exportAudit('csv')">导出 CSV</el-button>
          <el-button size="small" @click="exportAudit('jsonl')">导出 JSONL</el-button>
          <span class="hint">保留（天，0=永久）</span>
          <el-input-number
            v-model="retentionDays"
            :min="0"
            :max="999"
            size="small"
            controls-position="right"
            @change="saveRetention"
          />
          <el-button size="small" @click="purgeNow">立即清理过期</el-button>
        </div>
      </div>
      <section class="app-card">
        <el-table
          :data="rows"
          size="small"
          empty-text="暂无审计"
          :row-key="rowKey"
          :expand-row-keys="expandedKeys"
          @row-click="onRowClick"
          @expand-change="onExpandChange"
        >
          <el-table-column type="expand">
            <template #default="{ row }">
              <div class="expand">
                <div class="meta-grid">
                  <div><span class="mk">ID</span><code>{{ row.id || '—' }}</code></div>
                  <div><span class="mk">来源</span>{{ row.source || '—' }}</div>
                  <div><span class="mk">调用方</span>{{ row.caller || '—' }}</div>
                  <div><span class="mk">耗时</span>{{ row.ms != null ? row.ms + ' ms' : '—' }}</div>
                  <div class="span-2"><span class="mk">原因</span>{{ row.reason || '—' }}</div>
                  <div v-if="row.sensitiveIds?.length" class="span-2">
                    <span class="mk">敏感库</span>
                    <code v-for="sid in row.sensitiveIds" :key="sid" class="sid">{{ sid }}</code>
                  </div>
                </div>
                <div class="block">
                  <div class="block-head">
                    <b>参数</b>
                    <el-button text size="small" @click.stop="copyText(row.params)">复制</el-button>
                  </div>
                  <pre class="mono">{{ pretty(row.params) || '—' }}</pre>
                </div>
                <div class="block">
                  <div class="block-head">
                    <b>结果</b>
                    <el-button text size="small" @click.stop="copyText(row.result)">复制</el-button>
                  </div>
                  <pre class="mono">{{ pretty(row.result) || '—' }}</pre>
                </div>
              </div>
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
              <span class="badge" :class="norm(row.decision)">{{ decisionLabel(row.decision) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="结果" min-width="160" show-overflow-tooltip>
            <template #default="{ row }"><span class="result-text">{{ resultPreview(row) }}</span></template>
          </el-table-column>
        </el-table>
        <div class="pager">
          <el-pagination
            v-model:current-page="page"
            v-model:page-size="pageSize"
            :page-sizes="[50, 100, 200]"
            layout="total, sizes, prev, pager, next"
            :total="totalApprox"
            small
            @current-change="load"
            @size-change="onPageSize"
          />
        </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import * as App from '../../wailsjs/go/app/App'
import { formatTime } from '../utils/formatTime'

const props = defineProps({ active: { type: Boolean, default: false } })
const rows = ref([])
const retentionDays = ref(90)
const storage = ref({ entries: 0, bytes: 0 })
const page = ref(1)
const pageSize = ref(100)
const filter = reactive({ keyword: '', decision: '', tool: '', server: '' })
const expandedKeys = ref([])

const storageLabel = computed(() => {
  const n = Number(storage.value?.entries || 0)
  const b = Number(storage.value?.bytes || 0)
  return `${n.toLocaleString()} 条 · ${formatBytes(b)}`
})

const totalApprox = computed(() => Number(storage.value?.entries || rows.value.length || 0))

function formatBytes(n) {
  const v = Number(n) || 0
  if (v < 1024) return `${v} B`
  if (v < 1024 * 1024) return `${(v / 1024).toFixed(1)} KB`
  if (v < 1024 * 1024 * 1024) return `${(v / (1024 * 1024)).toFixed(2)} MB`
  return `${(v / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

const norm = (d) => ({
  success: 'auto', auto: 'auto', approved: 'approved', manual: 'approved',
  denied: 'denied', rejected: 'denied', error: 'denied', timeout: 'denied',
  blocked: 'blocked', cancelled: 'cancelled', pending: 'cancelled', approval: 'cancelled',
}[d] || d)

const decisionLabel = (d) => ({
  auto: 'auto',
  approved: 'approved',
  denied: 'denied',
  blocked: 'blocked',
  cancelled: 'cancelled',
}[norm(d)] || d || '—')

function resultPreview(row) {
  const r = String(row?.result || '').replace(/\s+/g, ' ').trim()
  if (!r) return '—'
  return r.length <= 48 ? r : `${r.slice(0, 48)}…`
}

function pretty(s) {
  const raw = String(s || '').trim()
  if (!raw) return ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

function rowKey(row) {
  return row?.id || `${row?.time || ''}|${row?.tool || ''}|${row?.server || ''}`
}

function onRowClick(row) {
  const key = rowKey(row)
  if (!key) return
  const i = expandedKeys.value.indexOf(key)
  expandedKeys.value = i >= 0 ? [] : [key]
}

function onExpandChange(row, expandedRows) {
  expandedKeys.value = (expandedRows || []).map((r) => rowKey(r)).filter(Boolean)
}

async function copyText(text) {
  const t = String(text || '')
  if (!t) {
    ElMessage.info('无可复制内容')
    return
  }
  try {
    await navigator.clipboard.writeText(t)
    ElMessage.success('已复制')
  } catch {
    ElMessage.warning('复制失败')
  }
}

function buildFilter() {
  return {
    keyword: filter.keyword || '',
    decision: filter.decision || '',
    tool: filter.tool || '',
    server: filter.server || '',
    limit: pageSize.value,
    offset: (page.value - 1) * pageSize.value,
  }
}

async function load() {
  try {
    if (App.QueryMCPAuditFiltered) {
      rows.value = await App.QueryMCPAuditFiltered(buildFilter())
    } else {
      rows.value = await App.QueryMCPAudit(pageSize.value)
    }
  } catch {
    rows.value = await App.QueryMCPAudit(pageSize.value)
  }
  try {
    storage.value = await App.GetMCPAuditStorage() || { entries: 0, bytes: 0 }
  } catch {
    storage.value = { entries: rows.value?.length || 0, bytes: 0 }
  }
  const s = await App.GetMCPSettings()
  retentionDays.value = s.auditRetentionDays ?? 90
}

function reload() {
  page.value = 1
  expandedKeys.value = []
  load()
}

function onPageSize() {
  page.value = 1
  expandedKeys.value = []
  load()
}

async function exportAudit(format) {
  try {
    const path = await App.ExportMCPAudit(format, {
      keyword: filter.keyword || '',
      decision: filter.decision || '',
      tool: filter.tool || '',
      server: filter.server || '',
      limit: 5000,
    })
    if (path) ElMessage.success(`已导出：${path}`)
  } catch (e) {
    if (e?.message && e.message !== '已取消') ElMessage.error(String(e?.message || e))
  }
}

async function saveRetention() {
  const cur = await App.GetMCPSettings()
  await App.SaveMCPSettings({
    ...cur,
    auditRetentionDays: retentionDays.value ?? 90,
  })
  ElMessage.success('审计保留已保存')
}

async function purgeNow() {
  try {
    const n = await App.PurgeMCPAudit()
    ElMessage.success(n > 0 ? `已清理 ${n} 条过期审计` : '没有需要清理的记录')
    await load()
  } catch (e) {
    ElMessage.error(`清理失败: ${e?.message || e}`)
  }
}

watch(() => props.active, (v) => { if (v) load() }, { immediate: true })

/** 从凭据库跳转：按审计 ID（优先）或敏感捕获 ID 定位并展开 */
async function focusEntry({ auditId = '', sensitiveId = '' } = {}) {
  const kw = String(auditId || sensitiveId || '').trim()
  if (!kw) return
  filter.keyword = kw
  filter.decision = ''
  filter.tool = ''
  filter.server = ''
  page.value = 1
  await load()
  const hit = (rows.value || []).find((r) => {
    if (auditId && r.id === auditId) return true
    if (sensitiveId && Array.isArray(r.sensitiveIds) && r.sensitiveIds.includes(sensitiveId)) return true
    if (r.id === kw) return true
    return false
  })
  if (hit) {
    expandedKeys.value = [rowKey(hit)]
  } else {
    expandedKeys.value = []
    ElMessage.warning('未找到对应审计记录（可能已清理）')
  }
}

defineExpose({ load, focusEntry })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: var(--app-bg); color: var(--app-text); }
.page-head { padding: var(--app-space-panel-head); border-bottom: 1px solid var(--app-border); background: var(--app-panel-bg); }
.hub-main-title { margin: 0; font-size: 15px; font-weight: 600; }
.page-desc { margin: 4px 0 0; font-size: 12px; color: var(--app-text-secondary); }
.page-scroll { flex: 1; overflow: auto; padding: 14px; display: flex; flex-direction: column; gap: 10px; }
.toolbar { display: flex; flex-wrap: wrap; gap: 10px; justify-content: space-between; align-items: center; }
.toolbar-left, .toolbar-right { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
.size-pill { font-size: 12px; color: var(--app-text-secondary); padding: 2px 8px; border: 1px solid var(--app-border); border-radius: 999px; }
.hint { font-size: 12px; color: var(--app-text-secondary); }
.app-card { background: var(--app-card-bg, var(--app-panel-bg)); border: 1px solid var(--app-border); border-radius: 8px; padding: 10px; }
.pager { margin-top: 10px; display: flex; justify-content: flex-end; }
.badge { font-size: 11px; padding: 1px 6px; border-radius: 4px; }
.badge.auto { background: color-mix(in srgb, #22c55e 18%, transparent); color: #16a34a; }
.badge.approved { background: color-mix(in srgb, #3b82f6 18%, transparent); color: #2563eb; }
.badge.denied { background: color-mix(in srgb, #ef4444 18%, transparent); color: #dc2626; }
.badge.blocked { background: color-mix(in srgb, #f59e0b 18%, transparent); color: #d97706; }
.badge.cancelled { background: color-mix(in srgb, #94a3b8 22%, transparent); color: #64748b; }
.result-text { font-size: 12px; color: var(--app-text-secondary); }
.expand {
  padding: 8px 12px 12px 48px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  background: color-mix(in srgb, var(--app-text) 3%, transparent);
}
.meta-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px 16px;
  font-size: 12px;
}
.meta-grid .span-2 { grid-column: 1 / -1; }
.mk {
  display: inline-block;
  min-width: 48px;
  margin-right: 8px;
  color: var(--app-text-secondary);
}
.sid {
  margin-right: 6px;
  font-size: 11px;
}
.block-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 4px;
  font-size: 12px;
}
.mono {
  margin: 0;
  padding: 10px 12px;
  max-height: 280px;
  overflow: auto;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 1.45;
  white-space: pre-wrap;
  word-break: break-word;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-panel-bg);
  color: var(--app-text);
}
:deep(.el-table__row) { cursor: pointer; }
</style>
