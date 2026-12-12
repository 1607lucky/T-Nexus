import { describe, expect, it } from 'vitest'
import {
  DECISION_OPTIONS,
  STAT_DAY_OPTIONS,
  TREND_DAYS,
  auditRowKey,
  auditStatsView,
  atLiveTop,
  barWidth,
  blankAuditFilter,
  buildAuditFilter,
  decisionLabel,
  emptyAuditStats,
  findAuditEntry,
  formatBytes,
  governanceBrief,
  governanceHeadline,
  normalizeDecision,
  percentOf,
  prependAuditRow,
  prettyJson,
  resultPreview,
  shortReason,
  storagePill,
  toggleExpandedRow,
  totalApprox,
  trendHeight,
} from './auditDigest'

describe('normalizeDecision / decisionLabel', () => {
  it('把历史别名归一到统一口径', () => {
    expect(normalizeDecision('success')).toBe('auto')
    expect(normalizeDecision('manual')).toBe('approved')
    expect(normalizeDecision('rejected')).toBe('denied')
    expect(normalizeDecision('error')).toBe('denied')
    expect(normalizeDecision('timeout')).toBe('denied')
    expect(normalizeDecision('pending')).toBe('cancelled')
    expect(normalizeDecision('approval')).toBe('cancelled')
  })

  it('未知决策原样返回，不会被吞成空', () => {
    expect(normalizeDecision('shadow')).toBe('shadow')
    expect(decisionLabel('shadow')).toBe('shadow')
  })

  it('空决策给占位符', () => {
    expect(normalizeDecision('')).toBe('')
    expect(decisionLabel(undefined)).toBe('—')
    expect(decisionLabel('  ')).toBe('—')
  })

  it('归一后的决策翻译成中文', () => {
    expect(decisionLabel('success')).toBe('自动放行')
    expect(decisionLabel('manual')).toBe('已批准')
    expect(decisionLabel('blocked')).toBe('已拦截')
  })

  it('筛选下拉项与翻译口径一致', () => {
    const values = DECISION_OPTIONS.map((o) => o.value)
    expect(values).toEqual(['auto', 'approved', 'denied', 'blocked', 'cancelled'])
    DECISION_OPTIONS.forEach((o) => expect(decisionLabel(o.value)).toBe(o.label))
  })
})

describe('resultPreview', () => {
  it('折叠空白', () => {
    expect(resultPreview({ result: ' ok \n done ' })).toBe('ok done')
  })

  it('空结果显示占位符', () => {
    expect(resultPreview({})).toBe('—')
    expect(resultPreview(null)).toBe('—')
  })

  it('超长按上限截断并加省略号', () => {
    const out = resultPreview({ result: 'a'.repeat(100) }, 10)
    expect(out).toBe(`${'a'.repeat(10)}…`)
  })

  it('刚好等于上限不再截断', () => {
    expect(resultPreview({ result: 'abcdefghij' }, 10)).toBe('abcdefghij')
  })
})

describe('shortReason', () => {
  it('多行压成一行', () => {
    expect(shortReason('a\n b\tc')).toBe('a b c')
  })

  it('超长截断保留 max-1 个字符', () => {
    const out = shortReason('x'.repeat(50), 10)
    expect(out).toBe(`${'x'.repeat(9)}…`)
    expect(out).toHaveLength(10)
  })

  it('空值给空串', () => {
    expect(shortReason(null)).toBe('')
  })
})

describe('prettyJson', () => {
  it('合法 JSON 缩进两格', () => {
    expect(prettyJson('{"a":1}')).toBe('{\n  "a": 1\n}')
  })

  it('半截 JSON 原样返回', () => {
    expect(prettyJson('{"a":')).toBe('{"a":')
  })

  it('空值给空串', () => {
    expect(prettyJson('   ')).toBe('')
    expect(prettyJson(undefined)).toBe('')
  })
})

describe('formatBytes', () => {
  it('四档单位切换', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(1023)).toBe('1023 B')
    expect(formatBytes(1024)).toBe('1.0 KB')
    expect(formatBytes(1024 * 1024)).toBe('1.00 MB')
    expect(formatBytes(3 * 1024 * 1024 * 1024)).toBe('3.00 GB')
  })

  it('脏数据按 0 处理', () => {
    expect(formatBytes('abc')).toBe('0 B')
    expect(formatBytes(-5)).toBe('-5 B')
  })
})

describe('auditRowKey', () => {
  it('优先用审计 ID', () => {
    expect(auditRowKey({ id: 'a1', time: 't', tool: 'x' })).toBe('a1')
  })

  it('缺 ID 时用组合键', () => {
    expect(auditRowKey({ time: 't1', tool: 'ssh_exec', server: 'db1' })).toBe('t1|ssh_exec|db1')
  })

  it('空行给空串', () => {
    expect(auditRowKey(null)).toBe('')
  })
})

describe('percentOf', () => {
  it('正常换算', () => {
    expect(percentOf(1, 4)).toBe('25.0%')
  })

  it('分母为 0 给 0%', () => {
    expect(percentOf(5, 0)).toBe('0%')
  })

  it('分子脏数据按 0', () => {
    expect(percentOf('x', 10)).toBe('0.0%')
  })
})

describe('barWidth', () => {
  it('0 值宽 0%', () => {
    expect(barWidth(0, 10)).toBe('0%')
  })

  it('非 0 至少 2%，避免看不见', () => {
    expect(barWidth(1, 1000)).toBe('2%')
  })

  it('满值 100%', () => {
    expect(barWidth(10, 10)).toBe('100%')
  })

  it('最大值兜底为自身，不会除零也不会画出轨道', () => {
    expect(barWidth(3, 0)).toBe('100%')
  })

  it('脏数据把宽度钳在 100% 以内', () => {
    expect(barWidth(30, 10)).toBe('100%')
  })
})

describe('trendHeight', () => {
  it('0 值保留 2px 基线', () => {
    expect(trendHeight(0, 10)).toBe('2px')
  })

  it('正常按比例算高', () => {
    expect(trendHeight(5, 10, 40)).toBe('20px')
  })

  it('极小非 0 值至少 4px，且不超过柱区高度', () => {
    expect(trendHeight(1, 10000)).toBe('4px')
    expect(trendHeight(50, 10, 40)).toBe('40px')
  })
})

describe('auditStatsView', () => {
  it('Top 工具取 6、拒因取 5、趋势取最近 14 天', () => {
    const stats = {
      byTool: Array.from({ length: 9 }, (_, i) => ({ key: `t${i}`, count: i + 1 })),
      topReasons: Array.from({ length: 8 }, (_, i) => ({ key: `r${i}`, count: i + 1 })),
      byDay: Array.from({ length: 20 }, (_, i) => ({ key: `d${i}`, count: i })),
    }
    const view = auditStatsView(stats)
    expect(view.topTools).toHaveLength(6)
    expect(view.topReasons).toHaveLength(5)
    expect(view.trendDays).toHaveLength(TREND_DAYS)
    expect(view.trendDays.at(-1).key).toBe('d19')
  })

  it('上限取该组最大值，且不为 0', () => {
    const view = auditStatsView({
      byTool: [{ count: 4 }, { count: 9 }],
      topReasons: [],
      byDay: [],
    })
    expect(view.maxToolCount).toBe(9)
    expect(view.maxReasonCount).toBe(1)
    expect(view.maxDayCount).toBe(1)
  })

  it('空统计不抛错', () => {
    const view = auditStatsView(undefined)
    expect(view.topTools).toEqual([])
    expect(view.trendDays).toEqual([])
  })
})

describe('governanceHeadline / governanceBrief', () => {
  it('0 天表示全部历史', () => {
    expect(governanceHeadline(0)).toContain('全部历史')
    expect(governanceHeadline(30)).toBe('近 30 天聚合 · 给人交差用')
  })

  it('无调用时给中性说明', () => {
    expect(governanceBrief({ total: 0 })).toBe('所选范围内暂无调用。')
    expect(governanceBrief(undefined)).toBe('所选范围内暂无调用。')
  })

  it('拼出构成、最常用工具与主要拒因', () => {
    const brief = governanceBrief({
      total: 10,
      auto: 6,
      approved: 2,
      denied: 1,
      blocked: 1,
      byTool: [{ key: 'ssh_exec', count: 5 }],
      topReasons: [{ key: '策略拒绝：写操作', count: 1 }],
    })
    expect(brief).toContain('共 10 次')
    expect(brief).toContain('最常用 ssh_exec')
    expect(brief).toContain('主要拒因「策略拒绝：写操作」')
  })

  it('缺少工具与拒因时不拼空段', () => {
    const brief = governanceBrief({ total: 3 })
    expect(brief).toBe('共 3 次：自动 0 · 人审放行 0 · 拒绝 0 · 拦截 0')
  })
})

describe('storagePill / totalApprox', () => {
  it('存储用量文案带千分位', () => {
    expect(storagePill({ entries: 12345, bytes: 2048 })).toBe('12,345 条 · 2.0 KB')
  })

  it('存储缺失按 0', () => {
    expect(storagePill(undefined)).toBe('0 条 · 0 B')
  })

  it('总数优先用存储条数', () => {
    expect(totalApprox({ entries: 500 }, 100)).toBe(500)
  })

  it('存储缺失退化为当前页行数', () => {
    expect(totalApprox({}, 100)).toBe(100)
    expect(totalApprox(undefined, 0)).toBe(0)
  })
})

describe('buildAuditFilter', () => {
  it('按页换算 offset', () => {
    expect(buildAuditFilter({ keyword: 'k', decision: 'denied' }, 3, 50)).toEqual({
      keyword: 'k',
      decision: 'denied',
      tool: '',
      server: '',
      limit: 50,
      offset: 100,
    })
  })

  it('页码非法时按第 1 页', () => {
    expect(buildAuditFilter({}, 0, 20).offset).toBe(0)
    expect(buildAuditFilter({}, undefined, 20).offset).toBe(0)
  })
})

describe('atLiveTop', () => {
  it('首页且无筛选时可直接插表头', () => {
    expect(atLiveTop(blankAuditFilter(), 1)).toBe(true)
  })

  it('任何筛选或翻页都只提示条数', () => {
    expect(atLiveTop({ keyword: 'x' }, 1)).toBe(false)
    expect(atLiveTop({ decision: 'denied' }, 1)).toBe(false)
    expect(atLiveTop({ tool: 'ssh_exec' }, 1)).toBe(false)
    expect(atLiveTop({ server: 'db' }, 1)).toBe(false)
    expect(atLiveTop(blankAuditFilter(), 2)).toBe(false)
  })
})

describe('prependAuditRow', () => {
  it('插到表头并按页长截断', () => {
    const rows = [{ id: 'b' }, { id: 'c' }]
    expect(prependAuditRow(rows, { id: 'a' }, 2)).toEqual([{ id: 'a' }, { id: 'b' }])
  })

  it('同 ID 去重，不重复插入', () => {
    const rows = [{ id: 'a' }]
    expect(prependAuditRow(rows, { id: 'a' }, 10)).toBe(rows)
  })

  it('空续传不动列表', () => {
    const rows = [{ id: 'a' }]
    expect(prependAuditRow(rows, null, 10)).toBe(rows)
  })

  it('没有页长时按原长度 +1', () => {
    expect(prependAuditRow([{ id: 'b' }], { id: 'a' }, 0)).toHaveLength(2)
  })
})

describe('findAuditEntry', () => {
  const rows = [
    { id: 'a1', sensitiveIds: ['s1'] },
    { id: 'a2', sensitiveIds: ['s2'] },
  ]

  it('按审计 ID 命中', () => {
    expect(findAuditEntry(rows, { auditId: 'a2' })?.id).toBe('a2')
  })

  it('按敏感捕获 ID 命中', () => {
    expect(findAuditEntry(rows, { sensitiveId: 's1' })?.id).toBe('a1')
  })

  it('只有关键词时按 ID 匹配', () => {
    expect(findAuditEntry(rows, { keyword: 'a2' })?.id).toBe('a2')
  })

  it('未命中返回 null', () => {
    expect(findAuditEntry(rows, { auditId: 'zzz' })).toBeNull()
    expect(findAuditEntry([], { keyword: 'x' })).toBeNull()
  })
})

describe('toggleExpandedRow', () => {
  it('展开一行时收起其他行', () => {
    expect(toggleExpandedRow(['old'], { id: 'new' })).toEqual(['new'])
  })

  it('点已展开的行则收起', () => {
    expect(toggleExpandedRow(['k'], { id: 'k' })).toEqual([])
  })

  it('没有主键时保持不变', () => {
    expect(toggleExpandedRow(['k'], null)).toEqual(['k'])
  })
})

describe('emptyAuditStats / blankAuditFilter / 常量', () => {
  it('统计空初值字段齐全且互不为同一引用', () => {
    const a = emptyAuditStats()
    const b = emptyAuditStats()
    expect(a.byTool).toEqual([])
    expect(a.byTool).not.toBe(b.byTool)
    expect(a.days).toBe(7)
  })

  it('筛选空初值四项皆空串', () => {
    expect(blankAuditFilter()).toEqual({ keyword: '', decision: '', tool: '', server: '' })
  })

  it('统计窗口含 1/7/30/90/全部', () => {
    expect(STAT_DAY_OPTIONS).toEqual([1, 7, 30, 90, 0])
  })
})
