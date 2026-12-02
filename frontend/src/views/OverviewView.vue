<template>
  <div class="view-page overview">
    <header class="ov-hero">
      <div class="ov-hero-text">
        <div class="ov-eyebrow">
          <span class="dot" :class="online ? 'on pulse' : 'off'" />
          <span>{{ online ? 'MCP 服务在线' : 'MCP 服务离线' }}</span>
          <span class="ov-sep" aria-hidden="true" />
          <time>{{ dateLabel }}</time>
        </div>
        <h1 class="ov-title">{{ heroTitle }}</h1>
        <p class="ov-desc">{{ heroDesc }}</p>
      </div>
      <div class="ov-hero-actions">
        <button type="button" class="btn btn-sm" :disabled="loading" @click="loadAll">
          <svg :class="{ spinning: loading }" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 12a9 9 0 11-3-6.7" />
            <path d="M21 4v5h-5" />
          </svg>
          刷新
        </button>
        <button type="button" class="btn btn-sm btn-soft" @click="go('mcp')">
          接入配置
        </button>
      </div>
    </header>

    <div class="page-scroll">
      <div v-if="alertRows.length" class="ov-alerts">
        <div v-for="(row, i) in alertRows" :key="i" class="ov-alert" :class="{ warn: row.warn }">
          <span>{{ row.text }}</span>
          <button v-if="row.action === 'backup'" type="button" class="ov-link" @click="goBackup">去备份</button>
        </div>
      </div>

      <section v-if="showSetup" class="app-card ov-setup">
        <div class="section-head">
          <div>
            <h3 class="block-label">开始使用</h3>
            <p class="section-hint">约 5 分钟：登记资产 → 确认策略 → 接入 → 试一次只读</p>
          </div>
          <button type="button" class="ov-link" @click="dismissSetup">稍后再说</button>
        </div>
        <ol class="ov-setup-list">
          <li v-for="step in setupSteps" :key="step.id" class="ov-setup-item" :class="{ done: step.done }">
            <span class="ov-setup-mark" aria-hidden="true">{{ step.done ? '✓' : step.n }}</span>
            <div class="ov-setup-body">
              <strong>{{ step.title }}</strong>
              <p>{{ step.hint }}</p>
            </div>
            <button v-if="!step.done && step.nav" type="button" class="btn btn-sm btn-soft" @click="go(step.nav)">
              {{ step.cta }}
            </button>
          </li>
        </ol>
      </section>

      <section v-if="urgentApproval" class="ov-urgent" :class="{ danger: urgentApproval.isDanger }">
        <div class="ov-urgent-text">
          <strong>最紧急待审</strong>
          <span :title="urgentApproval.summary">{{ urgentApproval.summary }}</span>
        </div>
        <span class="ov-urgent-meta">{{ urgentApproval.leftText }}</span>
        <button type="button" class="btn btn-sm btn-soft" @click="openApproval(urgentApproval)">去处理</button>
        <button type="button" class="btn btn-sm btn-ghost" @click="go('approvals')">全部</button>
      </section>

      <section class="app-card ov-today">
        <div class="section-head">
          <div>
            <h3 class="block-label">今日动作</h3>
            <p class="section-hint">{{ digest.date || '今天' }} · 先看待办，再扫结果</p>
          </div>
        </div>
        <div class="ov-today-grid" :class="{ 'ov-today-grid--duty': focusDuty }">
          <button type="button" class="ov-today-cell" @click="go('approvals')">
            <strong>{{ digest.approvalsPending || 0 }}</strong>
            <span>待审批</span>
          </button>
          <button type="button" class="ov-today-cell warn" @click="go('approvals')">
            <strong>{{ digest.approvalsTimedOut || 0 }}</strong>
            <span>超时已拒</span>
          </button>
          <button type="button" class="ov-today-cell" @click="go('pipelines')">
            <strong>{{ digest.pipelineSuccess || 0 }}</strong>
            <span>流水线成功</span>
          </button>
          <button type="button" class="ov-today-cell danger" @click="go('pipelines')">
            <strong>{{ digest.pipelineFailed || 0 }}</strong>
            <span>流水线失败</span>
          </button>
          <div v-if="!focusDuty" class="ov-today-cell">
            <strong>{{ digest.mcpCalls || 0 }}</strong>
            <span>MCP 调用</span>
          </div>
          <button v-if="!focusDuty" type="button" class="ov-today-cell" @click="go('audit')">
            <strong>{{ digest.configChanges || 0 }}</strong>
            <span>配置变更</span>
          </button>
        </div>
      </section>

      <!-- 有待审时收起重复 KPI，把注意力留给紧急条与今日动作 -->
      <div v-if="!focusDuty" class="ov-kpis tn-stagger">
        <StatCard
          label="MCP 工具"
          :value="status.toolCount || 0"
          :pending="loading && !loaded"
          :hint="`${status.serverCount || 0} 个服务 · ${status.tokenCount || 0} 个令牌`"
        >
          <template #icon>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
              <path d="M7 7h10v10H7z" />
              <path d="M10 10h4v4h-4z" />
              <path d="M12 3v4M12 17v4M3 12h4M17 12h4" />
            </svg>
          </template>
        </StatCard>

        <StatCard
          label="待审批"
          :value="approvals.length"
          :pending="loading && !loaded"
          :tone="approvals.length ? 'warning' : 'muted'"
          :hint="approvals.length ? '点击进入审批队列' : '暂无待办事项'"
          clickable
          @click="go('approvals')"
        >
          <template #icon>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
              <path d="M9 11l3 3L22 4" />
              <path d="M21 12v7a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11" />
            </svg>
          </template>
        </StatCard>

        <StatCard
          label="今日调用"
          :value="todayTotal"
          unit="次"
          :pending="loading && !loaded"
          :hint="`${todaySources} 个调用来源`"
        >
          <template #icon>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
              <path d="M3 17l5-5 4 3 5-7 4 4" />
              <path d="M3 21h18" />
            </svg>
          </template>
        </StatCard>

        <StatCard
          label="近 7 日拒绝"
          :value="stats.denied || 0"
          unit="次"
          tone="danger"
          :pending="loading && !loaded"
          :hint="`拒绝率 ${deniedPct}% · 平均 ${avgText.value}${avgText.unit}`"
          clickable
          @click="go('audit')"
        >
          <template #icon>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 3l9 16H3l9-16z" />
              <path d="M12 9v4M12 16h.01" />
            </svg>
          </template>
        </StatCard>
      </div>

      <div v-if="!focusDuty" class="ov-assets tn-stagger">
        <button v-for="a in assets" :key="a.id" type="button" class="ov-asset" @click="go(a.view)">
          <span class="ov-asset-icon">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
              <path v-for="(d, i) in a.paths" :key="i" :d="d" />
            </svg>
          </span>
          <span class="ov-asset-body">
            <span class="ov-asset-value">
              <AnimatedNumber :value="a.count" />
            </span>
            <span class="ov-asset-label">{{ a.label }}</span>
          </span>
          <svg class="ov-asset-arrow" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <path d="M9 6l6 6-6 6" />
          </svg>
        </button>
      </div>

      <section class="app-card ov-gov" :class="{ 'ov-gov--compact': focusDuty }">
        <div class="section-head">
          <div>
            <h3 class="block-label">近 7 日治理</h3>
            <p class="section-hint">{{ governanceHeadline }}</p>
          </div>
          <button type="button" class="ov-link" @click="go('audit')">审计详情</button>
        </div>
        <div v-if="!focusDuty" class="ov-gov-grid">
          <div v-for="m in metrics" :key="m.label" class="ov-gov-cell">
            <strong><AnimatedNumber :value="m.value" /></strong>
            <span>{{ m.label }}</span>
          </div>
        </div>
        <div class="ov-gov-tops" v-if="!focusDuty && (topTools.length || topReasons.length)">
          <div v-if="topTools.length" class="ov-gov-col">
            <h4>高频工具</h4>
            <ul>
              <li v-for="t in topTools" :key="t.key"><span :title="t.key">{{ shortText(t.key) }}</span><em>{{ t.count }}</em></li>
            </ul>
          </div>
          <div v-if="topReasons.length" class="ov-gov-col">
            <h4>主要拒因</h4>
            <ul>
              <li v-for="t in topReasons" :key="t.key"><span :title="t.key">{{ shortText(t.key, 42) }}</span><em>{{ t.count }}</em></li>
            </ul>
          </div>
        </div>
      </section>

      <div class="ov-cols">
        <section v-if="!focusDuty" class="app-card ov-trend">
          <div class="section-head">
            <div>
              <h3 class="block-label">调用趋势</h3>
              <p class="section-hint">近 7 天工具调用与拒绝分布</p>
            </div>
            <div class="ov-legend">
              <span class="ov-legend-item"><i class="ov-swatch accent" />调用</span>
              <span class="ov-legend-item"><i class="ov-swatch danger" />拒绝</span>
            </div>
          </div>

          <SparkBars :data="trend" :height="96" />

          <div class="ov-metrics">
            <div v-for="m in metrics" :key="m.label" class="ov-metric">
              <span class="ov-metric-value">
                <AnimatedNumber :value="m.value" :decimals="m.decimals || 0" />
                <em v-if="m.unit">{{ m.unit }}</em>
              </span>
              <span class="ov-metric-label">{{ m.label }}</span>
            </div>
          </div>
        </section>

        <section class="app-card ov-service" :class="{ 'ov-service--full': focusDuty }">
          <div class="section-head">
            <div>
              <h3 class="block-label">服务状态</h3>
              <p class="section-hint">MCP HTTP 接入点</p>
            </div>
            <span class="status-pill" :class="{ on: online }">
              <span class="dot" :class="online ? 'on pulse' : 'off'" />
              {{ online ? '在线' : '离线' }}
            </span>
          </div>

          <div class="ov-kv-list">
            <div class="ov-kv">
              <span class="ov-k">HTTP 端点</span>
              <button
                type="button"
                class="ov-v ov-copy mono"
                :disabled="!status.httpUrl"
                :title="status.httpUrl ? '点击复制' : '服务未启动'"
                @click="copyEndpoint"
              >
                <span class="ov-copy-text">{{ status.httpUrl || '—' }}</span>
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                  <rect x="9" y="9" width="11" height="11" rx="2" />
                  <path d="M5 15V5a2 2 0 012-2h8" />
                </svg>
              </button>
            </div>
            <div class="ov-kv">
              <span class="ov-k">监听范围</span>
              <span class="ov-v">{{ status.bindLan ? '局域网可访问' : '仅本机' }}</span>
            </div>
            <div class="ov-kv">
              <span class="ov-k">工具 / 令牌</span>
              <span class="ov-v mono">{{ status.toolCount || 0 }} / {{ status.tokenCount || 0 }}</span>
            </div>
            <div class="ov-kv">
              <span class="ov-k">启动时间</span>
              <span class="ov-v mono">{{ status.startedAt ? formatTime(status.startedAt) : '—' }}</span>
            </div>
          </div>

          <p v-if="!online" class="ov-note">
            服务未运行，MCP 客户端暂时无法连接。启动后即可发现工具、资产与流水线。
          </p>

          <div class="ov-service-foot">
            <button type="button" class="btn btn-sm btn-ghost" @click="go('mcp')">
              打开接入设置
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <path d="M5 12h14" />
                <path d="M13 6l6 6-6 6" />
              </svg>
            </button>
          </div>
        </section>
      </div>

      <div class="ov-cols ov-cols--even">
        <section class="app-card">
          <div class="section-head">
            <div>
              <h3 class="block-label">最近运行</h3>
              <p class="section-hint">最新 {{ runs.length || 0 }} 次流水线执行</p>
            </div>
            <button type="button" class="ov-link" @click="go('pipelines')">全部</button>
          </div>

          <ul v-if="runs.length" class="ov-list">
            <li v-for="r in runs" :key="r.id">
              <button type="button" class="ov-row" @click="openRun(r)">
                <span class="dot" :class="runMeta(r.status).dot" />
                <span class="ov-row-main">
                  <span class="ov-row-title">{{ r.pipelineName || r.pipelineId }}</span>
                  <span class="ov-row-sub mono">{{ r.id.slice(0, 8) }} · {{ shortTime(r.startedAt) }}</span>
                </span>
                <span class="ov-state" :class="runMeta(r.status).tone">{{ runMeta(r.status).label }}</span>
              </button>
            </li>
          </ul>

          <div v-else class="ov-empty">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
              <path d="M4 5h5M4 12h9M4 19h5" />
              <circle cx="18" cy="5" r="2" />
              <circle cx="18" cy="18" r="2" />
              <path d="M18 7v9" />
            </svg>
            <span class="app-empty-title">还没有运行记录</span>
            <span class="app-empty-desc">在「流水线」里创建并执行第一条自动化任务。</span>
          </div>
        </section>

        <section class="app-card">
          <div class="section-head">
            <div>
              <h3 class="block-label">待审批</h3>
              <p class="section-hint">超时未处理将自动拒绝</p>
            </div>
            <span v-if="approvals.length" class="count-chip">{{ approvals.length }}</span>
          </div>

          <ul v-if="approvalRows.length" class="ov-list">
            <li v-for="a in approvalRows" :key="a.id">
              <button type="button" class="ov-row ov-row--approval" :class="{ danger: a.isDanger }" @click="openApproval(a)">
                <span class="ov-row-main">
                  <span class="ov-row-title mono">{{ a.tool }}</span>
                  <span class="ov-row-sub">{{ a.summary || a.preview || '等待确认' }}</span>
                </span>
                <span class="ov-left mono" :class="{ urgent: a.leftSecs < 60 }">{{ a.leftText }}</span>
              </button>
            </li>
          </ul>

          <div v-else class="ov-clear">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
              <path d="M9 11l3 3L22 4" />
              <path d="M21 12v7a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11" />
            </svg>
            <span>审批队列为空</span>
          </div>

          <div v-if="timedOut.length" class="ov-timeout">
            <div class="ov-timeout-head">
              <span>超时已拒（钉住）</span>
              <button type="button" class="ov-link" @click="clearTimedOut">清空</button>
            </div>
            <ul class="ov-list">
              <li v-for="t in timedOut.slice(0, 4)" :key="t.id">
                <div class="ov-row ov-row--timeout">
                  <span class="ov-row-main">
                    <span class="ov-row-title mono">{{ t.tool }}</span>
                    <span class="ov-row-sub">{{ t.server || '—' }} · {{ t.summary || '超时自动拒绝' }}</span>
                  </span>
                </div>
              </li>
            </ul>
          </div>
        </section>
      </div>

      <section v-if="configChanges.length" class="app-card">
        <div class="section-head">
          <div>
            <h3 class="block-label">配置变更</h3>
            <p class="section-hint">策略 / 备份等本地变更时间线</p>
          </div>
        </div>
        <ul class="ov-list">
          <li v-for="c in configChanges" :key="c.id || c.time + c.tool">
            <div class="ov-row">
              <span class="ov-row-main">
                <span class="ov-row-title">{{ c.tool }} <span v-if="c.target" class="mono">· {{ c.target }}</span></span>
                <span class="ov-row-sub">{{ c.detail || c.source }} · {{ shortTime(c.time) }}</span>
              </span>
            </div>
          </li>
        </ul>
      </section>

      <section class="app-card ov-audit-card">
        <div class="section-head">
          <div>
            <h3 class="block-label">最近审计</h3>
            <p class="section-hint">工具调用的放行与拦截记录</p>
          </div>
          <button type="button" class="ov-link" @click="go('audit')">完整审计</button>
        </div>

        <div v-if="auditRows.length" class="ov-audit">
          <button v-for="e in auditRows" :key="e.id || `${e.time}-${e.tool}`" type="button" class="ov-audit-row" @click="openAudit(e)">
            <time class="mono">{{ shortTime(e.time) }}</time>
            <span class="ov-state" :class="decisionMeta(e.decision).tone">{{ decisionMeta(e.decision).label }}</span>
            <span class="ov-audit-tool mono">{{ e.tool }}</span>
            <span class="ov-audit-server">{{ e.server || 'local' }}</span>
            <span class="ov-audit-ms mono">{{ e.ms != null ? `${e.ms} ms` : '—' }}</span>
          </button>
        </div>

        <div v-else class="ov-empty ov-empty--row">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <path d="M8 6h13M8 12h13M8 18h13" />
            <path d="M3.5 6h.5M3.5 12h.5M3.5 18h.5" />
          </svg>
          <span class="app-empty-title">暂无审计记录</span>
          <span class="app-empty-desc">MCP 客户端发起调用后，这里会显示放行、拒绝与拦截明细。</span>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import * as App from '@/api/app'
import { formatTime } from '../utils/formatTime'
import StatCard from '../components/ui/StatCard.vue'
import SparkBars from '../components/ui/SparkBars.vue'
import AnimatedNumber from '../components/ui/AnimatedNumber.vue'

const props = defineProps({
  active: { type: Boolean, default: false },
})
const emit = defineEmits(['navigate'])

const loading = ref(true)
const loaded = ref(false)
const status = ref({})
const stats = ref({})
const usage = ref({})
const approvals = ref([])
const runs = ref([])
const auditRows = ref([])
const servers = ref([])
const databases = ref([])
const storages = ref([])
const pipelines = ref([])
const digest = ref({})
const timedOut = ref([])
const configChanges = ref([])
const healthIssues = ref([])
const backupDue = ref(false)
const backupHint = ref('')
const clients = ref([])
const SETUP_KEY = 'tn-setup-dismissed'
const setupDismissed = ref(typeof localStorage !== 'undefined' && localStorage.getItem(SETUP_KEY) === '1')

// 备份横幅与迁移自检去重，避免「尚未做过加密配置备份」出现两次
const alertRows = computed(() => {
  const rows = []
  const backupText = backupHint.value || '建议尽快导出加密配置备份'
  if (backupDue.value) {
    rows.push({ text: backupText, warn: true, action: 'backup' })
  }
  for (const msg of healthIssues.value || []) {
    const t = String(msg || '').trim()
    if (!t) continue
    if (backupDue.value && (t === backupText || t.includes('加密配置备份') || t.includes('距上次备份'))) continue
    if (t.includes('凭据库已锁定') || t.includes('未解锁')) continue
    rows.push({ text: t, warn: false })
  }
  return rows
})

const online = computed(() => !!status.value?.online)
const todayTotal = computed(() => Object.values(usage.value || {}).reduce((s, n) => s + (Number(n) || 0), 0))
const todaySources = computed(() => Object.keys(usage.value || {}).length)
const deniedPct = computed(() => {
  const rate = Number(stats.value?.deniedRate) || 0
  return Math.round(rate * 1000) / 10
})

const avgText = computed(() => {
  const ms = Number(stats.value?.avgMs) || 0
  if (ms >= 1000) return { value: Math.round(ms / 10) / 100, unit: 's' }
  return { value: Math.round(ms), unit: 'ms' }
})

const dateLabel = computed(() => {
  const d = new Date()
  const pad = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} 周${'日一二三四五六'[d.getDay()]}`
})

const heroTitle = computed(() => {
  if (!loaded.value) return '正在汇总工作台…'
  if (!online.value) return 'MCP 服务未运行'
  if (approvals.value.length > 0) return `${approvals.value.length} 项操作等待确认`
  return '一切就绪'
})

const heroDesc = computed(() => {
  if (!loaded.value) return '正在读取 MCP 状态、调用统计与最近的运行记录。'
  if (!online.value) return '启动 MCP 服务后，客户端才能发现你的工具、资产与流水线。'
  if (approvals.value.length > 0) return '审批通过后调用会立即恢复；也可以在「审批」页批量处理。'
  return `${status.value.toolCount || 0} 项工具正为 ${status.value.tokenCount || 0} 个访问令牌提供能力，当前没有待处理事项。`
})

// 近 7 天补齐缺失日期，避免只有有记录的天出现在图里
const trend = computed(() => {
  const map = new Map((stats.value?.byDay || []).map((b) => [String(b.key).slice(0, 10), b]))
  const out = []
  const now = Date.now()
  for (let i = 6; i >= 0; i--) {
    const d = new Date(now - i * 86400000)
    const pad = (n) => String(n).padStart(2, '0')
    const key = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
    const hit = map.get(key)
    out.push({ key, count: hit?.count || 0, denied: hit?.denied || 0 })
  }
  return out
})

const metrics = computed(() => [
  { label: '自动放行', value: Number(stats.value?.auto) || 0 },
  { label: '人工批准', value: Number(stats.value?.approved) || 0 },
  { label: '拒绝', value: Number(stats.value?.denied) || 0 },
  { label: '拦截', value: Number(stats.value?.blocked) || 0 },
])

const topTools = computed(() => (stats.value?.byTool || []).slice(0, 3))
const topReasons = computed(() => (stats.value?.topReasons || []).slice(0, 3))
const focusDuty = computed(() => (approvals.value?.length || 0) > 0)
const governanceHeadline = computed(() => {
  const a = Number(stats.value?.auto) || 0
  const p = Number(stats.value?.approved) || 0
  const d = Number(stats.value?.denied) || 0
  const b = Number(stats.value?.blocked) || 0
  const total = Number(stats.value?.total) || a + p + d + b
  if (!total) return '近 7 日暂无调用记录'
  return `共 ${total} 次：自动 ${a} · 人审放行 ${p} · 拒绝 ${d} · 拦截 ${b}`
})

function shortText(s, max = 28) {
  const t = String(s || '')
    .replace(/\s+/g, ' ')
    .trim()
  if (t.length <= max) return t
  return `${t.slice(0, Math.max(0, max - 1))}…`
}

const setupSteps = computed(() => {
  const hasAsset = (servers.value?.length || 0) + (databases.value?.length || 0) > 0
  const linked = (clients.value || []).some((c) => c.linked) || (status.value?.tokenCount || 0) > 0
  const tried =
    (Number(digest.value?.mcpCalls) || 0) > 0 ||
    (Number(stats.value?.total) || 0) > 0 ||
    (auditRows.value || []).some((e) => ['nexus_ping', 'list_servers', 'list_databases'].includes(e.tool))
  return [
    {
      id: 'asset',
      n: 1,
      done: hasAsset,
      title: '登记一台服务器或数据库',
      hint: '只用别名对外；密码留在本机加密库。',
      nav: 'servers',
      cta: '去登记',
    },
    {
      id: 'policy',
      n: 2,
      done: hasAsset,
      title: '确认 AI 策略（推荐：审批）',
      hint: '新建资产默认「改动需人审」；可按机改为只读或信任。',
      nav: 'servers',
      cta: '看策略',
    },
    {
      id: 'link',
      n: 3,
      done: linked,
      title: '接入编辑器或签发令牌',
      hint: '一键写入本机客户端配置，或签发作用域 Token。',
      nav: 'mcp',
      cta: '去接入',
    },
    {
      id: 'ping',
      n: 4,
      done: tried,
      title: '试一次只读调用',
      hint: '在编辑器里调用探测或列服务器，确认链路通。',
      nav: 'mcp',
      cta: '看接入',
    },
  ]
})
const setupAllDone = computed(() => setupSteps.value.every((s) => s.done))
const showSetup = computed(() => loaded.value && !setupDismissed.value && !setupAllDone.value)

function dismissSetup() {
  setupDismissed.value = true
  try {
    localStorage.setItem(SETUP_KEY, '1')
  } catch {
    /* ignore */
  }
}

function impactSummary(a) {
  const tool = a.toolDesc || a.tool || '工具'
  const target = a.server || a.target || ''
  const intent = String(a.intent || '').trim().split('\n')[0]
  const why = intent || a.reason || (a.isDanger ? '高风险操作' : '待确认')
  const miss = !String(a.intent || '').trim() ? ' · 缺 intent' : ''
  return [tool, target, why].filter(Boolean).join(' · ') + miss
}

// 审批倒计时用本地时钟重算，避免服务端剩余秒数过期
const nowTick = ref(Date.now())
let tickTimer = 0

const approvalRows = computed(() => {
  nowTick.value
  return (approvals.value || []).slice(0, 4).map((a) => {
    const end = Date.parse(a.expiresAt || '')
    const leftSecs = Number.isFinite(end) ? Math.max(0, Math.round((end - nowTick.value) / 1000)) : 0
    const m = Math.floor(leftSecs / 60)
    const s = String(leftSecs % 60).padStart(2, '0')
    return {
      ...a,
      leftSecs,
      leftText: leftSecs > 0 ? `${m}:${s}` : '过期',
      summary: impactSummary(a),
    }
  })
})

const urgentApproval = computed(() => {
  nowTick.value
  const list = (approvals.value || [])
    .map((a) => {
      const end = Date.parse(a.expiresAt || '')
      const leftSecs = Number.isFinite(end) ? Math.max(0, Math.round((end - nowTick.value) / 1000)) : Number.MAX_SAFE_INTEGER
      return { ...a, leftSecs, summary: impactSummary(a) }
    })
    .sort((x, y) => x.leftSecs - y.leftSecs)
  const top = list[0]
  if (!top) return null
  const m = Math.floor(top.leftSecs / 60)
  const s = String(top.leftSecs % 60).padStart(2, '0')
  return {
    ...top,
    leftText: top.leftSecs > 0 ? `剩余 ${m}:${s}` : '已到期',
  }
})

const RUN_META = {
  running: { label: '运行中', tone: 'warn', dot: 'on pulse' },
  pending: { label: '排队中', tone: 'warn', dot: 'warn' },
  success: { label: '成功', tone: 'ok', dot: 'on' },
  failed: { label: '失败', tone: 'danger', dot: 'err' },
  cancelled: { label: '已取消', tone: 'muted', dot: 'off' },
  skipped: { label: '已跳过', tone: 'muted', dot: 'off' },
}
const DECISION_META = {
  auto: { label: '自动放行', tone: 'ok' },
  approved: { label: '已批准', tone: 'ok' },
  denied: { label: '已拒绝', tone: 'danger' },
  blocked: { label: '已拦截', tone: 'warn' },
  cancelled: { label: '已取消', tone: 'muted' },
}

function runMeta(s) {
  return RUN_META[s] || { label: s || '未知', tone: 'muted', dot: 'off' }
}
function decisionMeta(d) {
  return DECISION_META[d] || { label: d || '记录', tone: 'muted' }
}

function shortTime(t) {
  const s = formatTime(t)
  return s === '—' ? '—' : s.slice(5, 16)
}

const assets = computed(() => [
  {
    id: 'servers',
    view: 'servers',
    label: '服务器',
    count: servers.value.length,
    paths: ['M4 5h16v5H4z', 'M4 14h16v5H4z', 'M7.5 7.5h.5', 'M7.5 16.5h.5'],
  },
  {
    id: 'databases',
    view: 'databases',
    label: '数据库',
    count: databases.value.length,
    paths: [
      'M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3z',
      'M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6',
      'M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6',
    ],
  },
  {
    id: 's3',
    view: 's3',
    label: 'S3 存储',
    count: storages.value.length,
    paths: ['M6 18a4 4 0 01-.7-7.9A6 6 0 0117 8.5 4.5 4.5 0 0117.5 18H6z', 'M12 12v5', 'M9.5 14.5L12 12l2.5 2.5'],
  },
  {
    id: 'pipelines',
    view: 'pipelines',
    label: '流水线',
    count: pipelines.value.length,
    paths: ['M4 5h5', 'M4 12h9', 'M4 19h5', 'M18 3.6a2 2 0 100 4 2 2 0 100-4z', 'M18 16.4a2 2 0 100 4 2 2 0 100-4z', 'M18 7v9'],
  },
])

function pick(res, fallback) {
  return res?.status === 'fulfilled' && res.value != null ? res.value : fallback
}

async function loadAll() {
  loading.value = true
  const results = await Promise.allSettled([
    App.GetMCPStatus(),
    App.GetMCPAuditStats(7),
    App.GetMCPUsageToday(),
    App.ListMCPApprovals(),
    App.ListPipelineRuns('', 6),
    App.QueryMCPAuditFiltered({ tool: '', server: '', source: '', decision: '', keyword: '', limit: 8, offset: 0 }),
    App.ListServers(),
    App.ListDatabases(),
    App.ListS3Storages(),
    App.ListPipelines(),
    App.GetTodayDigest(),
    App.ListTimedOutApprovals(),
    App.ListConfigChanges(8),
    App.CheckMigrationHealth(),
    App.GetBackupStatus(),
    App.ListMCPClients(),
  ])
  status.value = pick(results[0], {}) || {}
  stats.value = pick(results[1], {}) || {}
  usage.value = pick(results[2], {}) || {}
  approvals.value = pick(results[3], []) || []
  runs.value = pick(results[4], []) || []
  auditRows.value = pick(results[5], []) || []
  servers.value = pick(results[6], []) || []
  databases.value = pick(results[7], []) || []
  storages.value = pick(results[8], []) || []
  pipelines.value = pick(results[9], []) || []
  digest.value = pick(results[10], {}) || {}
  timedOut.value = pick(results[11], []) || []
  configChanges.value = pick(results[12], []) || []
  const health = pick(results[13], {}) || {}
  healthIssues.value = Array.isArray(health.issues) ? health.issues : []
  const backup = pick(results[14], {}) || {}
  backupDue.value = !!backup.due
  backupHint.value = backup.hint || ''
  clients.value = pick(results[15], []) || []
  nowTick.value = Date.now()
  loaded.value = true
  loading.value = false
}

function go(view) {
  emit('navigate', { view })
}
function goBackup() {
  emit('navigate', { view: 'backup' })
}
async function clearTimedOut() {
  try {
    await App.ClearTimedOutApprovals()
    timedOut.value = []
    ElMessage.success('已清空超时钉住')
  } catch (e) {
    ElMessage.error(e?.message || String(e))
  }
}
function openRun(run) {
  emit('navigate', { view: 'pipelines', pipelineId: run.pipelineId, runId: run.id })
}
function openApproval(item) {
  emit('navigate', { view: 'approvals', approvalId: item.id })
}
function openAudit(entry) {
  emit('navigate', { view: 'audit', auditId: entry.id, sensitiveId: entry.sensitiveIds?.[0] })
}

async function copyEndpoint() {
  const url = status.value?.httpUrl
  if (!url) return
  try {
    await navigator.clipboard.writeText(url)
    ElMessage.success('已复制接入地址')
  } catch (_) {
    ElMessage.warning('复制失败，请手动选择文本')
  }
}

watch(
  () => props.active,
  (v) => {
    if (v) loadAll()
  },
  { immediate: true },
)

tickTimer = window.setInterval(() => {
  if (props.active) nowTick.value = Date.now()
}, 1000)

onBeforeUnmount(() => {
  window.clearInterval(tickTimer)
})

defineExpose({ refresh: loadAll })
</script>

<style scoped>
.ov-hero {
  flex: 0 0 auto;
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: var(--sp-4);
  padding: var(--sp-5) var(--page-pad-x) var(--sp-4);
}
.ov-hero-text { min-width: 0; }
.ov-eyebrow {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: var(--fs-micro);
  font-weight: 500;
  letter-spacing: 0.04em;
  color: var(--muted);
}
.ov-eyebrow time { font-variant-numeric: tabular-nums; }
.ov-sep {
  width: 14px;
  height: 1px;
  background: var(--border);
}
.ov-title {
  margin: 8px 0 0;
  font-size: var(--fs-display);
  font-weight: 660;
  line-height: 1.2;
  letter-spacing: -0.03em;
  color: var(--fg);
}
.ov-desc {
  margin: 7px 0 0;
  max-width: 74ch;
  font-size: var(--fs-body);
  line-height: 1.55;
  color: var(--muted);
}
.ov-hero-actions {
  display: flex;
  align-items: center;
  gap: var(--sp-2);
  flex: 0 0 auto;
}
.spinning { animation: ov-spin 0.9s linear infinite; }
@keyframes ov-spin { to { transform: rotate(360deg); } }

.ov-setup { margin-bottom: var(--sp-3); }
.ov-setup-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.ov-setup-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--hairline, var(--app-border));
}
.ov-setup-item:last-child { border-bottom: 0; }
.ov-setup-mark {
  flex: 0 0 28px;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  font-size: 12px;
  font-weight: 650;
  border: 1px solid var(--app-border);
  color: var(--muted);
}
.ov-setup-item.done .ov-setup-mark {
  border-color: color-mix(in oklch, var(--accent) 45%, var(--app-border));
  color: var(--accent);
  background: color-mix(in oklch, var(--accent) 12%, transparent);
}
.ov-setup-body { flex: 1; min-width: 0; }
.ov-setup-body strong { display: block; font-size: 13px; font-weight: 600; }
.ov-setup-body p { margin: 2px 0 0; font-size: 12px; color: var(--muted); line-height: 1.45; }
.ov-setup-item.done .ov-setup-body strong { color: var(--muted); }

.ov-urgent {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: var(--sp-3);
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid color-mix(in oklch, var(--warning, #c90) 40%, var(--app-border));
  background: color-mix(in oklch, var(--warning, #c90) 10%, transparent);
  text-align: left;
  width: 100%;
  color: inherit;
}
.ov-urgent.danger {
  border-color: color-mix(in oklch, var(--danger) 42%, var(--app-border));
  background: color-mix(in oklch, var(--danger) 10%, transparent);
}
.ov-urgent-text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.ov-urgent-text strong { font-size: 12px; color: var(--muted); font-weight: 600; }
.ov-urgent-text span {
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ov-urgent-meta {
  flex: 0 0 auto;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--warning, #b78103);
}
.ov-urgent.danger .ov-urgent-meta { color: var(--danger); }

.ov-gov { margin-bottom: var(--sp-3); }
.ov-gov--compact { padding-top: 14px; padding-bottom: 14px; }
.ov-gov--compact .section-head { margin-bottom: 0; }
.ov-service--full { grid-column: 1 / -1; }
.ov-gov-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
  margin-bottom: 12px;
}
.ov-gov-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 10px;
  border-radius: 8px;
  border: 1px solid var(--hairline, var(--app-border));
}
.ov-gov-cell strong { font-size: 18px; font-variant-numeric: tabular-nums; font-weight: 650; }
.ov-gov-cell span { font-size: 12px; color: var(--muted); }
.ov-gov-tops {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
}
.ov-gov-col h4 {
  margin: 0 0 8px;
  font-size: 12px;
  font-weight: 600;
  color: var(--muted);
}
.ov-gov-col ul { list-style: none; margin: 0; padding: 0; }
.ov-gov-col li {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  padding: 4px 0;
  font-size: 12px;
}
.ov-gov-col li span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ov-gov-col li em { font-style: normal; color: var(--muted); font-variant-numeric: tabular-nums; }

.ov-alerts {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: var(--sp-3);
}
.ov-alert {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-radius: 8px;
  border: 1px solid var(--app-border);
  background: color-mix(in oklch, var(--danger, #c44) 8%, transparent);
  font-size: 13px;
  color: var(--fg);
}
.ov-alert.warn {
  background: color-mix(in oklch, var(--warning, #c90) 12%, transparent);
}
.ov-today { margin-bottom: var(--sp-3); }
.ov-today-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 8px;
}
.ov-today-grid--duty {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}
.ov-today-grid--duty {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}
.ov-today-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 10px;
  border-radius: 8px;
  border: 1px solid var(--hairline, var(--app-border));
  background: transparent;
  text-align: left;
  cursor: pointer;
  color: inherit;
  transition:
    border-color var(--dur-fast) var(--ease-out),
    background var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.ov-today-cell:hover { border-color: color-mix(in oklch, var(--accent) 40%, var(--app-border)); }
.ov-today-cell:active { transform: scale(0.985); }
.ov-today-cell strong {
  font-size: 20px;
  font-variant-numeric: tabular-nums;
  font-weight: 650;
}
.ov-today-cell span { font-size: 12px; color: var(--muted); }
.ov-today-cell.warn strong { color: var(--warning, #b78103); }
.ov-today-cell.danger strong { color: var(--danger, #c44); }
.ov-timeout {
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--hairline, var(--app-border));
}
.ov-timeout-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 8px;
  font-size: 12px;
  color: var(--muted);
}
.ov-row--timeout { cursor: default; }

/* ---- KPI ---- */
.ov-kpis {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--sp-3);
  margin-bottom: var(--sp-3);
}
@media (max-width: 1100px) {
  .ov-today-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .ov-today-grid--duty { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}

/* ---- 双列 ---- */
.ov-cols {
  display: grid;
  grid-template-columns: minmax(0, 1.55fr) minmax(0, 1fr);
  gap: var(--sp-3);
  margin-bottom: var(--sp-3);
}
.ov-cols--even { grid-template-columns: repeat(2, minmax(0, 1fr)); }
.ov-cols > .app-card + .app-card { margin-top: 0; }

.ov-trend,
.ov-service { display: flex; flex-direction: column; }
.ov-service { min-height: 100%; }

.ov-legend {
  display: flex;
  align-items: center;
  gap: var(--sp-3);
  font-size: var(--fs-micro);
  color: var(--muted);
}
.ov-legend-item { display: inline-flex; align-items: center; gap: 5px; }
.ov-swatch {
  width: 8px;
  height: 8px;
  border-radius: 2px;
  display: inline-block;
}
.ov-swatch.accent { background: var(--accent); }
.ov-swatch.danger { background: var(--danger); }

.ov-metrics {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--sp-2);
  margin-top: var(--sp-4);
  padding-top: var(--sp-3);
  border-top: 1px solid var(--hairline);
}
.ov-metric {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.ov-metric-value {
  display: flex;
  align-items: baseline;
  gap: 3px;
  font-size: 17px;
  font-weight: 620;
  color: var(--fg);
  letter-spacing: -0.02em;
  font-variant-numeric: tabular-nums;
}
.ov-metric-value em {
  font-style: normal;
  font-size: var(--fs-micro);
  font-weight: 500;
  color: var(--muted);
}
.ov-metric-label {
  font-size: var(--fs-micro);
  color: var(--muted);
  letter-spacing: 0.02em;
}

/* ---- 服务状态 ---- */
.ov-kv-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin-top: 2px;
}
.ov-kv {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--sp-3);
  min-height: 30px;
  padding: 3px 0;
  border-bottom: 1px dashed var(--hairline);
  font-size: var(--fs-sm);
}
.ov-kv:last-child { border-bottom: none; }
.ov-k {
  color: var(--muted);
  flex: 0 0 auto;
}
.ov-v {
  min-width: 0;
  color: var(--fg-2);
  text-align: right;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ov-copy {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  padding: 2px 6px;
  margin-right: -6px;
  border-radius: var(--r-xs);
  font-size: var(--fs-sm);
  color: var(--accent);
  transition: background var(--dur-fast) var(--ease-out);
}
.ov-copy:hover:not(:disabled) { background: color-mix(in oklch, var(--accent) 12%, transparent); }
.ov-copy:disabled { color: var(--muted); cursor: default; }
.ov-copy svg { width: 13px; height: 13px; flex: 0 0 13px; opacity: 0.7; }
.ov-copy-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ov-note {
  margin: var(--sp-3) 0 0;
  padding: 9px 11px;
  border-radius: var(--r-sm);
  border: 1px solid color-mix(in oklch, var(--warning) 28%, transparent);
  background: color-mix(in oklch, var(--warning) 9%, transparent);
  font-size: var(--fs-sm);
  line-height: 1.55;
  color: color-mix(in oklch, var(--warning) 82%, var(--fg));
}
.ov-service-foot { margin-top: auto; padding-top: var(--sp-3); }

/* ---- 列表 ---- */
.ov-list {
  display: flex;
  flex-direction: column;
  gap: 1px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.ov-row {
  display: flex;
  align-items: center;
  gap: var(--sp-2);
  width: calc(100% + 16px);
  padding: 8px 8px;
  margin: 0 -8px;
  border-radius: var(--r-sm);
  text-align: left;
  transition: background var(--dur-fast) var(--ease-out);
}
.ov-row:hover { background: color-mix(in oklch, var(--fg) 5%, transparent); }
.ov-row-main {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  flex: 1;
}
.ov-row-title {
  font-size: var(--fs-body);
  font-weight: 550;
  color: var(--fg);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ov-row-sub {
  font-size: var(--fs-micro);
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ov-row--approval { align-items: flex-start; }
.ov-row--approval.danger .ov-row-title { color: var(--danger); }
.ov-left {
  flex: 0 0 auto;
  font-size: var(--fs-sm);
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  padding-top: 1px;
}
.ov-left.urgent { color: var(--danger); font-weight: 600; }

.ov-state {
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  height: 19px;
  padding: 0 7px;
  border-radius: var(--r-full);
  font-size: var(--fs-micro);
  font-weight: 600;
  letter-spacing: 0.02em;
  white-space: nowrap;
}
.ov-state.ok { color: var(--accent); background: color-mix(in oklch, var(--accent) 13%, transparent); }
.ov-state.warn { color: var(--warning); background: color-mix(in oklch, var(--warning) 13%, transparent); }
.ov-state.danger { color: var(--danger); background: color-mix(in oklch, var(--danger) 13%, transparent); }
.ov-state.muted { color: var(--muted); background: color-mix(in oklch, var(--muted) 12%, transparent); }

.ov-clear {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: var(--sp-5) var(--sp-3);
  color: var(--muted);
  font-size: var(--fs-sm);
}
.ov-clear svg { width: 18px; height: 18px; color: var(--accent); opacity: 0.8; }

.ov-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: var(--sp-5) var(--sp-3);
  text-align: center;
  color: var(--muted);
}
.ov-empty svg { width: 26px; height: 26px; opacity: 0.4; margin-bottom: 3px; }
.ov-empty--row { padding: var(--sp-5) var(--sp-3); }

/* ---- 审计 ---- */
.ov-audit-card { margin-top: 0; }
.ov-audit {
  display: flex;
  flex-direction: column;
  gap: 1px;
  margin: 0 calc(var(--sp-2) * -1);
}
.ov-audit-row {
  display: grid;
  grid-template-columns: 92px 72px minmax(0, 1fr) 120px 64px;
  align-items: center;
  gap: var(--sp-3);
  width: 100%;
  padding: 7px var(--sp-2);
  border-radius: var(--r-sm);
  text-align: left;
  font-size: var(--fs-sm);
  color: var(--fg-2);
  transition: background var(--dur-fast) var(--ease-out);
}
.ov-audit-row:hover { background: color-mix(in oklch, var(--fg) 5%, transparent); }
.ov-audit-row time { color: var(--muted); font-size: var(--fs-micro); }
.ov-audit-tool {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--fg);
}
.ov-audit-server,
.ov-audit-ms {
  color: var(--muted);
  font-size: var(--fs-micro);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ov-audit-ms { text-align: right; }

/* ---- 资产 ---- */
.ov-assets {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--sp-3);
  margin-bottom: var(--sp-3);
}
.ov-asset {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 13px 14px;
  border-radius: var(--r-lg);
  border: 1px solid var(--card-border);
  background: var(--surface);
  box-shadow: var(--card-shadow);
  text-align: left;
  transition:
    border-color var(--dur-fast) var(--ease-out),
    background var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.ov-asset:hover {
  border-color: color-mix(in oklch, var(--accent) 34%, var(--hairline));
  background: color-mix(in oklch, var(--accent) 4%, var(--surface));
}
.ov-asset:active { transform: scale(0.99); }
.ov-asset-icon {
  width: 30px;
  height: 30px;
  flex: 0 0 30px;
  display: grid;
  place-items: center;
  border-radius: var(--r-sm);
  background: color-mix(in oklch, var(--accent) 11%, transparent);
  color: var(--accent);
}
.ov-asset-icon svg { width: 16px; height: 16px; }
.ov-asset-body {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  flex: 1;
}
.ov-asset-value {
  font-size: 18px;
  font-weight: 640;
  color: var(--fg);
  letter-spacing: -0.02em;
}
.ov-asset-label {
  font-size: var(--fs-micro);
  color: var(--muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.ov-asset-arrow {
  width: 14px;
  height: 14px;
  flex: 0 0 14px;
  color: var(--muted);
  opacity: 0.45;
  transition: transform var(--dur-fast) var(--ease-out), opacity var(--dur-fast) var(--ease-out);
}
.ov-asset:hover .ov-asset-arrow { opacity: 1; color: var(--accent); transform: translateX(2px); }

.ov-link {
  font-size: var(--fs-sm);
  color: var(--muted);
  padding: 2px 4px;
  border-radius: var(--r-xs);
  transition: color var(--dur-fast) var(--ease-out);
}
.ov-link:hover { color: var(--accent); }

@media (max-width: 1180px) {
  .ov-kpis { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .ov-cols { grid-template-columns: minmax(0, 1fr); }
  .ov-assets { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (max-width: 860px) {
  .ov-hero { flex-direction: column; align-items: flex-start; gap: var(--sp-3); }
  .ov-kpis,
  .ov-cols--even,
  .ov-assets { grid-template-columns: minmax(0, 1fr); }
  .ov-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .ov-audit-row { grid-template-columns: 84px 68px minmax(0, 1fr); }
  .ov-audit-server,
  .ov-audit-ms { display: none; }
}
</style>
