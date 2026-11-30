<template>
  <div class="view-page">
    <header class="page-head">
      <h2 class="hub-main-title">审计</h2>
      <p class="page-desc">调用放行与拦截记录 · 已脱敏 · 最新在前</p>
    </header>
    <div class="page-scroll">
      <div class="toolbar">
        <div class="toolbar-left">
          <el-input v-model="filter.keyword" size="small" clearable placeholder="关键词" style="width:140px" @clear="reload" @keyup.enter="reload" />
          <el-select v-model="filter.decision" size="small" clearable placeholder="决策" style="width:110px" @change="reload">
            <el-option label="自动放行" value="auto" />
            <el-option label="已批准" value="approved" />
            <el-option label="已拒绝" value="denied" />
            <el-option label="已拦截" value="blocked" />
            <el-option label="已取消" value="cancelled" />
          </el-select>
          <el-input v-model="filter.tool" size="small" clearable placeholder="工具" style="width:120px" @clear="reload" @keyup.enter="reload" />
          <el-input v-model="filter.server" size="small" clearable placeholder="服务器/库" style="width:110px" @clear="reload" @keyup.enter="reload" />
          <el-button size="small" type="primary" @click="reload">查询</el-button>
          <el-button size="small" @click="reload">刷新</el-button>
          <el-button v-if="liveCount > 0" size="small" type="warning" plain @click="reload">
            {{ liveCount }} 条新记录
          </el-button>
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
      <section class="stats-wrap">
        <div class="stat-head">
          <div class="stat-tabs">
            <button
              v-for="d in dayOptions"
              :key="d"
              type="button"
              class="stat-tab"
              :class="{ active: statDays === d }"
              @click="setStatDays(d)"
            >{{ d === 0 ? '全部' : `近 ${d} 天` }}</button>
          </div>
          <span class="hint">{{ governanceHeadline }}</span>
        </div>
        <p class="gov-brief">{{ governanceBrief }}</p>
        <div class="stat-grid">
          <div class="stat-tile">
            <span class="stat-k">总调用</span>
            <b class="stat-v">{{ stats.total.toLocaleString() }}</b>
          </div>
          <div class="stat-tile ok">
            <span class="stat-k">自动放行</span>
            <b class="stat-v">{{ stats.auto.toLocaleString() }}</b>
            <span class="stat-sub">{{ pct(stats.auto) }}</span>
          </div>
          <div class="stat-tile info">
            <span class="stat-k">审批通过</span>
            <b class="stat-v">{{ stats.approved.toLocaleString() }}</b>
            <span class="stat-sub">{{ pct(stats.approved) }}</span>
          </div>
          <div class="stat-tile bad">
            <span class="stat-k">拒绝</span>
            <b class="stat-v">{{ stats.denied.toLocaleString() }}</b>
            <span class="stat-sub">{{ (stats.deniedRate * 100).toFixed(1) }}%</span>
          </div>
          <div class="stat-tile warn">
            <span class="stat-k">黑名单拦截</span>
            <b class="stat-v">{{ stats.blocked.toLocaleString() }}</b>
          </div>
          <div class="stat-tile">
            <span class="stat-k">平均耗时</span>
            <b class="stat-v">{{ stats.avgMs ? stats.avgMs + ' ms' : '—' }}</b>
          </div>
        </div>
        <div class="stat-cols">
          <div class="stat-panel">
            <div class="stat-panel-head"><b>高频工具</b><span class="hint">次数 / 其中拒绝</span></div>
            <div v-if="topTools.length" class="bar-list">
              <div v-for="b in topTools" :key="b.key" class="bar-row">
                <span class="bar-k" :title="b.key">{{ b.key }}</span>
                <span class="bar-track">
                  <i class="bar-fill" :style="{ width: barWidth(b.count, maxToolCount) }" />
                  <i v-if="b.denied" class="bar-deny" :style="{ width: barWidth(b.denied, maxToolCount) }" />
                </span>
                <span class="bar-v">{{ b.count }}<em v-if="b.denied">/{{ b.denied }}</em></span>
              </div>
            </div>
            <p v-else class="empty-line">暂无调用</p>
          </div>
          <div class="stat-panel">
            <div class="stat-panel-head"><b>拒绝原因</b><span class="hint">Top 5</span></div>
            <div v-if="stats.topReasons.length" class="bar-list">
              <div v-for="b in stats.topReasons.slice(0, 5)" :key="b.key" class="bar-row">
                <span class="bar-k" :title="b.key">{{ shortReason(b.key) }}</span>
                <span class="bar-track"><i class="bar-fill deny" :style="{ width: barWidth(b.count, maxReasonCount) }" /></span>
                <span class="bar-v">{{ b.count }}</span>
              </div>
            </div>
            <p v-else class="empty-line">没有拒绝记录</p>
          </div>
          <div class="stat-panel">
            <div class="stat-panel-head"><b>每日调用</b><span class="hint">最近 {{ trendDays.length }} 天</span></div>
            <div v-if="trendDays.length" class="trend">
              <div v-for="d in trendDays" :key="d.key" class="trend-col" :title="`${d.key} · ${d.count} 次`">
                <i :style="{ height: trendHeight(d.count) }" />
              </div>
            </div>
            <p v-else class="empty-line">暂无数据</p>
          </div>
        </div>
      </section>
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
                <div class="block" @click.stop>
                  <div class="block-head">
                    <b>操作预览</b>
                    <span class="pv-tip">还原该次调用要执行的内容</span>
                  </div>
                  <div v-if="previews[rowKey(row)]?.loading" class="pv-status">正在还原…</div>
                  <AuditPreview
                    v-else-if="previews[rowKey(row)]?.preview"
                    :preview="previews[rowKey(row)].preview"
                  />
                  <p v-else class="pv-status">{{ previews[rowKey(row)]?.error || '该记录无法还原预览' }}</p>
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
            size="small"
            @current-change="load"
            @size-change="onPageSize"
          />
        </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import * as App from '@/api/app'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { formatTime } from '../utils/formatTime'
import AuditPreview from '../components/AuditPreview.vue'

const props = defineProps({ active: { type: Boolean, default: false } })
const rows = ref([])
const retentionDays = ref(90)
const storage = ref({ entries: 0, bytes: 0 })
const page = ref(1)
const pageSize = ref(100)
const filter = reactive({ keyword: '', decision: '', tool: '', server: '' })
const expandedKeys = ref([])
// 详情预览缓存：只在展开详情时按需加载，列表本身不请求
const previews = reactive({})

// ---- 统计面板 ----
const dayOptions = [1, 7, 30, 90, 0]
const statDays = ref(7)
const stats = ref({
  days: 7, total: 0, auto: 0, approved: 0, denied: 0, blocked: 0, cancelled: 0,
  deniedRate: 0, avgMs: 0, byTool: [], byServer: [], byDecision: [], byDay: [], topReasons: [],
})
const topTools = computed(() => (stats.value.byTool || []).slice(0, 6))
const maxToolCount = computed(() => Math.max(1, ...topTools.value.map((b) => Number(b.count) || 0)))
const maxReasonCount = computed(() => Math.max(1, ...(stats.value.topReasons || []).slice(0, 5).map((b) => Number(b.count) || 0)))
// 趋势只展示最近 14 天，全量范围的图会挤成一条线
const trendDays = computed(() => (stats.value.byDay || []).slice(-14))
const maxDayCount = computed(() => Math.max(1, ...trendDays.value.map((d) => Number(d.count) || 0)))
const governanceHeadline = computed(() => {
  const d = Number(stats.value.days) || 0
  return d > 0 ? `近 ${d} 天聚合 · 给人交差用` : '全部历史聚合 · 给人交差用'
})
function shortReason(s, max = 36) {
  const t = String(s || '')
    .replace(/\s+/g, ' ')
    .trim()
  if (t.length <= max) return t
  return `${t.slice(0, Math.max(0, max - 1))}…`
}

const governanceBrief = computed(() => {
  const a = Number(stats.value.auto) || 0
  const p = Number(stats.value.approved) || 0
  const den = Number(stats.value.denied) || 0
  const b = Number(stats.value.blocked) || 0
  const total = Number(stats.value.total) || 0
  if (!total) return '所选范围内暂无调用。'
  const reason = (stats.value.topReasons || [])[0]?.key
  const tool = (stats.value.byTool || [])[0]?.key
  const parts = [`共 ${total} 次：自动 ${a} · 人审放行 ${p} · 拒绝 ${den} · 拦截 ${b}`]
  if (tool) parts.push(`最常用 ${tool}`)
  if (reason) parts.push(`主要拒因「${shortReason(reason, 28)}」`)
  return parts.join(' · ')
})

const pct = (v) => {
  const t = Number(stats.value.total) || 0
  if (!t) return '0%'
  return `${((Number(v) || 0) / t * 100).toFixed(1)}%`
}
const barWidth = (v, max) => {
  const n = Number(v) || 0
  if (!n) return '0%'
  return `${Math.max(2, Math.round((n / (max || 1)) * 100))}%`
}
const trendHeight = (v) => {
  const n = Number(v) || 0
  if (!n) return '2px'
  return `${Math.max(4, Math.round((n / maxDayCount.value) * 46))}px`
}

async function loadStats() {
  if (!App.GetMCPAuditStats) return
  try {
    stats.value = (await App.GetMCPAuditStats(statDays.value)) || stats.value
  } catch {
    /* 统计失败不清空旧数据，避免面板闪烁 */
  }
}

let statsTimer = null
function scheduleStatsRefresh() {
  clearTimeout(statsTimer)
  statsTimer = setTimeout(() => { loadStats() }, 1200)
}

function setStatDays(d) {
  statDays.value = d
  loadStats()
}

// ---- 实时流 ----
const liveCount = ref(0)
let offAudit = null

function onAuditAppended(entry) {
  if (!entry) return
  // 没筛选且在首页时直接插到表头；翻页/筛选中只提示条数，避免行位置乱跳
  const atTop = page.value === 1 && !filter.keyword && !filter.decision && !filter.tool && !filter.server
  if (!atTop) {
    liveCount.value += 1
    scheduleStatsRefresh()
    return
  }
  if (entry.id && rows.value.some((r) => r.id === entry.id)) return
  rows.value = [entry, ...rows.value].slice(0, pageSize.value)
  storage.value = { ...(storage.value || {}), entries: Number(storage.value?.entries || 0) + 1 }
  scheduleStatsRefresh()
}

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
  auto: '自动放行',
  approved: '已批准',
  denied: '已拒绝',
  blocked: '已拦截',
  cancelled: '已取消',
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

// 展开详情才去后端还原预览：列表本身不请求，避免每条记录都建预览
async function ensurePreview(row) {
  const tool = String(row?.tool || '').trim()
  if (!tool) return
  const key = rowKey(row)
  const cached = previews[key]
  if (cached && (cached.loading || cached.preview || cached.error)) return
  previews[key] = { loading: true, preview: null, error: '' }
  try {
    const data = await App.PreviewAuditEntry(tool, String(row.server || ''), String(row.params || ''))
    previews[key] = { loading: false, preview: data || null, error: data ? '' : '该记录无法还原预览' }
  } catch (e) {
    previews[key] = { loading: false, preview: null, error: friendlyError(e, '预览加载失败') }
  }
}

function onRowClick(row, column, event) {
  // 详情区里的画布/复制等交互不触发折叠
  if (event?.target?.closest?.('.expand')) return
  const key = rowKey(row)
  if (!key) return
  const i = expandedKeys.value.indexOf(key)
  const next = i >= 0 ? [] : [key]
  expandedKeys.value = next
  if (next.length) ensurePreview(row)
}

function onExpandChange(row, expandedRows) {
  expandedKeys.value = (expandedRows || []).map((r) => rowKey(r)).filter(Boolean)
  // 展开一行时其余行可能刚被折叠：只给仍在展开状态的记录加载预览
  ;(expandedRows || []).forEach((r) => ensurePreview(r))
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
  liveCount.value = 0
  loadStats()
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
    if (e?.message && e.message !== '已取消') ElMessage.error(friendlyError(e))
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
    ElMessage.error(friendlyError(e, '清理失败'))
  }
}

watch(() => props.active, (v) => { if (v) load() }, { immediate: true })

onMounted(() => {
  // 审计写入即推送，无需手动刷新；卸载时必须退订，否则切页后会重复累加
  offAudit = EventsOn('audit:appended', onAuditAppended)
})

onUnmounted(() => {
  if (typeof offAudit === 'function') offAudit()
  offAudit = null
  clearTimeout(statsTimer)
})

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
    ensurePreview(hit)
  } else {
    expandedKeys.value = []
    ElMessage.warning('未找到对应审计记录（可能已清理）')
  }
}

defineExpose({ load, focusEntry })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: transparent; color: var(--app-text); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); display: flex; flex-direction: column; gap: 10px; }
.toolbar-left, .toolbar-right { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
.size-pill { font-size: var(--fs-micro); color: var(--fg-2); padding: 2px 8px; border: 1px solid var(--hairline); border-radius: var(--r-full); }
.pager { margin-top: 10px; display: flex; justify-content: flex-end; }
.badge { font-size: var(--fs-micro); padding: 1px 7px; border-radius: var(--r-sm); font-weight: 600; }
.badge.auto { background: color-mix(in oklch, var(--accent) 16%, transparent); color: var(--accent); }
.badge.approved { background: color-mix(in oklch, var(--info) 16%, transparent); color: var(--info); }
.badge.denied { background: color-mix(in oklch, var(--danger) 16%, transparent); color: var(--danger); }
.badge.blocked { background: color-mix(in oklch, var(--warning) 16%, transparent); color: var(--warning); }
.badge.cancelled { background: color-mix(in oklch, var(--muted) 18%, transparent); color: var(--muted); }
.result-text { font-size: 12px; color: var(--app-text-secondary); }
.pv-tip { font-size: 10.5px; color: var(--app-text-muted); }
.pv-status {
  margin: 0;
  padding: 10px 12px;
  font-size: 11.5px;
  color: var(--app-text-muted);
  border: 1px dashed var(--app-border);
  border-radius: 6px;
}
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

/* ---- 统计面板 ---- */
.stats-wrap {
  border: 1px solid var(--app-border);
  border-radius: 8px;
  background: var(--app-card-bg, var(--app-panel-bg));
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.stat-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.gov-brief {
  margin: 8px 0 12px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--fg, var(--app-text));
}
.stat-tabs { display: inline-flex; gap: 2px; padding: 2px; border: 1px solid var(--hairline); border-radius: var(--r-md); }
.stat-tab {
  border: 0;
  background: transparent;
  color: var(--muted);
  font-size: var(--fs-sm);
  padding: 3px 10px;
  border-radius: var(--r-sm);
  cursor: pointer;
  transition: color var(--dur-fast) var(--ease-out), background var(--dur-fast) var(--ease-out);
}
.stat-tab:hover { color: var(--fg); }
.stat-tab.active { background: color-mix(in oklch, var(--accent) 16%, transparent); color: var(--accent); }
.stat-grid { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 8px; }
.stat-tile {
  border: 1px solid var(--hairline);
  border-radius: var(--r-md);
  padding: 9px 11px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  background: var(--surface);
}
.stat-k { font-size: var(--fs-micro); color: var(--muted); }
.stat-v { font-size: 17px; font-weight: 620; line-height: 1.2; font-variant-numeric: tabular-nums; }
.stat-sub { font-size: var(--fs-micro); color: var(--muted); }
.stat-tile.ok .stat-v { color: var(--accent); }
.stat-tile.info .stat-v { color: var(--info); }
.stat-tile.bad .stat-v { color: var(--danger); }
.stat-tile.warn .stat-v { color: var(--warning); }
.stat-cols { display: grid; grid-template-columns: 1.4fr 1fr 0.9fr; gap: 12px; }
.stat-panel { min-width: 0; }
.stat-panel-head { display: flex; align-items: baseline; justify-content: space-between; font-size: 12px; margin-bottom: 6px; }
.bar-list { display: flex; flex-direction: column; gap: 4px; }
.bar-row { display: grid; grid-template-columns: 92px 1fr auto; gap: 8px; align-items: center; font-size: 11.5px; }
.bar-k { color: var(--app-text-secondary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bar-track { position: relative; height: 8px; border-radius: var(--r-xs); background: color-mix(in oklch, var(--fg) 7%, transparent); overflow: hidden; }
.bar-fill { position: absolute; inset: 0 auto 0 0; border-radius: var(--r-xs); background: color-mix(in oklch, var(--accent) 65%, transparent); }
.bar-fill.deny, .bar-deny { background: color-mix(in oklch, var(--danger) 70%, transparent); }
.bar-deny { position: absolute; inset: 0 auto 0 0; border-radius: var(--r-xs); }
.bar-v { color: var(--app-text); font-variant-numeric: tabular-nums; }
.bar-v em { font-style: normal; color: var(--danger); }
.empty-line { margin: 0; padding: 12px 0; font-size: 11.5px; color: var(--app-text-muted); }
.trend { display: flex; align-items: flex-end; gap: 3px; height: 50px; }
.trend-col { flex: 1; display: flex; align-items: flex-end; justify-content: center; height: 100%; }
.trend-col i { width: 100%; border-radius: 2px 2px 0 0; background: color-mix(in oklch, var(--accent) 55%, transparent); }

@media (max-width: 1080px) {
  .stat-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .stat-cols { grid-template-columns: 1fr; }
}
</style>
