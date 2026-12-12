import { formatTime } from './formatTime'

// 概览页的纯函数层：所有「拿数据算出该显示什么」的判断都在这里。
//
// 概览要同时汇总审批倒计时、7 日趋势补齐、告警去重、上手步骤完成度……
// 这些判断如果留在 .vue 里，只能靠「刷新一下看看」验证；抽成纯函数后
// 时间边界（跨天、过期、缺日期）可以脱离界面直接跑单测。

/** 空审批列表的兜底，避免各处 `|| []` 散落 */
const EMPTY = []

/**
 * 今日日期抬头：`2026-12-12 周六`。
 * @param {Date} now 当前时间
 * @returns {string} 显示用日期
 */
export function formatDateLabel(now = new Date()) {
  const pad = (n) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} 周${'日一二三四五六'[now.getDay()]}`
}

/**
 * 顶部分区标题：加载中 / 离线 / 有待审 / 一切就绪。
 * @param {{ loaded: boolean, online: boolean, pendingCount: number }} ctx 页面状态
 * @returns {string} 标题文案
 */
export function heroTitle({ loaded, online, pendingCount }) {
  if (!loaded) return '正在汇总工作台…'
  if (!online) return 'MCP 服务未运行'
  if (pendingCount > 0) return `${pendingCount} 项操作等待确认`
  return '一切就绪'
}

/**
 * 标题下的一句话说明，与标题同源，保证两者不打架。
 * @param {{ loaded: boolean, online: boolean, pendingCount: number, toolCount?: number, tokenCount?: number }} ctx 页面状态
 * @returns {string} 说明文案
 */
export function heroDesc({ loaded, online, pendingCount, toolCount = 0, tokenCount = 0 }) {
  if (!loaded) return '正在读取 MCP 状态、调用统计与最近的运行记录。'
  if (!online) return '启动 MCP 服务后，客户端才能发现你的工具、资产与流水线。'
  if (pendingCount > 0) return '审批通过后调用会立即恢复；也可以在「审批」页批量处理。'
  return `${toolCount} 项工具正为 ${tokenCount} 个访问令牌提供能力，当前没有待处理事项。`
}

/**
 * 顶部告警条：备份到期与迁移自检合并去重。
 * 备份提示往往同时出现在 healthIssues 里，直接拼会显示两遍同一件事。
 * @param {{ backupDue: boolean, backupHint: string, healthIssues: string[] }} input 数据源
 * @returns {Array<{ text: string, warn: boolean, action?: string }>} 告警行
 */
export function buildAlertRows({ backupDue, backupHint, healthIssues = EMPTY }) {
  const rows = []
  const backupText = String(backupHint || '').trim() || '建议尽快导出加密配置备份'
  if (backupDue) rows.push({ text: backupText, warn: true, action: 'backup' })
  ;(healthIssues || EMPTY).forEach((msg) => {
    const text = String(msg || '').trim()
    if (!text) return
    // 已经由备份行表达过的内容不再重复
    if (backupDue && (text === backupText || text.includes('加密配置备份') || text.includes('距上次备份'))) return
    // 凭据库锁定属于「需要解锁」的即时状态，不占告警位
    if (text.includes('凭据库已锁定') || text.includes('未解锁')) return
    rows.push({ text, warn: false })
  })
  return rows
}

/**
 * 平均耗时拆成数值 + 单位：≥1s 用秒保留两位，否则毫秒取整。
 * @param {number} ms 平均毫秒数
 * @returns {{ value: number, unit: string }} 显示用数值与单位
 */
export function formatAvg(ms) {
  const n = Number(ms) || 0
  if (n >= 1000) return { value: Math.round(n / 10) / 100, unit: 's' }
  return { value: Math.round(n), unit: 'ms' }
}

/**
 * 近 N 天趋势补齐：后端只返回有记录的天，缺的补 0，避免柱子忽宽忽窄。
 * @param {Array<{ key: string, count?: number, denied?: number }>} byDay 后端统计
 * @param {number} now 当前时间戳（注入以便测试跨天）
 * @param {number} days 天数
 * @returns {Array<{ key: string, count: number, denied: number }>} 从旧到新
 */
export function buildTrend(byDay, now = Date.now(), days = 7) {
  const map = new Map((byDay || EMPTY).map((b) => [String(b?.key || '').slice(0, 10), b]))
  const out = []
  const pad = (n) => String(n).padStart(2, '0')
  for (let i = days - 1; i >= 0; i -= 1) {
    const d = new Date(now - i * 86400000)
    const key = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
    const hit = map.get(key)
    out.push({ key, count: Number(hit?.count) || 0, denied: Number(hit?.denied) || 0 })
  }
  return out
}

/**
 * 剩余毫秒 → `m:ss`；已过期返回 0。
 * @param {string} expiresAt 服务端给出的到期时间
 * @param {number} now 当前时间戳
 * @returns {number} 剩余秒数（≥0）
 */
export function leftSeconds(expiresAt, now) {
  const end = Date.parse(expiresAt || '')
  if (!Number.isFinite(end)) return 0
  return Math.max(0, Math.round((end - now) / 1000))
}

/**
 * 秒数 → `m:ss` 倒计时文本，0 显示「过期」。
 * @param {number} secs 剩余秒数
 * @param {string} expiredText 过期时显示的文字
 * @returns {string} 倒计时文本
 */
export function countdownText(secs, expiredText = '过期') {
  if (!(secs > 0)) return expiredText
  const m = Math.floor(secs / 60)
  const s = String(secs % 60).padStart(2, '0')
  return `${m}:${s}`
}

/**
 * 审批摘要：工具 · 目标 · 原因（或「缺 intent」提示）。
 * @param {object} item 审批项
 * @returns {string} 单行摘要
 */
export function impactSummary(item) {
  if (!item) return ''
  const tool = item.toolDesc || item.tool || '工具'
  const target = item.server || item.target || ''
  const intent = String(item.intent || '').trim().split('\n')[0]
  const why = intent || item.reason || (item.isDanger ? '高风险操作' : '待确认')
  const missing = String(item.intent || '').trim() ? '' : ' · 缺 intent'
  return [tool, target, why].filter(Boolean).join(' · ') + missing
}

/**
 * 审批列表 → 带倒计时与摘要的行（首页只取前几条）。
 * @param {Array<object>} approvals 审批列表
 * @param {number} now 当前时间戳
 * @param {number} limit 最多几条
 * @returns {Array<object>} 展示行
 */
export function buildApprovalRows(approvals, now, limit = 4) {
  return (approvals || EMPTY).slice(0, limit).map((a) => {
    const leftSecs = leftSeconds(a?.expiresAt, now)
    return { ...a, leftSecs, leftText: countdownText(leftSecs), summary: impactSummary(a) }
  })
}

/**
 * 最紧急的一条审批：剩余时间最少者（到期优先）。
 * @param {Array<object>} approvals 审批列表
 * @param {number} now 当前时间戳
 * @returns {object|null} 带 leftSecs / leftText / summary 的审批项
 */
export function pickUrgentApproval(approvals, now) {
  const list = (approvals || EMPTY)
    .map((a) => {
      const end = Date.parse(a?.expiresAt || '')
      const leftSecs = Number.isFinite(end)
        ? Math.max(0, Math.round((end - now) / 1000))
        : Number.MAX_SAFE_INTEGER
      return { ...a, leftSecs, summary: impactSummary(a) }
    })
    .sort((x, y) => x.leftSecs - y.leftSecs)
  const top = list[0]
  if (!top) return null
  return { ...top, leftText: top.leftSecs > 0 ? `剩余 ${countdownText(top.leftSecs)}` : '已到期' }
}

/** 运行状态 → 文案 / 色调 / 圆点样式；未知状态原样回显 */
const RUN_META = {
  running: { label: '运行中', tone: 'warn', dot: 'on pulse' },
  pending: { label: '排队中', tone: 'warn', dot: 'warn' },
  success: { label: '成功', tone: 'ok', dot: 'on' },
  failed: { label: '失败', tone: 'danger', dot: 'err' },
  cancelled: { label: '已取消', tone: 'muted', dot: 'off' },
  skipped: { label: '已跳过', tone: 'muted', dot: 'off' },
}

/** 审计决策 → 文案 / 色调 */
const DECISION_META = {
  auto: { label: '自动放行', tone: 'ok' },
  approved: { label: '已批准', tone: 'ok' },
  denied: { label: '已拒绝', tone: 'danger' },
  blocked: { label: '已拦截', tone: 'warn' },
  cancelled: { label: '已取消', tone: 'muted' },
}

/**
 * 运行状态元数据。
 * @param {string} status 后端状态
 * @returns {{ label: string, tone: string, dot: string }} 展示元数据
 */
export function runMeta(status) {
  return RUN_META[status] || { label: status || '未知', tone: 'muted', dot: 'off' }
}

/**
 * 审计决策元数据。
 * @param {string} decision 后端决策
 * @returns {{ label: string, tone: string }} 展示元数据
 */
export function decisionMeta(decision) {
  return DECISION_META[decision] || { label: decision || '记录', tone: 'muted' }
}

/**
 * 列表里的短文本：压掉换行与多余空格，超长截断加省略号。
 * @param {string} s 原文
 * @param {number} max 最大长度
 * @returns {string} 可单行显示的文本
 */
export function shortText(s, max = 28) {
  const t = String(s || '')
    .replace(/\s+/g, ' ')
    .trim()
  if (t.length <= max) return t
  return `${t.slice(0, Math.max(0, max - 1))}…`
}

/**
 * 时间戳 → `MM-DD HH:mm`（首页空间紧，不显示年份）。
 * @param {string|number} t 时间
 * @returns {string} 短时间
 */
export function shortTime(t) {
  const s = formatTime(t)
  return s === '—' ? '—' : s.slice(5, 16)
}

/**
 * 上手四步的完成度。
 * 每一步只依赖一个可观测事实，避免「看起来做完了」的假完成。
 * @param {object} input 数据快照
 * @returns {Array<{ id: string, n: number, done: boolean, title: string, hint: string, nav: string, cta: string }>} 步骤
 */
export function buildSetupSteps({ servers, databases, clients, status, digest, stats, auditRows }) {
  const hasAsset = (servers?.length || 0) + (databases?.length || 0) > 0
  const linked = (clients || EMPTY).some((c) => c?.linked) || (Number(status?.tokenCount) || 0) > 0
  const tried =
    (Number(digest?.mcpCalls) || 0) > 0 ||
    (Number(stats?.total) || 0) > 0 ||
    (auditRows || EMPTY).some((e) => ['nexus_ping', 'list_servers', 'list_databases'].includes(e?.tool))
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
}

/**
 * 治理四格：自动 / 人审 / 拒绝 / 拦截。
 * @param {object} stats 审计统计
 * @returns {Array<{ label: string, value: number }>} 指标
 */
export function buildMetrics(stats) {
  return [
    { label: '自动放行', value: Number(stats?.auto) || 0 },
    { label: '人工批准', value: Number(stats?.approved) || 0 },
    { label: '拒绝', value: Number(stats?.denied) || 0 },
    { label: '拦截', value: Number(stats?.blocked) || 0 },
  ]
}

/**
 * 治理一句话总结：总数与四类构成。
 * @param {object} stats 审计统计
 * @returns {string} 说明文案
 */
export function governanceHeadline(stats) {
  const a = Number(stats?.auto) || 0
  const p = Number(stats?.approved) || 0
  const d = Number(stats?.denied) || 0
  const b = Number(stats?.blocked) || 0
  const total = Number(stats?.total) || a + p + d + b
  if (!total) return '近 7 日暂无调用记录'
  return `共 ${total} 次：自动 ${a} · 人审放行 ${p} · 拒绝 ${d} · 拦截 ${b}`
}

/**
 * 今日调用总数与来源数。
 * @param {Record<string, number>} usage 按来源的计数
 * @returns {{ total: number, sources: number }} 汇总
 */
export function summarizeUsage(usage) {
  const entries = Object.values(usage || {})
  return {
    total: entries.reduce((s, n) => s + (Number(n) || 0), 0),
    sources: Object.keys(usage || {}).length,
  }
}

/**
 * 拒绝率百分比（一位小数）。
 * @param {number} rate 0–1 的比率
 * @returns {number} 百分数
 */
export function deniedPercent(rate) {
  return Math.round((Number(rate) || 0) * 1000) / 10
}
