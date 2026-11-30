/**
 * 出口脱敏捕获列表：状态文案 / 筛选 / 计数（纯函数，便于单测与视图复用）
 */

export function sensitiveStatusLabel(status) {
  switch (String(status || '').trim()) {
    case 'active':
      return '激活'
    case 'expired':
      return '已过期'
    case 'discarded':
      return '假阳性'
    default:
      return status || '—'
  }
}

export function sensitiveStatusTag(status) {
  switch (String(status || '').trim()) {
    case 'active':
      return 'success'
    case 'expired':
      return 'info'
    case 'discarded':
      return 'warning'
    default:
      return 'info'
  }
}

export function countSensitiveByStatus(list) {
  const items = Array.isArray(list) ? list : []
  let active = 0
  let expired = 0
  let discarded = 0
  for (const it of items) {
    const st = String(it?.status || 'active')
    if (st === 'expired') expired++
    else if (st === 'discarded') discarded++
    else active++
  }
  return { active, expired, discarded, all: items.length }
}

export function filterSensitiveItems(list, filter) {
  const items = Array.isArray(list) ? list : []
  const f = String(filter || 'all')
  if (f === 'all') return items
  return items.filter((it) => {
    const st = String(it?.status || 'active')
    if (f === 'active') return st === 'active' || st === ''
    return st === f
  })
}
