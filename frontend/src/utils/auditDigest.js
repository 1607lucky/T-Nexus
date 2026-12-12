// 审计页的纯函数层：决策归并、文案、图表几何、筛选载荷、记录定位。
//
// 这些判断如果留在 .vue 里就只能靠「点一遍页面」验证：决策字符串有十几种别名、
// 柱宽要兜住 0 值、跳转定位要同时兼容审计 ID 与敏感捕获 ID。
// 抽成无副作用函数后，边界（空数据、别名、缺 ID）都能直接跑单测。

/** 决策别名 → 页面展示口径。后端历史数据里同一语义有多种写法，统一在这里收口。 */
const DECISION_ALIAS = {
  success: 'auto',
  auto: 'auto',
  approved: 'approved',
  manual: 'approved',
  denied: 'denied',
  rejected: 'denied',
  error: 'denied',
  timeout: 'denied',
  blocked: 'blocked',
  cancelled: 'cancelled',
  pending: 'cancelled',
  approval: 'cancelled',
}

/** 归一后的决策 → 中文标签 */
const DECISION_TEXT = {
  auto: '自动放行',
  approved: '已批准',
  denied: '已拒绝',
  blocked: '已拦截',
  cancelled: '已取消',
}

/** 筛选下拉的决策项（与归一后的口径一一对应） */
export const DECISION_OPTIONS = [
  { label: '自动放行', value: 'auto' },
  { label: '已批准', value: 'approved' },
  { label: '已拒绝', value: 'denied' },
  { label: '已拦截', value: 'blocked' },
  { label: '已取消', value: 'cancelled' },
]

/** 统计时间窗（天）；0 表示全部历史 */
export const STAT_DAY_OPTIONS = [1, 7, 30, 90, 0]

/** 趋势图最多展示的天数：全量范围的图会挤成一条线 */
export const TREND_DAYS = 14

/** 审计统计的空初值，保证首屏渲染时各处 map 都不用判空 */
export function emptyAuditStats() {
  return {
    days: 7,
    total: 0,
    auto: 0,
    approved: 0,
    denied: 0,
    blocked: 0,
    cancelled: 0,
    deniedRate: 0,
    avgMs: 0,
    byTool: [],
    byServer: [],
    byDecision: [],
    byDay: [],
    topReasons: [],
  }
}

/**
 * 决策别名归一：未知值原样返回，避免把新决策吞成空白。
 * @param {string} d 后端决策字符串
 * @returns {string} 归一后的决策口径
 */
export function normalizeDecision(d) {
  const key = String(d || '').trim()
  return DECISION_ALIAS[key] || key
}

/**
 * 决策中文标签
 * @param {string} d 后端决策字符串
 * @returns {string} 标签；无法识别时回退原值或「—」
 */
export function decisionLabel(d) {
  const key = normalizeDecision(d)
  return DECISION_TEXT[key] || key || '—'
}

/**
 * 结果摘要：折叠空白，超长截断
 * @param {{result?: string}|null} row 审计行
 * @param {number} [max] 最大字数
 * @returns {string} 单行摘要
 */
export function resultPreview(row, max = 48) {
  const text = String(row?.result || '')
    .replace(/\s+/g, ' ')
    .trim()
  if (!text) return '—'
  return text.length <= max ? text : `${text.slice(0, max)}…`
}

/**
 * 去掉空白后截断，用于拒因与工具名
 * @param {string} s 原始文案
 * @param {number} [max] 最大字数
 * @returns {string} 截断后的单行文本
 */
export function shortReason(s, max = 36) {
  const text = String(s || '')
    .replace(/\s+/g, ' ')
    .trim()
  if (text.length <= max) return text
  return `${text.slice(0, Math.max(0, max - 1))}…`
}

/**
 * JSON 美化：能解析就缩进，解析不了就原样给（半截 JSON 也要看得见）
 * @param {string} raw 原始文本
 * @returns {string} 展示用文本
 */
export function prettyJson(raw) {
  const text = String(raw || '').trim()
  if (!text) return ''
  try {
    return JSON.stringify(JSON.parse(text), null, 2)
  } catch {
    return text
  }
}

/**
 * 字节转可读大小
 * @param {number} n 字节数
 * @returns {string} 如 1.25 MB
 */
export function formatBytes(n) {
  const v = Number(n) || 0
  if (v < 1024) return `${v} B`
  if (v < 1024 * 1024) return `${(v / 1024).toFixed(1)} KB`
  if (v < 1024 * 1024 * 1024) return `${(v / (1024 * 1024)).toFixed(2)} MB`
  return `${(v / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

/**
 * 行主键：优先审计 ID；老数据没有 ID 时用「时间|工具|服务器」组合
 * @param {{id?: string, time?: string, tool?: string, server?: string}|null} row 审计行
 * @returns {string} 表格 row-key
 */
export function auditRowKey(row) {
  if (!row) return ''
  return row.id || `${row.time || ''}|${row.tool || ''}|${row.server || ''}`
}

/**
 * 占比文案
 * @param {number} value 分子
 * @param {number} total 分母
 * @returns {string} 如 42.0%
 */
export function percentOf(value, total) {
  const t = Number(total) || 0
  if (!t) return '0%'
  return `${(((Number(value) || 0) / t) * 100).toFixed(1)}%`
}

/**
 * 横条宽度：0 给 0%，非 0 至少 2%，避免「有一次调用但看不见」
 * 上限 100%：脏数据（分母缺失）不允许把条形画出轨道。
 * @param {number} value 当前值
 * @param {number} max 同组最大值
 * @returns {string} CSS 宽度
 */
export function barWidth(value, max) {
  const n = Number(value) || 0
  if (!n) return '0%'
  const width = Math.round((n / (Number(max) || n)) * 100)
  return `${Math.min(100, Math.max(2, width))}%`
}

/**
 * 趋势柱高度：0 也给 2px 基线，否则「今天没调用」和「今天不存在」看不出区别
 * @param {number} value 当日次数
 * @param {number} max 窗口内最大值
 * @param {number} [peak] 柱区总高（px）
 * @returns {string} CSS 高度
 */
export function trendHeight(value, max, peak = 46) {
  const n = Number(value) || 0
  if (!n) return '2px'
  const h = Math.round((n / (Number(max) || n)) * peak)
  return `${Math.min(peak, Math.max(4, h))}px`
}

/**
 * 统计面板图表的显示模型：截断 Top N 并算好各自上限
 * @param {object} stats 后端统计数据
 * @returns {{topTools: Array, maxToolCount: number, topReasons: Array, maxReasonCount: number, trendDays: Array, maxDayCount: number}}
 */
export function auditStatsView(stats) {
  const s = stats || {}
  const topTools = (s.byTool || []).slice(0, 6)
  const topReasons = (s.topReasons || []).slice(0, 5)
  const trendDays = (s.byDay || []).slice(-TREND_DAYS)
  return {
    topTools,
    maxToolCount: Math.max(1, ...topTools.map((b) => Number(b.count) || 0)),
    topReasons,
    maxReasonCount: Math.max(1, ...topReasons.map((b) => Number(b.count) || 0)),
    trendDays,
    maxDayCount: Math.max(1, ...trendDays.map((d) => Number(d.count) || 0)),
  }
}

/**
 * 统计抬头文案：说明当前聚合窗口
 * @param {number} days 窗口天数，0 为全部
 * @returns {string} 抬头
 */
export function governanceHeadline(days) {
  const d = Number(days) || 0
  return d > 0 ? `近 ${d} 天聚合 · 给人交差用` : '全部历史聚合 · 给人交差用'
}

/**
 * 一句话治理简报：总量构成 + 最常用工具 + 主要拒因
 * @param {object} stats 后端统计数据
 * @returns {string} 简报
 */
export function governanceBrief(stats) {
  const s = stats || {}
  const total = Number(s.total) || 0
  if (!total) return '所选范围内暂无调用。'
  const parts = [
    `共 ${total} 次：自动 ${Number(s.auto) || 0} · 人审放行 ${Number(s.approved) || 0} · 拒绝 ${Number(s.denied) || 0} · 拦截 ${Number(s.blocked) || 0}`,
  ]
  const tool = (s.byTool || [])[0]?.key
  const reason = (s.topReasons || [])[0]?.key
  if (tool) parts.push(`最常用 ${tool}`)
  if (reason) parts.push(`主要拒因「${shortReason(reason, 28)}」`)
  return parts.join(' · ')
}

/**
 * 存储用量胶囊文案
 * @param {{entries?: number, bytes?: number}} storage 存储信息
 * @returns {string} 如 12,345 条 · 3.20 MB
 */
export function storagePill(storage) {
  const entries = Number(storage?.entries || 0)
  const bytes = Number(storage?.bytes || 0)
  return `${entries.toLocaleString()} 条 · ${formatBytes(bytes)}`
}

/**
 * 列表总数：以存储条数为准，取不到时退化成当前页行数
 * @param {object} storage 存储信息
 * @param {number} rowCount 当前页行数
 * @returns {number} 分页总数
 */
export function totalApprox(storage, rowCount) {
  return Number(storage?.entries || rowCount || 0)
}

/**
 * 拼后端筛选载荷
 * @param {{keyword?: string, decision?: string, tool?: string, server?: string}} filter 筛选表单
 * @param {number} page 页码（从 1 开始）
 * @param {number} pageSize 每页条数
 * @returns {object} QueryMCPAuditFiltered 入参
 */
export function buildAuditFilter(filter, page, pageSize) {
  const f = filter || {}
  const size = Number(pageSize) || 0
  return {
    keyword: f.keyword || '',
    decision: f.decision || '',
    tool: f.tool || '',
    server: f.server || '',
    limit: size,
    offset: (Math.max(1, Number(page) || 1) - 1) * size,
  }
}

/**
 * 是否处于「无筛选首页」：实时新记录可以直接插表头，否则只提示条数
 * @param {{keyword?: string, decision?: string, tool?: string, server?: string}} filter 筛选表单
 * @param {number} page 当前页码
 * @returns {boolean}
 */
export function atLiveTop(filter, page) {
  const f = filter || {}
  return (Number(page) || 1) === 1 && !f.keyword && !f.decision && !f.tool && !f.server
}

/**
 * 新记录插入表头：同 ID 去重并保住分页长度
 * @param {Array<object>} rows 现有行
 * @param {object} entry 新审计
 * @param {number} pageSize 每页条数
 * @returns {Array<object>} 新数组（未命中时不返回原引用也要保持稳定）
 */
export function prependAuditRow(rows, entry, pageSize) {
  const list = Array.isArray(rows) ? rows : []
  if (!entry) return list
  if (entry.id && list.some((r) => r.id === entry.id)) return list
  const size = Number(pageSize) || list.length + 1
  return [entry, ...list].slice(0, size)
}

/**
 * 按审计 ID / 敏感捕获 ID / 关键词定位行
 * @param {Array<object>} rows 当前行
 * @param {{auditId?: string, sensitiveId?: string, keyword?: string}} target 定位条件
 * @returns {object|null} 命中的行
 */
export function findAuditEntry(rows, { auditId = '', sensitiveId = '', keyword = '' } = {}) {
  const list = Array.isArray(rows) ? rows : []
  const kw = String(auditId || sensitiveId || keyword || '').trim()
  return (
    list.find((r) => {
      if (!r) return false
      if (auditId && r.id === auditId) return true
      if (sensitiveId && Array.isArray(r.sensitiveIds) && r.sensitiveIds.includes(sensitiveId)) return true
      return !!kw && r.id === kw
    }) || null
  )
}

/**
 * 展开/收起一行：始终单行展开，点已展开的行则收起
 * @param {Array<string>} expandedKeys 现有展开键
 * @param {object} row 目标行
 * @returns {Array<string>} 新的展开键
 */
export function toggleExpandedRow(expandedKeys, row) {
  const key = auditRowKey(row)
  if (!key) return Array.isArray(expandedKeys) ? expandedKeys : []
  return (expandedKeys || []).includes(key) ? [] : [key]
}

/**
 * 空初值表单：重置筛选时用
 * @returns {{keyword: string, decision: string, tool: string, server: string}}
 */
export function blankAuditFilter() {
  return { keyword: '', decision: '', tool: '', server: '' }
}
