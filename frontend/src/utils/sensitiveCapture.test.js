import { describe, expect, it } from 'vitest'
import {
  countSensitiveByStatus,
  filterSensitiveItems,
  sensitiveStatusLabel,
} from './sensitiveCapture.js'

describe('sensitiveCapture', () => {
  const list = [
    { id: '1', status: 'active' },
    { id: '2', status: 'expired' },
    { id: '3', status: 'discarded' },
    { id: '4' },
  ]

  it('labels', () => {
    expect(sensitiveStatusLabel('active')).toBe('激活')
    expect(sensitiveStatusLabel('expired')).toBe('已过期')
  })

  it('counts', () => {
    expect(countSensitiveByStatus(list)).toEqual({
      active: 2,
      expired: 1,
      discarded: 1,
      all: 4,
    })
  })

  it('filters', () => {
    expect(filterSensitiveItems(list, 'active').map((x) => x.id)).toEqual(['1', '4'])
    expect(filterSensitiveItems(list, 'expired')).toHaveLength(1)
  })
})
