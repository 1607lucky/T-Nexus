import { describe, expect, it } from 'vitest'
import {
  applyLogChunk,
  collectFailedTasks,
  collectGateVars,
  filterPipelines,
  filterRuns,
  gateVarRowsFrom,
  isRunLive,
  isRunSettled,
  lastRunByPipeline,
  liveUploadPercent,
  rangeMinTime,
  summarizeRun,
  summaryNeedsUpdate,
  triggerLabel,
  upsertRunSummary,
} from './pipelineRuns'

// 这些规则同时服务「最近运行」「运行历史」「状态条」「控制台」四处，
// 任何一处跑偏都会让同一个运行在不同位置显示不同的状态，所以钉死在单测里。

const run = (over = {}) => ({
  id: 'r1',
  pipelineId: 'p1',
  pipelineName: '发布',
  status: 'success',
  trigger: 'ui',
  startedAt: '2026-12-12T10:00:00+08:00',
  finishedAt: '2026-12-12T10:05:00+08:00',
  currentStage: '构建',
  error: '',
  stages: [],
  ...over,
})

describe('isRunSettled / isRunLive', () => {
  it('运行中的三种状态算活跃', () => {
    expect(isRunLive('running')).toBe(true)
    expect(isRunLive('pending')).toBe(true)
    expect(isRunLive('waiting')).toBe(true)
    expect(isRunLive('success')).toBe(false)
  })

  it('终态与活跃互斥', () => {
    for (const s of ['success', 'failed', 'cancelled', 'skipped']) {
      expect(isRunSettled(s)).toBe(true)
      expect(isRunLive(s)).toBe(false)
    }
  })
})

describe('rangeMinTime / filterRuns', () => {
  const now = new Date(2026, 11, 12, 18, 0, 0).getTime()

  it('all 不限时间', () => {
    expect(rangeMinTime('all', now)).toBe(0)
  })

  it('today 从本地零点算起', () => {
    expect(rangeMinTime('today', now)).toBe(new Date(2026, 11, 12, 0, 0, 0).getTime())
  })

  it('7d / 30d 按天数回推', () => {
    expect(rangeMinTime('7d', now)).toBe(now - 7 * 86400000)
    expect(rangeMinTime('30d', now)).toBe(now - 30 * 86400000)
  })

  it('按状态与来源筛', () => {
    const list = [run(), run({ id: 'r2', status: 'failed', trigger: 'mcp' })]
    expect(filterRuns(list, { status: 'failed' }, now).map((r) => r.id)).toEqual(['r2'])
    expect(filterRuns(list, { trigger: 'ui' }, now).map((r) => r.id)).toEqual(['r1'])
    expect(filterRuns(list, { status: 'all', trigger: 'all' }, now)).toHaveLength(2)
  })

  it('关键字命中流水线名、运行 ID、错误与当前阶段', () => {
    const list = [
      run(),
      run({ id: 'abc123', pipelineName: '备份', error: 'ssh timeout', currentStage: '上传' }),
    ]
    expect(filterRuns(list, { text: '备份' }, now)).toHaveLength(1)
    expect(filterRuns(list, { text: 'abc' }, now)).toHaveLength(1)
    expect(filterRuns(list, { text: 'TIMEOUT' }, now)).toHaveLength(1)
    expect(filterRuns(list, { text: '上传' }, now)).toHaveLength(1)
    expect(filterRuns(list, { text: '  ' }, now)).toHaveLength(2)
  })

  it('时间范围外的记录被排除，时间不可解析时也排除', () => {
    const list = [run({ startedAt: '2026-12-01T10:00:00+08:00' }), run({ id: 'r3', startedAt: 'bogus' })]
    expect(filterRuns(list, { range: 'today' }, now)).toHaveLength(0)
  })
})

describe('filterPipelines', () => {
  const list = [
    { name: '发布', description: '打包并部署' },
    { name: '备份', description: '' },
  ]

  it('空关键字原样返回', () => {
    expect(filterPipelines(list, '')).toBe(list)
  })

  it('名称与描述都能命中，大小写不敏感', () => {
    expect(filterPipelines(list, '部署')).toHaveLength(1)
    expect(filterPipelines([{ name: 'Deploy' }], 'deploy')).toHaveLength(1)
    expect(filterPipelines(list, 'zzz')).toHaveLength(0)
  })
})

describe('summarizeRun / upsertRunSummary', () => {
  it('摘要丢掉 stages，保留列表要用的字段', () => {
    const s = summarizeRun(run({ stages: [{ name: '构建' }], actor: 'me' }))
    expect(s.stages).toBeUndefined()
    expect(s.actor).toBe('me')
    expect(s.pipelineName).toBe('发布')
  })

  it('同 id 覆盖、新 id 前插，并按开始时间倒序', () => {
    let list = upsertRunSummary([], run({ id: 'a', startedAt: '2026-12-12T10:00:00+08:00' }))
    list = upsertRunSummary(list, run({ id: 'b', startedAt: '2026-12-12T11:00:00+08:00' }))
    expect(list.map((r) => r.id)).toEqual(['b', 'a'])
    list = upsertRunSummary(list, run({ id: 'a', status: 'failed', startedAt: '2026-12-12T10:00:00+08:00' }))
    expect(list.map((r) => r.id)).toEqual(['b', 'a'])
    expect(list[1].status).toBe('failed')
    expect(list).toHaveLength(2)
  })

  it('不修改入参数组', () => {
    const orig = [run({ id: 'a' })]
    const copy = [...orig]
    upsertRunSummary(orig, run({ id: 'b' }))
    expect(orig).toEqual(copy)
  })
})

describe('summaryNeedsUpdate', () => {
  const list = [run()]

  it('新 id 必须更新', () => {
    expect(summaryNeedsUpdate(list, run({ id: 'x' }))).toBe(true)
  })

  it('状态 / 阶段 / 错误 / 结束时间变化才更新', () => {
    expect(summaryNeedsUpdate(list, run())).toBe(false)
    expect(summaryNeedsUpdate(list, run({ status: 'failed' }))).toBe(true)
    expect(summaryNeedsUpdate(list, run({ currentStage: '上传' }))).toBe(true)
    expect(summaryNeedsUpdate(list, run({ error: 'boom' }))).toBe(true)
    expect(summaryNeedsUpdate(list, run({ finishedAt: '2026-12-12T10:06:00+08:00' }))).toBe(true)
  })
})

describe('lastRunByPipeline', () => {
  it('取每条流水线的第一条（列表已倒序）', () => {
    const map = lastRunByPipeline([
      run({ id: 'new', pipelineId: 'p1' }),
      run({ id: 'old', pipelineId: 'p1' }),
      run({ id: 'x', pipelineId: 'p2' }),
    ])
    expect(map.p1.id).toBe('new')
    expect(map.p2.id).toBe('x')
  })
})

describe('triggerLabel', () => {
  it('来源映射', () => {
    expect(triggerLabel('mcp')).toBe('AI')
    expect(triggerLabel('schedule')).toBe('定时')
    expect(triggerLabel('catchup')).toBe('补跑')
    expect(triggerLabel('ui')).toBe('界面')
    expect(triggerLabel('')).toBe('界面')
  })
})

describe('liveUploadPercent', () => {
  const withOutput = (output, status = 'running') => ({
    status,
    stages: [{ tasks: [{ status: 'running', output }] }],
  })

  it('只在运行中取上传百分比', () => {
    expect(liveUploadPercent(withOutput('正在上传 3/12 个文件 · /a（42%）'))).toBe(42)
    expect(liveUploadPercent(withOutput('正在计算文件校验（7%）'))).toBe(7)
    expect(liveUploadPercent(withOutput('正在上传（42%）', 'success'))).toBe(0)
  })

  it('无关输出不会被误当成进度', () => {
    expect(liveUploadPercent(withOutput('构建完成（100%）'))).toBe(0)
    expect(liveUploadPercent({ status: 'running', stages: [] })).toBe(0)
  })
})

describe('collectFailedTasks', () => {
  it('抽出失败与取消的任务，保留输出尾巴', () => {
    const r = run({
      stages: [
        { name: '构建', tasks: [{ name: 'build', status: 'failed', exitCode: 2, output: 'a\nb\nc' }] },
        { name: '部署', tasks: [{ name: 'ok', status: 'success' }, { name: 'stop', status: 'cancelled' }] },
      ],
    })
    const out = collectFailedTasks(r, 2)
    expect(out).toHaveLength(2)
    expect(out[0]).toMatchObject({ stage: '构建', name: 'build', exitCode: 2, tail: 'b\nc' })
    expect(out[1].name).toBe('stop')
  })

  it('没有 stages 时返回空数组而不是报错', () => {
    expect(collectFailedTasks(null)).toEqual([])
    expect(collectFailedTasks({})).toEqual([])
  })
})

describe('applyLogChunk', () => {
  const base = () =>
    run({
      id: 'r1',
      status: 'running',
      stages: [{ tasks: [{ name: 'build', output: 'old' }] }],
    })

  it('追加增量', () => {
    const next = applyLogChunk(base(), { runId: 'r1', stage: 0, task: 0, text: '+new' })
    expect(next.stages[0].tasks[0].output).toBe('old+new')
  })

  it('replace 时整段覆盖', () => {
    const next = applyLogChunk(base(), { runId: 'r1', stage: 0, task: 0, text: 'fresh', replace: true })
    expect(next.stages[0].tasks[0].output).toBe('fresh')
  })

  it('终态之后晚到的增量丢弃，避免与补拉快照重复', () => {
    const r = { ...base(), status: 'success' }
    expect(applyLogChunk(r, { runId: 'r1', stage: 0, task: 0, text: 'late' })).toBeNull()
  })

  it('别的运行 / 不存在的任务 / 空文本一律忽略', () => {
    expect(applyLogChunk(base(), { runId: 'other', stage: 0, task: 0, text: 'x' })).toBeNull()
    expect(applyLogChunk(base(), { runId: 'r1', stage: 9, task: 0, text: 'x' })).toBeNull()
    expect(applyLogChunk(base(), { runId: 'r1', stage: 0, task: 0, text: '' })).toBeNull()
  })

  it('不修改入参快照', () => {
    const r = base()
    applyLogChunk(r, { runId: 'r1', stage: 0, task: 0, text: '+x' })
    expect(r.stages[0].tasks[0].output).toBe('old')
  })
})

describe('gateVarRowsFrom / collectGateVars', () => {
  it('把 promptVars 转成可编辑行', () => {
    const rows = gateVarRowsFrom({ promptVars: [{ key: 'VER', required: true }, { key: 'NOTE', label: '备注' }] })
    expect(rows).toEqual([
      { key: 'VER', label: 'VER', value: '', required: true },
      { key: 'NOTE', label: '备注', value: '', required: false },
    ])
    expect(gateVarRowsFrom(null)).toEqual([])
  })

  it('收集变量并给出第一个缺失的必填项', () => {
    const { vars, missing } = collectGateVars([
      { key: 'A', value: ' 1 ', required: false },
      { key: 'B', label: '版本', value: '  ', required: true },
    ])
    expect(vars).toEqual({ A: '1', B: '' })
    expect(missing.label).toBe('版本')
  })

  it('全部填好时没有缺失项', () => {
    const { missing } = collectGateVars([{ key: 'A', value: 'x', required: true }])
    expect(missing).toBeNull()
  })
})
