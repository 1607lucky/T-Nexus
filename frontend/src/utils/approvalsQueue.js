// 审批队列的纯函数层：筛选、排序、倒计时、影响面摘要、页头配额说明。
//
// 审批页要同时处理「风险优先、剩余时间优先、筛选后批量、超时标红」，
// 这些判断全靠时间与状态组合，点一遍界面验不完；抽出纯函数后
// 可以注入 now 直接测边界（59 秒 / 120 秒 / 已过期）。

/** 剩余秒数阈值：低于它算「即将超时」（页头 chip 与标红共用） */
export const SOON_SECONDS = 120

/** 剩余秒数阈值：低于它行内倒计时标红 */
export const URGENT_SECONDS = 60

/** 风险筛选的取值（顺序即下拉顺序） */
export const RISK_OPTIONS = [
  { label: '全部风险', value: 'all' },
  { label: '仅高风险', value: 'danger' },
  { label: '即将超时', value: 'soon' },
  { label: '缺 intent', value: 'nointent' },
  { label: '有 intent', value: 'intent' },
]

/**
 * 在给定时刻的剩余秒数。
 * 服务端给的 `remainingSecs` 只在没有绝对到期时间时兜底，
 * 有 `expiresAt` 就按本地时钟重算——否则页面开着会一直显示初值。
 * @param {object} row 审批项
 * @param {number} now 当前时间戳
 * @returns {number} 剩余秒数（≥0）
 */
export function remainSeconds(row, now) {
  const t = Date.parse(row?.expiresAt || '')
  if (!Number.isFinite(t)) return Math.max(0, Number(row?.remainingSecs) || 0)
  return Math.max(0, Math.round((t - now) / 1000))
}

/**
 * 剩余秒数 → `m:ss`。
 * @param {number} sec 秒数
 * @returns {string} 展示文本
 */
export function formatRemain(sec) {
  const s = Math.max(0, Number(sec) || 0)
  const m = Math.floor(s / 60)
  return `${m}:${String(s % 60).padStart(2, '0')}`
}

/**
 * 影响面一句话：工具 · 目标 · 原因（缺 intent 时点明）。
 * @param {object} row 审批项
 * @returns {string} 单行摘要
 */
export function impactOf(row) {
  const tool = row?.toolDesc || row?.tool || '工具'
  const target = row?.server || ''
  const intent = String(row?.intent || '').trim().split('\n')[0]
  const why = intent || row?.reason || (row?.isDanger ? '高风险操作' : '待确认')
  const miss = String(row?.intent || '').trim() ? '' : ' · 缺 intent'
  return [tool, target, why].filter(Boolean).join(' · ') + miss
}

/**
 * 审批项是否命中当前筛选。
 * `soon` 需要当前时刻才能判断，所以由调用方传入 now（缺省则只按其他条件筛）。
 * @param {object} row 审批项
 * @param {{ risk: string, source: string, tool: string, server: string, keyword: string }} filters 筛选条件
 * @param {number} [now] 当前时间戳，用于「即将超时」判断
 * @returns {boolean} 是否保留
 */
export function matchApproval(row, filters, now) {
  const { risk, source, tool, server, keyword } = filters || {}
  if (risk === 'danger' && !row?.isDanger) return false
  if (risk === 'soon') {
    if (!Number.isFinite(now)) return false
    if (remainSeconds(row, now) >= SOON_SECONDS) return false
  }
  if (risk === 'nointent' && row?.intent) return false
  if (risk === 'intent' && !row?.intent) return false
  if (source && (row?.source || 'MCP') !== source) return false
  if (tool && row?.tool !== tool) return false
  if (server && row?.server !== server) return false
  const kw = String(keyword || '').trim().toLowerCase()
  if (kw) {
    const hay = [row?.tool, row?.intent, row?.summary, row?.preview, row?.server, row?.toolDesc, row?.source]
      .filter(Boolean)
      .join(' ')
      .toLowerCase()
    if (!hay.includes(kw)) return false
  }
  return true
}

/**
 * 筛选 + 排序：高风险优先，其次剩余时间短的排前面。
 * 排序把「最该先处理的」顶到最上面，用户从上往下点就行。
 * @param {Array<object>} items 全部待审
 * @param {{ risk: string, source: string, tool: string, server: string, keyword: string }} filters 筛选条件
 * @param {number} now 当前时间戳
 * @returns {Array<object>} 展示顺序
 */
export function filterApprovals(items, filters, now) {
  return (items || [])
    .filter((r) => matchApproval(r, filters, now))
    .slice()
    .sort((a, b) => {
      const da = a?.isDanger ? 0 : 1
      const db = b?.isDanger ? 0 : 1
      if (da !== db) return da - db
      return remainSeconds(a, now) - remainSeconds(b, now)
    })
}

/**
 * 页头 chip：只标关键信号，避免与标题说明重复。
 * @param {Array<object>} items 全部待审
 * @param {number} now 当前时间戳
 * @returns {string[]} chip 文案
 */
export function buildDutyChips(items, now) {
  const list = items || []
  if (!list.length) return []
  const soon = list.filter((r) => remainSeconds(r, now) < SOON_SECONDS).length
  const danger = list.filter((r) => r?.isDanger).length
  const noIntent = list.filter((r) => !String(r?.intent || '').trim()).length
  const out = []
  if (soon) out.push(`${soon} 条将超时`)
  if (danger) out.push(`${danger} 条高风险`)
  if (noIntent) out.push(`${noIntent} 条缺 intent`)
  return out
}

/**
 * 页头说明：数量 + 需要先看的信号 + 处理建议。
 * @param {Array<object>} items 全部待审
 * @param {number} now 当前时间戳
 * @returns {string} 说明文案
 */
export function buildDutyLine(items, now) {
  const list = items || []
  if (!list.length) return '待人确认的操作会排在这里 · 超时自动拒绝'
  const soon = list.filter((r) => remainSeconds(r, now) < SOON_SECONDS).length
  const danger = list.filter((r) => r?.isDanger).length
  const tip = danger ? '优先看高风险' : '按剩余时间处理'
  const parts = [`${list.length} 条待审`]
  if (soon) parts.push(`${soon} 条将超时`)
  if (danger) parts.push(`${danger} 条高风险`)
  parts.push(tip)
  return parts.join(' · ')
}

/**
 * 表格行样式：高风险 / 即将超时 / 当前选中。
 * @param {object} row 行数据
 * @param {string} currentId 当前详情项 id
 * @param {number} now 当前时间戳
 * @returns {string} class 串
 */
export function approvalRowClass(row, currentId, now) {
  const cls = []
  if (row?.isDanger) cls.push('row-danger')
  if (remainSeconds(row, now) < URGENT_SECONDS) cls.push('row-urgent')
  if (currentId && currentId === row?.id) cls.push('row-current')
  return cls.join(' ')
}

/**
 * 参数 JSON 美化；解析失败原样返回，绝不吞掉用户数据。
 * @param {string} raw 原始 JSON 串
 * @returns {string} 美化结果
 */
export function prettyJson(raw) {
  if (!raw) return ''
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return String(raw)
  }
}

/**
 * 从待审列表里派生下拉可选项（去重 + 排序）。
 * @param {Array<object>} items 全部待审
 * @returns {{ tools: string[], servers: string[], sources: string[] }} 选项
 */
export function buildFilterOptions(items) {
  const list = items || []
  return {
    tools: [...new Set(list.map((x) => x?.tool).filter(Boolean))].sort(),
    servers: [...new Set(list.map((x) => x?.server).filter(Boolean))].sort(),
    // 「内置 AI」单独占一项，这里不再重复列出
    sources: [...new Set(list.map((x) => x?.source || 'MCP').filter((s) => s && s !== '内置 AI'))].sort(),
  }
}

/**
 * 是否有任何筛选条件生效（决定批量按钮的措辞：全部 / 筛选）。
 * @param {{ risk: string, source: string, tool: string, server: string, keyword: string }} filters 筛选条件
 * @returns {boolean} 是否在筛选状态
 */
export function hasActiveFilter(filters) {
  const f = filters || {}
  return (
    (f.risk || 'all') !== 'all' ||
    !!f.source ||
    !!f.tool ||
    !!f.server ||
    !!String(f.keyword || '').trim()
  )
}
