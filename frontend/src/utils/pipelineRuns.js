// 运行历史与运行列表的纯筛选/归并逻辑。
//
// 视图里只剩「绑定输入 + 调这里」，判断全在这里：
// - 时间范围是本地时区的「今天 / 近 N 天」，比字符串前缀稳；
// - 关键字匹配流水线名、运行 ID、错误和当前阶段，一次性 lower 后拼串；
// - 摘要按 id 归并、按开始时间倒序，事件流与轮询共用同一份规则，
//   否则「最近运行」和「运行历史」两个列表会给出不同的顺序。

/** 运行是否已到终态 */
export function isRunSettled(status) {
  return status !== 'running' && status !== 'pending' && status !== 'waiting'
}

/** 运行中的三种活动状态（按钮要变「停止」、配置要锁定） */
export function isRunLive(status) {
  return status === 'running' || status === 'pending' || status === 'waiting'
}

/**
 * 时间范围 → 最小时间戳（0 表示不限）
 * @param {string} range all|today|7d|30d
 * @param {number} [now] 便于测试注入
 * @returns {number}
 */
export function rangeMinTime(range, now = Date.now()) {
  if (range === 'today') {
    const d = new Date(now)
    d.setHours(0, 0, 0, 0)
    return d.getTime()
  }
  if (range === '7d') return now - 7 * 86400000
  if (range === '30d') return now - 30 * 86400000
  return 0
}

/**
 * 按状态 / 来源 / 时间 / 关键字筛运行记录
 * @param {Array<object>} runs 运行记录
 * @param {{status?: string, trigger?: string, range?: string, text?: string}} filter 筛选条件
 * @param {number} [now] 便于测试注入
 * @returns {Array<object>}
 */
export function filterRuns(runs, filter = {}, now = Date.now()) {
  const minTime = rangeMinTime(filter.range || 'all', now)
  const kw = String(filter.text || '').trim().toLowerCase()
  return (runs || []).filter((r) => {
    if (filter.status && filter.status !== 'all' && r.status !== filter.status) return false
    if (filter.trigger && filter.trigger !== 'all' && r.trigger !== filter.trigger) return false
    if (minTime) {
      const t = Date.parse(r.startedAt || '')
      if (!Number.isFinite(t) || t < minTime) return false
    }
    if (kw) {
      const hay = [r.pipelineName, r.id, r.error, r.currentStage].filter(Boolean).join(' ').toLowerCase()
      if (!hay.includes(kw)) return false
    }
    return true
  })
}

/**
 * 按名称/描述筛流水线
 * @param {Array<object>} list 流水线列表
 * @param {string} keyword 关键字
 * @returns {Array<object>}
 */
export function filterPipelines(list, keyword) {
  const kw = String(keyword || '').trim().toLowerCase()
  if (!kw) return list || []
  return (list || []).filter((p) => {
    const name = String(p.name || '').toLowerCase()
    const desc = String(p.description || '').toLowerCase()
    return name.includes(kw) || desc.includes(kw)
  })
}

/** 运行摘要：只保留列表需要的字段，避免把 stages 带进列表 */
export function summarizeRun(run) {
  return {
    id: run.id,
    pipelineId: run.pipelineId,
    pipelineName: run.pipelineName,
    status: run.status,
    trigger: run.trigger,
    actor: run.actor,
    overriddenVars: run.overriddenVars,
    startedAt: run.startedAt,
    finishedAt: run.finishedAt,
    currentStage: run.currentStage,
    error: run.error,
  }
}

/**
 * 把运行摘要并入列表（按 id 去重，按开始时间倒序）
 * @param {Array<object>} list 现有摘要
 * @param {object} run 运行（可以是完整快照，只取摘要字段）
 * @returns {Array<object>} 新数组
 */
export function upsertRunSummary(list, run) {
  const summary = summarizeRun(run)
  const next = [...(list || [])]
  const at = next.findIndex((r) => r.id === summary.id)
  if (at >= 0) next[at] = { ...next[at], ...summary }
  else next.unshift(summary)
  next.sort((a, b) => String(b.startedAt || '').localeCompare(String(a.startedAt || '')))
  return next
}

/**
 * 摘要是否与事件不同：状态/阶段/错误/结束时间任一变化才需要重建
 * @param {Array<object>} list 现有摘要
 * @param {object} run 事件带来的摘要
 * @returns {boolean}
 */
export function summaryNeedsUpdate(list, run) {
  const exist = (list || []).find((r) => r.id === run?.id)
  if (!exist) return true
  return (
    exist.status !== run.status ||
    exist.currentStage !== run.currentStage ||
    exist.error !== run.error ||
    exist.finishedAt !== run.finishedAt
  )
}

/**
 * 每条流水线取最近一次运行
 * @param {Array<object>} runs 按开始时间倒序的运行摘要
 * @returns {Record<string, object>}
 */
export function lastRunByPipeline(runs) {
  const map = {}
  ;(runs || []).forEach((r) => {
    if (!map[r.pipelineId]) map[r.pipelineId] = r
  })
  return map
}

/**
 * 运行来源的中文标签（界面 / AI / 定时 / 补跑）
 * @param {string} t 来源
 * @returns {string}
 */
export function triggerLabel(t) {
  if (t === 'mcp') return 'AI'
  if (t === 'schedule') return '定时'
  if (t === 'catchup') return '补跑'
  return '界面'
}

/**
 * 运行中上传类任务的整体百分比。
 * 任务输出里带「正在上传 … （42%）」时才取，避免把别的百分号当真。
 * @param {object} run 运行快照
 * @returns {number} 0 表示没有上传进度
 */
export function liveUploadPercent(run) {
  if (run?.status !== 'running') return 0
  for (const st of run.stages || []) {
    for (const tr of st.tasks || []) {
      if (tr.status !== 'running') continue
      const out = String(tr.output || '')
      if (!/正在上传|正在计算文件校验/.test(out)) continue
      const m = out.match(/（(\d+)%）/)
      if (m) return Number(m[1])
    }
  }
  return 0
}

/**
 * 从失败/取消的运行为「失败复盘」抽出失败任务与输出尾巴
 * @param {object} run 运行快照
 * @param {number} [tailLines] 每个任务保留的输出行数
 * @returns {Array<{stage: string, name: string, exitCode: number|undefined, tail: string}>}
 */
export function collectFailedTasks(run, tailLines = 12) {
  if (!run?.stages) return []
  const out = []
  for (const st of run.stages) {
    for (const t of st.tasks || []) {
      if (t.status !== 'failed' && t.status !== 'cancelled') continue
      const raw = String(t.output || t.error || t.stderr || '')
      const lines = raw.trim().split('\n')
      out.push({
        stage: st.name || '',
        name: t.name || '',
        exitCode: t.exitCode,
        tail: lines.slice(-tailLines).join('\n'),
      })
    }
  }
  return out
}

/**
 * 应用一次 pipeline:log 增量。
 * 默认追加，replace=true 时整段覆盖；终态之后晚到的增量丢弃，
 * 否则会和补拉的完整快照重复显示。
 * @param {object} run 运行快照
 * @param {{runId: string, stage: number, task: number, text: string, replace?: boolean}} ev 日志事件
 * @returns {object|null} 更新后的运行（不修改入参，无变化返回 null）
 */
export function applyLogChunk(run, ev) {
  if (!ev?.runId || !ev.text) return null
  if (!run || run.id !== ev.runId) return null
  if (isRunSettled(run.status)) return null
  const task = run.stages?.[ev.stage]?.tasks?.[ev.task]
  if (!task) return null
  const nextTask = { ...task, output: ev.replace ? ev.text : (task.output || '') + ev.text }
  const stages = (run.stages || []).map((st, si) => {
    if (si !== ev.stage) return st
    return { ...st, tasks: (st.tasks || []).map((t, ti) => (ti === ev.task ? nextTask : t)) }
  })
  return { ...run, stages }
}

/**
 * 卡点弹窗的变量行：把后端 promptVars 转成可编辑行
 * @param {object} info pipeline:gate 事件
 * @returns {Array<{key: string, label: string, value: string, required: boolean}>}
 */
export function gateVarRowsFrom(info) {
  return (info?.promptVars || []).map((pv) => ({
    key: pv.key,
    label: pv.label || pv.key,
    value: pv.value ?? '',
    required: !!pv.required,
  }))
}

/**
 * 收集卡点变量并做必填校验
 * @param {Array<{key: string, label: string, value: string, required: boolean}>} rows 变量行
 * @returns {{vars: Record<string, string>, missing: object|null}}
 */
export function collectGateVars(rows) {
  const vars = {}
  ;(rows || []).forEach((r) => {
    if (r?.key) vars[r.key] = String(r.value ?? '').trim()
  })
  const missing = (rows || []).find((r) => r.required && !String(r.value ?? '').trim()) || null
  return { vars, missing }
}
