import { describe, expect, it } from 'vitest'
import {
  analyzeCron,
  clampInterval,
  cronFromOptions,
  describeCron,
  relativeFire,
  scheduleOffTip,
  scheduleTip,
  timeParts,
  weekdayOf,
} from './cronSchedule'

// cron 的坑集中在「回填不能改窄语义」和「拼出来的表达式必须合法」两端，
// 这两端靠点界面验不出来，所以逐条钉住。

describe('timeParts', () => {
  it('解析正常时间', () => {
    expect(timeParts('03:05')).toEqual({ h: 3, m: 5 })
    expect(timeParts('23:59')).toEqual({ h: 23, m: 59 })
  })

  it('非法输入回落到 03:00', () => {
    expect(timeParts('')).toEqual({ h: 3, m: 0 })
    expect(timeParts('abc')).toEqual({ h: 3, m: 0 })
    expect(timeParts('3:5')).toEqual({ h: 3, m: 0 })
  })

  it('越界值收进边界而不是丢成默认', () => {
    expect(timeParts('99:99')).toEqual({ h: 23, m: 59 })
  })
})

describe('analyzeCron', () => {
  it('识别每天', () => {
    expect(analyzeCron('30 3 * * *')).toEqual({ mode: 'daily', time: '03:30' })
  })

  it('识别每分钟与按分钟间隔', () => {
    expect(analyzeCron('* * * * *')).toEqual({ mode: 'interval', minutes: 1 })
    expect(analyzeCron('*/15 * * * *')).toEqual({ mode: 'interval', minutes: 15 })
  })

  it('识别每小时与按小时间隔', () => {
    expect(analyzeCron('0 * * * *')).toEqual({ mode: 'interval', hours: 1 })
    expect(analyzeCron('0 */6 * * *')).toEqual({ mode: 'interval', hours: 6 })
  })

  it('识别每周并把 7 归一成 0（周日）', () => {
    expect(analyzeCron('0 9 * * 1,3,7')).toEqual({ mode: 'weekly', time: '09:00', weekdays: [0, 1, 3] })
  })

  it('识别每月', () => {
    expect(analyzeCron('0 2 15 * *')).toEqual({ mode: 'monthly', time: '02:00', monthDay: 15 })
  })

  it('区间写法的周字段交给自定义，避免回填时把语义改窄', () => {
    expect(analyzeCron('0 9 * * 1-5')).toEqual({ mode: 'custom' })
  })

  it('段数不对、越界时间一律回落自定义', () => {
    expect(analyzeCron('0 3 * *')).toEqual({ mode: 'custom' })
    expect(analyzeCron('0 25 * * *')).toEqual({ mode: 'custom' })
    expect(analyzeCron('')).toEqual({ mode: 'custom' })
  })
})

describe('describeCron', () => {
  it('给出人话摘要', () => {
    expect(describeCron('* * * * *')).toBe('每分钟')
    expect(describeCron('*/15 * * * *')).toBe('每 15 分钟')
    expect(describeCron('0 * * * *')).toBe('每小时')
    expect(describeCron('0 */6 * * *')).toBe('每 6 小时')
    expect(describeCron('30 3 * * *')).toBe('每天 03:30')
    expect(describeCron('0 9 * * 1,3')).toBe('每周一、周三 09:00')
    expect(describeCron('0 2 15 * *')).toBe('每月 15 日 02:00')
  })

  it('识别不了返回空串，由调用方回落到原文', () => {
    expect(describeCron('0 9 * * 1-5')).toBe('')
  })
})

describe('cronFromOptions', () => {
  it('每天 / 每周 / 每月', () => {
    expect(cronFromOptions({ mode: 'daily', time: '03:00' })).toBe('0 3 * * *')
    expect(cronFromOptions({ mode: 'weekly', time: '09:00', weekdays: [3, 1] })).toBe('0 9 * * 1,3')
    expect(cronFromOptions({ mode: 'monthly', time: '02:00', monthDay: 15 })).toBe('0 2 15 * *')
  })

  it('每周没选任何一天时返回空串（保存前会被拦）', () => {
    expect(cronFromOptions({ mode: 'weekly', time: '09:00', weekdays: [] })).toBe('')
  })

  it('间隔模式按单位生成，1 走全通配', () => {
    expect(cronFromOptions({ mode: 'interval', interval: 1, intervalUnit: 'minute' })).toBe('* * * * *')
    expect(cronFromOptions({ mode: 'interval', interval: 15, intervalUnit: 'minute' })).toBe('*/15 * * * *')
    expect(cronFromOptions({ mode: 'interval', interval: 1, intervalUnit: 'hour' })).toBe('0 * * * *')
    expect(cronFromOptions({ mode: 'interval', interval: 6, intervalUnit: 'hour' })).toBe('0 */6 * * *')
  })

  it('自定义模式原样返回并去空白', () => {
    expect(cronFromOptions({ mode: 'custom', cron: '  0 9 * * 1-5  ' })).toBe('0 9 * * 1-5')
  })
})

describe('clampInterval', () => {
  it('切到小时时把 45 收进 23，避免 */45 这种无效步长', () => {
    expect(clampInterval(45, 'hour')).toBe(23)
    expect(clampInterval(45, 'minute')).toBe(45)
    expect(clampInterval(6, 'hour')).toBe(6)
  })
})

describe('weekdayOf / relativeFire', () => {
  it('非法时间返回空串', () => {
    expect(weekdayOf('not-a-date')).toBe('')
    expect(relativeFire('not-a-date')).toBe('')
  })

  it('当天给「今天」', () => {
    const today = new Date()
    today.setHours(9, 30, 0, 0)
    expect(relativeFire(today.toISOString())).toBe('今天 09:30')
  })

  it('跨天给「N 天后」或仅时分', () => {
    const d = new Date()
    d.setDate(d.getDate() + 3)
    d.setHours(8, 0, 0, 0)
    expect(relativeFire(d.toISOString())).toBe('3 天后 08:00')
    d.setDate(d.getDate() + 20)
    expect(relativeFire(d.toISOString())).toBe('08:00')
  })
})

describe('scheduleOffTip / scheduleTip', () => {
  const fmt = (t) => `T(${t})`

  it('停用提示带上原定频率', () => {
    expect(scheduleOffTip({ schedule: { cron: '30 3 * * *' } })).toBe('定时已停用（原定每天 03:30），打开编辑可一键重开')
    expect(scheduleOffTip({ schedule: { cron: '0 9 * * 1-5' } })).toBe('定时已停用（cron 保留），打开编辑可一键重开')
  })

  it('未启用时不产出浮层内容', () => {
    expect(scheduleTip({ schedule: { cron: '0 3 * * *' } }, null, fmt)).toBe('')
  })

  it('启用时包含频率、时区与后续触发', () => {
    const row = { schedule: { enabled: true, cron: '30 3 * * *', timezone: 'Asia/Shanghai' } }
    const info = { valid: true, next: ['a', 'b'] }
    const html = scheduleTip(row, info, fmt)
    expect(html).toContain('每天 03:30')
    expect(html).toContain('Asia/Shanghai')
    expect(html).toContain('1. T(a)')
    expect(html).toContain('2. T(b)')
  })

  it('预览失败时把错误写进浮层，而不是留空', () => {
    const row = { schedule: { enabled: true, cron: '0 3 * * *' } }
    expect(scheduleTip(row, { valid: false, error: '表达式无效' }, fmt)).toContain('预览失败：表达式无效')
  })
})
