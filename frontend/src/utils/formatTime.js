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
