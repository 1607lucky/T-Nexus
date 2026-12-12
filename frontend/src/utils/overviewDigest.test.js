import { describe, expect, it } from 'vitest'
import {
  buildAlertRows,
  buildApprovalRows,
  buildMetrics,
  buildSetupSteps,
  buildTrend,
  countdownText,
  deniedPercent,
  decisionMeta,
  formatAvg,
  formatDateLabel,
  governanceHeadline,
  heroDesc,
  heroTitle,
  impactSummary,
  leftSeconds,
  pickUrgentApproval,
  runMeta,
  shortText,
  summarizeUsage,
} from './overviewDigest'

const NOW = Date.parse('2026-12-12T10:00:00+08:00')
const inSecs = (n) => new Date(NOW + n * 1000).toISOString()

describe('formatDateLabel', () => {
  it('输出年月日与星期', () => {
    expect(formatDateLabel(new Date('2026-12-12T09:00:00+08:00'))).toBe('2026-12-12 周六')
  })

  it('月和日补零', () => {
    expect(formatDateLabel(new Date('2026-01-05T09:00:00+08:00'))).toBe('2026-01-05 周一')
  })
})

describe('heroTitle / heroDesc', () => {
  it('加载中优先于离线', () => {
    expect(heroTitle({ loaded: false, online: false, pendingCount: 3 })).toContain('正在汇总')
  })

  it('加载完但离线时提示服务未运行', () => {
    expect(heroTitle({ loaded: true, online: false, pendingCount: 0 })).toBe('MCP 服务未运行')
  })

  it('有待审时标题带数量', () => {
    expect(heroTitle({ loaded: true, online: true, pendingCount: 3 })).toBe('3 项操作等待确认')
  })

  it('说明与标题状态一致', () => {
    expect(heroDesc({ loaded: true, online: false, pendingCount: 0 })).toContain('启动 MCP 服务')
    expect(heroDesc({ loaded: true, online: true, pendingCount: 3 })).toContain('审批通过后')
    expect(heroDesc({ loaded: true, online: true, pendingCount: 0, toolCount: 12, tokenCount: 2 })).toBe(
      '12 项工具正为 2 个访问令牌提供能力，当前没有待处理事项。',
    )
  })
})

describe('buildAlertRows', () => {
  it('备份到期排在最前并带动作', () => {
    const rows = buildAlertRows({ backupDue: true, backupHint: '距上次备份 30 天', healthIssues: [] })
    expect(rows).toEqual([{ text: '距上次备份 30 天', warn: true, action: 'backup' }])
  })

  it('healthIssues 里重复的备份提示被去掉', () => {
    const rows = buildAlertRows({
      backupDue: true,
      backupHint: '建议尽快导出加密配置备份',
      healthIssues: ['建议尽快导出加密配置备份', '距上次备份已 40 天', '数据库版本偏旧'],
    })
    expect(rows.map((r) => r.text)).toEqual(['建议尽快导出加密配置备份', '数据库版本偏旧'])
  })

  it('未到期时不产生备份行', () => {
    const rows = buildAlertRows({ backupDue: false, backupHint: 'x', healthIssues: ['磁盘空间不足'] })
    expect(rows).toEqual([{ text: '磁盘空间不足', warn: false }])
  })

  it('凭据库锁定与空串不占告警位', () => {
    const rows = buildAlertRows({
      backupDue: false,
      backupHint: '',
      healthIssues: ['凭据库已锁定，请解锁', '  ', '', '未解锁时无法读取凭据'],
    })
    expect(rows).toEqual([])
  })

  it('缺省 hint 时给出兜底文案', () => {
    const rows = buildAlertRows({ backupDue: true, healthIssues: [] })
    expect(rows[0].text).toBe('建议尽快导出加密配置备份')
  })
})

describe('formatAvg', () => {
  it('小于 1 秒用毫秒取整', () => {
    expect(formatAvg(842.4)).toEqual({ value: 842, unit: 'ms' })
  })

  it('大于 1 秒用秒保留两位', () => {
    expect(formatAvg(1234)).toEqual({ value: 1.23, unit: 's' })
  })

  it('空值当 0', () => {
    expect(formatAvg(undefined)).toEqual({ value: 0, unit: 'ms' })
  })
})

describe('buildTrend', () => {
  it('补齐 7 天，缺失日期计 0', () => {
    const trend = buildTrend([{ key: '2026-12-11T00:00:00Z', count: 5, denied: 1 }], NOW, 7)
    expect(trend).toHaveLength(7)
    expect(trend[6].key).toBe('2026-12-12')
    expect(trend[6].count).toBe(0)
    expect(trend[5].count).toBe(5)
    expect(trend[5].denied).toBe(1)
  })

  it('从旧到新排列', () => {
    const trend = buildTrend([], NOW, 3)
    expect(trend.map((t) => t.key)).toEqual(['2026-12-10', '2026-12-11', '2026-12-12'])
  })

  it('无数据也能出满格', () => {
    expect(buildTrend(undefined, NOW, 7).every((t) => t.count === 0)).toBe(true)
  })
})

describe('leftSeconds / countdownText', () => {
  it('按当前时钟重算剩余秒', () => {
    expect(leftSeconds(inSecs(90), NOW)).toBe(90)
  })

  it('已过期返回 0 而不是负数', () => {
    expect(leftSeconds(inSecs(-30), NOW)).toBe(0)
  })

  it('无法解析的时间当已过期', () => {
    expect(leftSeconds('not-a-date', NOW)).toBe(0)
  })

  it('倒计时格式 m:ss', () => {
    expect(countdownText(75)).toBe('1:15')
    expect(countdownText(9)).toBe('0:09')
  })

  it('0 秒显示过期文案', () => {
    expect(countdownText(0)).toBe('过期')
    expect(countdownText(0, '已到期')).toBe('已到期')
  })
})

describe('impactSummary', () => {
  it('工具 · 目标 · intent', () => {
    expect(impactSummary({ tool: 'ssh_exec', server: 'web-1', intent: '重启服务' })).toBe(
      'ssh_exec · web-1 · 重启服务',
    )
  })

  it('缺 intent 时追加提示', () => {
    expect(impactSummary({ tool: 'db_exec', target: '主库', reason: '写库' })).toBe(
      'db_exec · 主库 · 写库 · 缺 intent',
    )
  })

  it('多行 intent 只取第一行', () => {
    expect(impactSummary({ tool: 'x', intent: '第一行\n第二行' })).toBe('x · 第一行')
  })

  it('无工具名时用「工具」兜底', () => {
    expect(impactSummary({ intent: 'a' })).toBe('工具 · a')
  })

  it('空对象或 null 不炸', () => {
    expect(impactSummary(null)).toBe('')
    expect(impactSummary({})).toBe('工具 · 待确认 · 缺 intent')
  })
})

describe('buildApprovalRows / pickUrgentApproval', () => {
  const approvals = [
    { id: 'a', tool: 't1', expiresAt: inSecs(300) },
    { id: 'b', tool: 't2', expiresAt: inSecs(20) },
    { id: 'c', tool: 't3', expiresAt: inSecs(120) },
    { id: 'd', tool: 't4', expiresAt: inSecs(999) },
    { id: 'e', tool: 't5', expiresAt: inSecs(60) },
  ]

  it('默认只取前 4 条并带倒计时', () => {
    const rows = buildApprovalRows(approvals, NOW)
    expect(rows).toHaveLength(4)
    expect(rows[0].leftText).toBe('5:00')
    expect(rows[0].summary).toContain('t1')
  })

  it('可指定条数', () => {
    expect(buildApprovalRows(approvals, NOW, 2)).toHaveLength(2)
  })

  it('紧急项取剩余最少者', () => {
    const urgent = pickUrgentApproval(approvals, NOW)
    expect(urgent.id).toBe('b')
    expect(urgent.leftText).toBe('剩余 0:20')
  })

  it('已过期的排在最前并标已到期', () => {
    const urgent = pickUrgentApproval([{ id: 'z', tool: 't', expiresAt: inSecs(-5) }], NOW)
    expect(urgent.leftText).toBe('已到期')
  })

  it('空列表返回 null', () => {
    expect(pickUrgentApproval([], NOW)).toBeNull()
    expect(pickUrgentApproval(undefined, NOW)).toBeNull()
  })
})

describe('元数据映射', () => {
  it('已知运行状态有中文与色调', () => {
    expect(runMeta('running')).toEqual({ label: '运行中', tone: 'warn', dot: 'on pulse' })
    expect(runMeta('failed').tone).toBe('danger')
  })

  it('未知状态原样回显而不是显示未知', () => {
    expect(runMeta('paused').label).toBe('paused')
    expect(runMeta('').label).toBe('未知')
  })

  it('已知决策有中文', () => {
    expect(decisionMeta('blocked')).toEqual({ label: '已拦截', tone: 'warn' })
  })

  it('未知决策回落到记录', () => {
    expect(decisionMeta('weird')).toEqual({ label: 'weird', tone: 'muted' })
    expect(decisionMeta('')).toEqual({ label: '记录', tone: 'muted' })
  })
})

describe('shortText', () => {
  it('短文本原样返回', () => {
    expect(shortText('abc')).toBe('abc')
  })

  it('压掉换行与多余空格', () => {
    expect(shortText(' a \n  b ')).toBe('a b')
  })

  it('超长截断并加省略号，总长不超过 max', () => {
    const out = shortText('x'.repeat(40), 10)
    expect(out).toHaveLength(10)
    expect(out.endsWith('…')).toBe(true)
  })

  it('空值返回空串', () => {
    expect(shortText(undefined)).toBe('')
  })
})

describe('buildSetupSteps', () => {
  it('全新安装时四步都未完成', () => {
    const steps = buildSetupSteps({ servers: [], databases: [], clients: [], status: {}, digest: {}, stats: {}, auditRows: [] })
    expect(steps.map((s) => s.done)).toEqual([false, false, false, false])
  })

  it('有资产即前两步完成', () => {
    const steps = buildSetupSteps({ servers: [{}], databases: [], clients: [], status: {}, digest: {}, stats: {}, auditRows: [] })
    expect(steps[0].done).toBe(true)
    expect(steps[1].done).toBe(true)
    expect(steps[2].done).toBe(false)
  })

  it('签发过令牌或客户端已接入算接入完成', () => {
    const byToken = buildSetupSteps({ servers: [], databases: [], clients: [], status: { tokenCount: 2 }, digest: {} })
    const byClient = buildSetupSteps({ servers: [], databases: [], clients: [{ linked: true }], status: {} })
    expect(byToken[2].done).toBe(true)
    expect(byClient[2].done).toBe(true)
  })

  it('调用过探测类工具算试通', () => {
    const steps = buildSetupSteps({ auditRows: [{ tool: 'list_servers' }] })
    expect(steps[3].done).toBe(true)
    const others = buildSetupSteps({ auditRows: [{ tool: 'ssh_exec' }] })
    expect(others[3].done).toBe(false)
  })

  it('今天有 MCP 调用也算试通', () => {
    expect(buildSetupSteps({ digest: { mcpCalls: 3 } })[3].done).toBe(true)
  })

  it('步骤顺序与导航目标稳定', () => {
    const steps = buildSetupSteps({})
    expect(steps.map((s) => s.id)).toEqual(['asset', 'policy', 'link', 'ping'])
    expect(steps.map((s) => s.nav)).toEqual(['servers', 'servers', 'mcp', 'mcp'])
  })
})

describe('治理指标', () => {
  it('四格按固定顺序取值', () => {
    expect(buildMetrics({ auto: 1, approved: 2, denied: 3, blocked: 4 })).toEqual([
      { label: '自动放行', value: 1 },
      { label: '人工批准', value: 2 },
      { label: '拒绝', value: 3 },
      { label: '拦截', value: 4 },
    ])
  })

  it('缺字段按 0 处理', () => {
    expect(buildMetrics({}).map((m) => m.value)).toEqual([0, 0, 0, 0])
  })

  it('总结包含四类构成', () => {
    expect(governanceHeadline({ auto: 6, approved: 2, denied: 1, blocked: 1 })).toBe(
      '共 10 次：自动 6 · 人审放行 2 · 拒绝 1 · 拦截 1',
    )
  })

  it('没有总数时用四类相加', () => {
    expect(governanceHeadline({ auto: 1, approved: 1 })).toContain('共 2 次')
  })

  it('无记录给固定文案', () => {
    expect(governanceHeadline({})).toBe('近 7 日暂无调用记录')
  })
})

describe('summarizeUsage / deniedPercent', () => {
  it('汇总调用数与来源数', () => {
    expect(summarizeUsage({ cursor: 3, claude: 2 })).toEqual({ total: 5, sources: 2 })
  })

  it('空数据', () => {
    expect(summarizeUsage(undefined)).toEqual({ total: 0, sources: 0 })
  })

  it('拒绝率保留一位小数', () => {
    expect(deniedPercent(0.1234)).toBe(12.3)
    expect(deniedPercent(1)).toBe(100)
    expect(deniedPercent(undefined)).toBe(0)
  })
})
