import { describe, expect, it } from 'vitest'
import {
  SOON_SECONDS,
  URGENT_SECONDS,
  approvalRowClass,
  buildDutyChips,
  buildDutyLine,
  buildFilterOptions,
  filterApprovals,
  formatRemain,
  hasActiveFilter,
  impactOf,
  matchApproval,
  prettyJson,
  remainSeconds,
} from './approvalsQueue'

const NOW = Date.parse('2026-12-12T10:00:00+08:00')
const at = (secs) => new Date(NOW + secs * 1000).toISOString()
const NO_FILTER = { risk: 'all', source: '', tool: '', server: '', keyword: '' }

describe('remainSeconds', () => {
  it('有绝对到期时间时按本地时钟重算（忽略服务端初值）', () => {
    expect(remainSeconds({ expiresAt: at(90), remainingSecs: 9999 }, NOW)).toBe(90)
  })

  it('已过期返回 0', () => {
    expect(remainSeconds({ expiresAt: at(-10) }, NOW)).toBe(0)
  })

  it('没有到期时间才用 remainingSecs 兜底', () => {
    expect(remainSeconds({ remainingSecs: 45 }, NOW)).toBe(45)
  })

  it('都没有时返回 0', () => {
    expect(remainSeconds({}, NOW)).toBe(0)
    expect(remainSeconds(null, NOW)).toBe(0)
  })

  it('时间串无法解析时回落到 remainingSecs', () => {
    expect(remainSeconds({ expiresAt: 'oops', remainingSecs: 30 }, NOW)).toBe(30)
  })
})

describe('formatRemain', () => {
  it('不足十分钟补零', () => {
    expect(formatRemain(75)).toBe('1:15')
    expect(formatRemain(9)).toBe('0:09')
  })

  it('负数按 0', () => {
    expect(formatRemain(-5)).toBe('0:00')
  })

  it('超过一小时按分钟累计', () => {
    expect(formatRemain(3725)).toBe('62:05')
  })
})

describe('impactOf', () => {
  it('工具 · 目标 · intent', () => {
    expect(impactOf({ tool: 'ssh_exec', server: 'web-1', intent: '重启' })).toBe('ssh_exec · web-1 · 重启')
  })

  it('缺 intent 时点明', () => {
    expect(impactOf({ tool: 'db_exec', server: '主库' })).toBe('db_exec · 主库 · 待确认 · 缺 intent')
  })

  it('高风险无 intent 时写高风险操作', () => {
    expect(impactOf({ tool: 'x', isDanger: true })).toBe('x · 高风险操作 · 缺 intent')
  })

  it('多行 intent 取首行', () => {
    expect(impactOf({ tool: 'x', intent: 'a\nb' })).toBe('x · a')
  })
})

describe('matchApproval', () => {
  const row = { tool: 'ssh_exec', server: 'web-1', source: 'MCP', intent: '重启', summary: '重启 nginx' }

  it('无筛选条件时全部保留', () => {
    expect(matchApproval(row, NO_FILTER)).toBe(true)
  })

  it('仅高风险', () => {
    expect(matchApproval(row, { ...NO_FILTER, risk: 'danger' })).toBe(false)
    expect(matchApproval({ ...row, isDanger: true }, { ...NO_FILTER, risk: 'danger' })).toBe(true)
  })

  it('缺 intent 与有 intent 互补', () => {
    expect(matchApproval({ ...row, intent: '' }, { ...NO_FILTER, risk: 'nointent' })).toBe(true)
    expect(matchApproval({ ...row, intent: '' }, { ...NO_FILTER, risk: 'intent' })).toBe(false)
    expect(matchApproval(row, { ...NO_FILTER, risk: 'intent' })).toBe(true)
  })

  it('即将超时按当前时刻筛', () => {
    const soon = { ...row, expiresAt: at(SOON_SECONDS - 1) }
    const later = { ...row, expiresAt: at(SOON_SECONDS + 1) }
    expect(matchApproval(soon, { ...NO_FILTER, risk: 'soon' }, NOW)).toBe(true)
    expect(matchApproval(later, { ...NO_FILTER, risk: 'soon' }, NOW)).toBe(false)
    // 没有当前时刻时不猜（返回 false，而不是放行全部）
    expect(matchApproval(soon, { ...NO_FILTER, risk: 'soon' })).toBe(false)
  })

  it('来源缺省按 MCP 计', () => {
    const noSource = { ...row, source: '' }
    expect(matchApproval(noSource, { ...NO_FILTER, source: 'MCP' })).toBe(true)
  })

  it('工具与目标精确匹配', () => {
    expect(matchApproval(row, { ...NO_FILTER, tool: 'db_exec' })).toBe(false)
    expect(matchApproval(row, { ...NO_FILTER, server: 'web-1' })).toBe(true)
  })

  it('关键字命中任一字段', () => {
    expect(matchApproval(row, { ...NO_FILTER, keyword: 'nginx' })).toBe(true)
    expect(matchApproval(row, { ...NO_FILTER, keyword: 'SSH' })).toBe(true)
    expect(matchApproval(row, { ...NO_FILTER, keyword: 'redis' })).toBe(false)
  })

  it('空白关键字等于没填', () => {
    expect(matchApproval(row, { ...NO_FILTER, keyword: '   ' })).toBe(true)
  })
})

describe('filterApprovals', () => {
  const items = [
    { id: 'a', tool: 't', isDanger: false, expiresAt: at(300) },
    { id: 'b', tool: 't', isDanger: true, expiresAt: at(200) },
    { id: 'c', tool: 't', isDanger: false, expiresAt: at(50) },
    { id: 'd', tool: 't', isDanger: true, expiresAt: at(400) },
  ]

  it('高风险在前，同风险内按剩余时间升序', () => {
    expect(filterApprovals(items, NO_FILTER, NOW).map((x) => x.id)).toEqual(['b', 'd', 'c', 'a'])
  })

  it('不修改入参数组', () => {
    const copy = items.slice()
    filterApprovals(items, NO_FILTER, NOW)
    expect(items).toEqual(copy)
  })

  it('筛选后仍保持内部排序', () => {
    const rows = filterApprovals(items, { ...NO_FILTER, risk: 'danger' }, NOW)
    expect(rows.map((x) => x.id)).toEqual(['b', 'd'])
  })

  it('空列表不炸', () => {
    expect(filterApprovals(undefined, NO_FILTER, NOW)).toEqual([])
  })
})

describe('buildDutyChips / buildDutyLine', () => {
  it('无待审时没有 chip，说明给固定文案', () => {
    expect(buildDutyChips([], NOW)).toEqual([])
    expect(buildDutyLine([], NOW)).toBe('待人确认的操作会排在这里 · 超时自动拒绝')
  })

  it('即将超时阈值以下才计入', () => {
    const items = [
      { intent: 'x', expiresAt: at(SOON_SECONDS - 1) },
      { intent: 'y', expiresAt: at(SOON_SECONDS + 1) },
    ]
    expect(buildDutyChips(items, NOW)).toEqual(['1 条将超时'])
  })

  it('高风险与缺 intent 分别统计', () => {
    const items = [
      { isDanger: true, intent: 'x', expiresAt: at(999) },
      { isDanger: false, intent: '', expiresAt: at(999) },
    ]
    expect(buildDutyChips(items, NOW)).toEqual(['1 条高风险', '1 条缺 intent'])
  })

  it('说明里含条数与处理建议', () => {
    const items = [
      { isDanger: true, intent: 'x', expiresAt: at(30) },
      { isDanger: false, intent: 'y', expiresAt: at(999) },
    ]
    const line = buildDutyLine(items, NOW)
    expect(line).toContain('2 条待审')
    expect(line).toContain('1 条将超时')
    expect(line).toContain('优先看高风险')
  })

  it('无高风险时建议按剩余时间处理', () => {
    expect(buildDutyLine([{ expiresAt: at(999) }], NOW)).toContain('按剩余时间处理')
  })
})

describe('approvalRowClass', () => {
  it('高风险与即将超时叠加', () => {
    const row = { id: 'x', isDanger: true, expiresAt: at(URGENT_SECONDS - 10) }
    expect(approvalRowClass(row, '', NOW)).toBe('row-danger row-urgent')
  })

  it('当前选中行单独标记', () => {
    expect(approvalRowClass({ id: 'x', expiresAt: at(999) }, 'x', NOW)).toBe('row-current')
  })

  it('普通行没有 class', () => {
    expect(approvalRowClass({ id: 'z', expiresAt: at(999) }, 'y', NOW)).toBe('')
  })
})

describe('prettyJson', () => {
  it('合法 JSON 缩进两格', () => {
    expect(prettyJson('{"a":1}')).toBe('{\n  "a": 1\n}')
  })

  it('非法 JSON 原样返回', () => {
    expect(prettyJson('not json')).toBe('not json')
  })

  it('空值返回空串', () => {
    expect(prettyJson('')).toBe('')
    expect(prettyJson(null)).toBe('')
  })
})

describe('buildFilterOptions', () => {
  it('去重排序，来源缺省算 MCP', () => {
    const opts = buildFilterOptions([
      { tool: 'b', server: 's2' },
      { tool: 'a', server: 's1', source: 'MCP' },
      { tool: 'a', server: '', source: '远程审核' },
    ])
    expect(opts.tools).toEqual(['a', 'b'])
    expect(opts.servers).toEqual(['s1', 's2'])
    expect(opts.sources).toEqual(['MCP', '远程审核'])
  })

  it('「内置 AI」不重复出现在来源下拉里', () => {
    const opts = buildFilterOptions([{ source: '内置 AI' }, { source: 'MCP' }])
    expect(opts.sources).toEqual(['MCP'])
  })

  it('空列表返回三个空数组', () => {
    expect(buildFilterOptions(undefined)).toEqual({ tools: [], servers: [], sources: [] })
  })
})

describe('hasActiveFilter', () => {
  it('默认没有筛选', () => {
    expect(hasActiveFilter(NO_FILTER)).toBe(false)
    expect(hasActiveFilter({})).toBe(false)
  })

  it('任一条件生效即算筛选', () => {
    expect(hasActiveFilter({ ...NO_FILTER, risk: 'danger' })).toBe(true)
    expect(hasActiveFilter({ ...NO_FILTER, keyword: ' x ' })).toBe(true)
    expect(hasActiveFilter({ ...NO_FILTER, server: 's' })).toBe(true)
  })

  it('空白关键字不算', () => {
    expect(hasActiveFilter({ ...NO_FILTER, keyword: '  ' })).toBe(false)
  })
})
