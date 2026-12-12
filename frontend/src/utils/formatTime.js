/**
 * 统一时间展示：YYYY-MM-DD HH:mm:ss（本地时区）
 * @param {string|number|Date|null|undefined} t
 * @returns {string}
 */
export function formatTime(t) {
  if (t == null || t === '') return '—'
  if (t instanceof Date) {
    return Number.isNaN(t.getTime()) ? '—' : formatDate(t)
  }
  if (typeof t === 'number') {
    const ms = t > 1e12 ? t : t * 1000
    const d = new Date(ms)
    return Number.isNaN(d.getTime()) ? '—' : formatDate(d)
  }
  const s = String(t).trim()
  if (!s) return '—'
  if (/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}/.test(s)) {
    return s.slice(0, 19)
  }
  const d = new Date(s)
  if (!Number.isNaN(d.getTime())) {
    return formatDate(d)
  }
  const fallback = s
    .replace('T', ' ')
    .replace(/\.\d+/, '')
    .replace(/[Zz]$/, '')
    .replace(/[+-]\d{2}:\d{2}$/, '')
    .trim()
  return fallback.slice(0, 19) || '—'
}

function formatDate(d) {
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

/**
 * 只取时分秒（对话气泡里的时间戳，日期由会话本身决定）
 * @param {string|number|Date|null|undefined} t
 * @returns {string} 无法解析时返回空串
 */
export function formatClock(t) {
  const d = toDate(t)
  if (!d) return ''
  const p = (n) => String(n).padStart(2, '0')
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

/**
 * 会话列表时间：当天只给时分，跨天补月/日
 * @param {string|number|Date|null|undefined} t
 * @returns {string} 无法解析时返回空串
 */
export function formatSessionTime(t) {
  const d = toDate(t)
  if (!d) return ''
  const p = (n) => String(n).padStart(2, '0')
  const hm = `${p(d.getHours())}:${p(d.getMinutes())}`
  if (d.toDateString() === new Date().toDateString()) return hm
  return `${d.getMonth() + 1}/${d.getDate()} ${hm}`
}

/**
 * 解析成 Date，无法解析返回 null（不猜时区，交给 Date 的默认行为）
 * @param {string|number|Date|null|undefined} t
 * @returns {Date|null}
 */
function toDate(t) {
  if (t == null || t === '') return null
  const d = t instanceof Date ? t : new Date(t)
  return Number.isNaN(d.getTime()) ? null : d
}
