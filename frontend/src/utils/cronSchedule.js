// 定时调度的纯函数层：cron 解析、友好编辑器回填、触发时间的人话描述。
//
// 这里只有「字符串进来、字符串出去」的判断，不碰 ref、不碰 App 调用，
// 所以可以脱离界面直接跑单测——cron 的边界（按小时的大步长、周字段 0 与 7、区间写法）
// 靠点界面是验不完的。
//
// 约定：识别不了的表达式一律回 { mode: 'custom' }，由调用方回落到原文，
// 绝不猜——猜错会把用户原本的语义改窄。

/** 星期选项（0 = 周日，与 cron 周字段一致） */
export const WEEKDAYS = [
  { label: '日', value: 0 },
  { label: '一', value: 1 },
  { label: '二', value: 2 },
  { label: '三', value: 3 },
  { label: '四', value: 4 },
  { label: '五', value: 5 },
  { label: '六', value: 6 },
]

/** 星期的中文全称，索引即 getDay() */
export const WEEKDAY_NAMES = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']

/** 星期的中文简称（单字），用于紧凑的「周X」 */
const WEEKDAY_SHORT = ['日', '一', '二', '三', '四', '五', '六']

/** 友好编辑器可切换的频率 */
export const SCHEDULE_MODES = ['daily', 'weekly', 'monthly', 'interval', 'custom']

/**
 * 两位补零
 * @param {number} n 数字
 * @returns {string}
 */
export function pad2(n) {
  return String(n).padStart(2, '0')
}

/**
 * 拆 "HH:mm"，非法值回落到 03:00
 * @param {string} v 时间串
 * @returns {{h: number, m: number}}
 */
export function timeParts(v) {
  const m = /^(\d{1,2}):(\d{2})$/.exec(String(v || '').trim())
  if (!m) return { h: 3, m: 0 }
  return { h: Math.min(23, parseInt(m[1], 10)), m: Math.min(59, parseInt(m[2], 10)) }
}

/**
 * 识别常见 cron 形态，用于把已存的表达式回填到友好编辑器
 * @param {string} cron 五段式表达式
 * @returns {{mode: string, time?: string, minutes?: number, hours?: number, weekdays?: Array<number>, monthDay?: number}}
 */
export function analyzeCron(cron) {
  const parts = String(cron || '').trim().split(/\s+/)
  if (parts.length !== 5) return { mode: 'custom' }
  const [min, hour, dom, mon, dow] = parts
  const isNum = (v) => /^\d+$/.test(v)
  const star = (v) => v === '*'
  if (star(dom) && star(mon) && star(dow)) {
    if (star(min) && star(hour)) return { mode: 'interval', minutes: 1 }
    const mm = /^\*\/(\d+)$/.exec(min)
    if (mm && star(hour)) return { mode: 'interval', minutes: parseInt(mm[1], 10) }
    if (min === '0' && star(hour)) return { mode: 'interval', hours: 1 }
    const hh = /^\*\/(\d+)$/.exec(hour)
    if (min === '0' && hh) return { mode: 'interval', hours: parseInt(hh[1], 10) }
    if (isNum(min) && isNum(hour)) {
      const h = parseInt(hour, 10)
      const m = parseInt(min, 10)
      if (h > 23 || m > 59) return { mode: 'custom' }
      return { mode: 'daily', time: `${pad2(h)}:${pad2(m)}` }
    }
    return { mode: 'custom' }
  }
  if (!isNum(min) || !isNum(hour)) return { mode: 'custom' }
  const h = parseInt(hour, 10)
  const m = parseInt(min, 10)
  if (h > 23 || m > 59) return { mode: 'custom' }
  const time = `${pad2(h)}:${pad2(m)}`
  if (star(dom) && star(mon)) {
    // 只认纯数字与逗号列表；1-5 这类交给自定义，避免回填时把语义改窄
    if (!/^\d+(?:,\d+)*$/.test(dow)) return { mode: 'custom' }
    const days = dow
      .split(',')
      .map((v) => parseInt(v, 10))
      .map((v) => (v === 7 ? 0 : v))
      .filter((v) => Number.isInteger(v) && v >= 0 && v <= 6)
    if (days.length) return { mode: 'weekly', time, weekdays: [...new Set(days)].sort((a, b) => a - b) }
    return { mode: 'custom' }
  }
  if (star(mon) && star(dow) && isNum(dom)) {
    const d = parseInt(dom, 10)
    if (d >= 1 && d <= 31) return { mode: 'monthly', time, monthDay: d }
  }
  return { mode: 'custom' }
}

/**
 * 给人看的摘要；识别不了就返回空串，由调用方回落到原始表达式
 * @param {string} cron 五段式表达式
 * @returns {string}
 */
export function describeCron(cron) {
  const info = analyzeCron(cron)
  if (info.mode === 'interval') {
    if (info.minutes) return info.minutes === 1 ? '每分钟' : `每 ${info.minutes} 分钟`
    return info.hours === 1 ? '每小时' : `每 ${info.hours} 小时`
  }
  if (info.mode === 'daily') return `每天 ${info.time}`
  if (info.mode === 'weekly') return `每${info.weekdays.map((d) => WEEKDAY_NAMES[d]).join('、')} ${info.time}`
  if (info.mode === 'monthly') return `每月 ${info.monthDay} 日 ${info.time}`
  return ''
}

/**
 * 由友好编辑器的选项拼出 cron
 * @param {{mode: string, time?: string, weekdays?: Array<number>, monthDay?: number, interval?: number, intervalUnit?: string, cron?: string}} o 选项
 * @returns {string}
 */
export function cronFromOptions(o = {}) {
  const { h, m } = timeParts(o.time)
  if (o.mode === 'daily') return `${m} ${h} * * *`
  if (o.mode === 'weekly') {
    const days = [...new Set(o.weekdays || [])].sort((a, b) => a - b)
    return days.length ? `${m} ${h} * * ${days.join(',')}` : ''
  }
  if (o.mode === 'monthly') return `${m} ${h} ${o.monthDay || 1} * *`
  if (o.mode === 'interval') {
    const max = o.intervalUnit === 'hour' ? 23 : 59
    const n = Math.min(max, Math.max(1, Number(o.interval) || 1))
    if (o.intervalUnit === 'hour') return n === 1 ? '0 * * * *' : `0 */${n} * * *`
    return n === 1 ? '* * * * *' : `*/${n} * * * *`
  }
  return String(o.cron || '').trim()
}

/**
 * 分钟换到小时时把超出范围的值收进 23，避免生成「45 小时」这种无效步长
 * @param {number} value 当前间隔值
 * @param {string} unit 新单位（minute | hour）
 * @returns {number} 收拢后的值
 */
export function clampInterval(value, unit) {
  const max = unit === 'hour' ? 23 : 59
  return Number(value) > max ? max : Number(value)
}

/**
 * ISO 时间对应的「周X」
 * @param {string} iso 时间串
 * @returns {string}
 */
export function weekdayOf(iso) {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return `周${WEEKDAY_SHORT[d.getDay()]}`
}

/**
 * 相对时间：今天/明天/后天 / N 天后 / 仅时分
 * @param {string} iso 时间串
 * @returns {string}
 */
export function relativeFire(iso) {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const now = new Date()
  const startToday = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const startThat = new Date(d.getFullYear(), d.getMonth(), d.getDate())
  const dayDiff = Math.round((startThat - startToday) / 86400000)
  const hm = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  if (dayDiff === 0) return `今天 ${hm}`
  if (dayDiff === 1) return `明天 ${hm}`
  if (dayDiff === 2) return `后天 ${hm}`
  if (dayDiff > 2 && dayDiff < 14) return `${dayDiff} 天后 ${hm}`
  return hm
}

/**
 * 「定时已停」的浮层文案
 * @param {object} row 流水线行
 * @returns {string}
 */
export function scheduleOffTip(row) {
  const friendly = describeCron(row?.schedule?.cron)
  return friendly
    ? `定时已停用（原定${friendly}），打开编辑可一键重开`
    : '定时已停用（cron 保留），打开编辑可一键重开'
}

/**
 * 「定时中」的浮层内容（HTML，供 raw-content tooltip）
 * @param {object} row 流水线行
 * @param {object} info 该行的触发预览
 * @param {(t: string) => string} fmtTime 时间格式化
 * @param {number} [n] 预览条数
 * @returns {string}
 */
export function scheduleTip(row, info, fmtTime, n = 8) {
  const s = row?.schedule
  if (!s?.enabled) return ''
  const friendly = describeCron(s.cron)
  const lines = [
    `<div>${friendly ? `${friendly}（<code>${s.cron}</code>）` : `cron：<code>${s.cron}</code>`}</div>`,
    `<div>时区：${s.timezone || '本机'}</div>`,
  ]
  const nextList = info?.valid && info.next?.length ? info.next.slice(0, n) : []
  if (nextList.length) {
    lines.push('<div style="margin-top:4px">接下来：</div>')
    nextList.forEach((t, i) => {
      lines.push(`<div>${i + 1}. ${fmtTime(t)} · ${relativeFire(t)} · ${weekdayOf(t)}</div>`)
    })
  } else if (info?.error) {
    lines.push(`<div>预览失败：${info.error}</div>`)
  }
  return lines.join('')
}
