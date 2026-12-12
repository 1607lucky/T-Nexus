import { formatDuration, taskTypeMeta } from './pipelineModel'

// 画布节点的纯逻辑：副标题、元信息、变更标记、运行状态。
//
// 这些判断原本嵌在 PipelineCanvas 的 12 个函数里，模板直接调用它们；
// 结果是「节点上那行小字为什么这么显示」只能靠肉眼验证。
// 抽出来后：一条任务 → 一行副标题、几枚 chip，全部可单测。

/**
 * 取某个阶段的运行快照。
 * @param {object} run 运行结果
 * @param {number} si 阶段下标
 * @returns {object|null} 阶段状态
 */
export function stageRunAt(run, si) {
  return run?.stages?.[si] || null
}

/**
 * 取某个任务的运行快照。
 * @param {object} run 运行结果
 * @param {number} si 阶段下标
 * @param {number} ti 任务下标
 * @returns {object|null} 任务状态
 */
export function taskRunAt(run, si, ti) {
  return run?.stages?.[si]?.tasks?.[ti] || null
}

/**
 * 阶段状态串（无运行结果为空串，模板里直接判真假）。
 * @param {object} run 运行结果
 * @param {number} si 阶段下标
 * @returns {string} 状态
 */
export function stageStatus(run, si) {
  return stageRunAt(run, si)?.status || ''
}

/**
 * 任务状态串。
 * @param {object} run 运行结果
 * @param {number} si 阶段下标
 * @param {number} ti 任务下标
 * @returns {string} 状态
 */
export function taskStatus(run, si, ti) {
  return taskRunAt(run, si, ti)?.status || ''
}

/**
 * 阶段级变更标记（审批预览）：只认 task === -1 的那条。
 * @param {Array<object>} marks 变更标记
 * @param {number} si 阶段下标
 * @returns {object} 标记（无则空对象）
 */
export function stageMarkOf(marks, si) {
  return (marks || []).find((m) => m.stage === si && m.task === -1) || {}
}

/**
 * 任务级变更标记：任务自己的标记优先；否则继承阶段整体的新增 / 删除。
 * 阶段被整体删除时，段内每个任务都该显示「已删除」，否则会误导审阅者。
 * @param {Array<object>} marks 变更标记
 * @param {number} si 阶段下标
 * @param {number} ti 任务下标
 * @returns {object} 标记（无则空对象）
 */
export function taskMarkOf(marks, si, ti) {
  const own = (marks || []).find((m) => m.stage === si && m.task === ti)
  if (own) return own
  const sm = stageMarkOf(marks, si)
  if (sm.kind === 'added' || sm.kind === 'removed') return sm
  return {}
}

/**
 * 任务本次改动的字段明细（仅 modified 标记带 fields）。
 * @param {Array<object>} marks 变更标记
 * @param {number} si 阶段下标
 * @param {number} ti 任务下标
 * @returns {Array<{key: string, old: any, new: any}>} 字段差异
 */
export function changedFieldsOf(marks, si, ti) {
  const mark = (marks || []).find((m) => m.stage === si && m.task === ti)
  return mark?.fields || []
}

/**
 * 脚本是否属于本次改动（决定副标题要不要高亮）。
 * @param {Array<object>} marks 变更标记
 * @param {number} si 阶段下标
 * @param {number} ti 任务下标
 * @returns {boolean} 是否改动
 */
export function scriptChangedAt(marks, si, ti) {
  return changedFieldsOf(marks, si, ti).some((f) => f.key === 'script')
}

/**
 * 脚本第一行有效内容，作为节点副标题。
 * @param {string} script 脚本正文
 * @returns {string} 副标题
 */
export function scriptPreview(script) {
  const text = String(script || '').trim()
  if (!text) return '尚未填写脚本'
  const first = text.split(/\r?\n/).find((l) => l.trim()) || text
  return first.trim()
}

/**
 * 节点副标题：每种任务展示自己最有信息量的一行。
 * 缺字段时写「未填…」而不是留空——空节点看起来像坏了。
 * @param {object} task 任务
 * @returns {string} 副标题
 */
export function taskSubtitle(task) {
  switch (task?.type) {
    case 'upload':
      return `${task.localPath || '未填本机路径'} → ${task.remotePath || '未填远端路径'}`
    case 'download':
      return `${task.remotePath || '未填远端路径'} → ${task.localPath || '未填本机路径'}`
    case 's3_upload':
      return `${task.localPath || '未填本机路径'} → S3 ${task.remotePath || '桶根'}`
    case 's3_download':
      return `S3 ${task.remotePath || '未填对象键'} → ${task.localPath || '未填本机路径'}`
    case 'wait':
      return `等待 ${Number(task.waitSecs) || 0} 秒`
    case 'approve':
      return task.message || '请人工确认后继续'
    case 'http':
      return `${task.method || 'GET'} ${task.url || '未填地址'} · 期望 ${Number(task.expectStatus) || 200}`
    default:
      return scriptPreview(task?.script)
  }
}

/**
 * 节点底部的小 chip：目标、重试、失败继续、工作目录、耗时……
 * @param {object} task 任务
 * @param {object|null} taskRun 该任务的运行结果
 * @returns {string[]} chip 文案（有序）
 */
export function taskMetaChips(task, taskRun) {
  const out = []
  if (!task) return out
  if (task.type === 'ssh' || task.type === 'upload' || task.type === 'download') {
    out.push(task.server || '未选服务器')
  }
  if (task.type === 's3_upload' || task.type === 's3_download') {
    out.push(task.s3 ? `S3 ${task.s3}` : '未选 S3')
  }
  if (Number(task.retry) > 0) out.push(`重试 ${task.retry}`)
  if (task.continueOnFail) out.push('失败继续')
  if ((task.type === 'shell' || task.type === 'ssh') && task.workdir) out.push(task.workdir)
  if (task.type === 'http' && Number(task.intervalSecs) > 0) out.push(`间隔 ${task.intervalSecs}s`)
  if (task.type === 'wait' && !Number(task.waitSecs)) out.push(taskTypeMeta(task.type).label)
  if (taskRun?.durationMs) out.push(formatDuration(taskRun.durationMs))
  return out
}
