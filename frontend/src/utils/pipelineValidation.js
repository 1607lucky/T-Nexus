// 流水线保存前的本地校验。
//
// 原本是一串「if 服务器/if S3/if 脚本/if 等待…」排在视图里，
// 加一种任务类型就要动那一坨；这里改成**策略表**：
// 每个任务类型声明自己必填哪几个字段、缺了怎么说，
// 新增类型 = 加一行表，校验循环本身不再变。
//
// 返回结构带 si/ti，页面据此直接定位到出问题的输入框，
// 而不是弹一句「保存失败」让人自己找。

import { VAR_KEY_RE, envRowIssues, normalizeTaskType } from './pipelineModel'

/**
 * 每类任务的必填规则（顺序即提示优先级，与原实现一致）。
 *
 * - `fields`：必填字段（trim 后不能为空）
 * - `custom`：字段规则表达不了的情况（条件必填、正则）
 * - 返回空串表示通过
 */
const TASK_RULES = {
  ssh: {
    fields: [
      { key: 'server', msg: (n) => `任务「${n}」还没有选择目标服务器` },
      { key: 'script', msg: (n) => `任务「${n}」的脚本为空` },
    ],
  },
  upload: {
    fields: [
      { key: 'server', msg: (n) => `任务「${n}」还没有选择目标服务器` },
      { key: 'localPath', msg: (n) => `任务「${n}」还没有填写本机路径` },
      { key: 'remotePath', msg: (n) => `任务「${n}」还没有填写远端路径` },
    ],
  },
  download: {
    fields: [
      { key: 'server', msg: (n) => `任务「${n}」还没有选择目标服务器` },
      { key: 'localPath', msg: (n) => `任务「${n}」还没有填写本机路径` },
      { key: 'remotePath', msg: (n) => `任务「${n}」还没有填写远端路径` },
    ],
  },
  s3_upload: {
    fields: [
      { key: 's3', msg: (n) => `任务「${n}」还没有选择 S3 配置` },
      { key: 'localPath', msg: (n) => `任务「${n}」还没有填写本机路径` },
    ],
  },
  s3_download: {
    fields: [
      { key: 's3', msg: (n) => `任务「${n}」还没有选择 S3 配置` },
      { key: 'localPath', msg: (n) => `任务「${n}」还没有填写本机路径` },
      { key: 'remotePath', msg: (n) => `任务「${n}」还没有填写对象键` },
    ],
  },
  shell: {
    fields: [{ key: 'script', msg: (n) => `任务「${n}」的脚本为空` }],
  },
  wait: {
    custom: (t, n) => (Number(t.waitSecs) > 0 ? '' : `任务「${n}」需要填写等待秒数`),
  },
  http: {
    custom: (t, n) =>
      /^https?:\/\/\S+$/i.test(String(t.url || '').trim())
        ? ''
        : `任务「${n}」的检查地址需要以 http:// 或 https:// 开头`,
  },
}

/**
 * 校验单个任务
 * @param {object} task 编辑态任务
 * @param {string} name 缺名时的兜底显示名
 * @returns {string} 空串表示通过
 */
export function taskBodyIssue(task, name) {
  const rule = TASK_RULES[normalizeTaskType(task?.type)]
  if (!rule) return ''
  for (const f of rule.fields || []) {
    if (!String(task?.[f.key] ?? '').trim()) return f.msg(name)
  }
  if (rule.custom) return rule.custom(task || {}, name)
  return ''
}

/**
 * 变量名问题：空名与不合法的名字分别提示，带位置
 * @param {Array<{key: string}>} variables 变量行
 * @returns {{index: number, msg: string}|null}
 */
export function firstVariableIssue(variables) {
  const list = variables || []
  for (let i = 0; i < list.length; i += 1) {
    const key = String(list[i]?.key || '').trim()
    if (!key) return { index: i, msg: `第 ${i + 1} 个流水线变量还没有填写变量名，保存时会被忽略` }
    if (!VAR_KEY_RE.test(key)) {
      return { index: i, msg: `第 ${i + 1} 个流水线变量名「${key}」不合法：只能用字母、数字、下划线，且不能以数字开头` }
    }
  }
  return null
}

/**
 * 任务环境变量格式问题
 * @param {Array<object>} stages 阶段
 * @returns {{si: number, ti: number, name: string, msg: string}|null}
 */
export function firstTaskEnvIssue(stages) {
  for (let si = 0; si < (stages || []).length; si += 1) {
    const tasks = stages[si].tasks || []
    for (let ti = 0; ti < tasks.length; ti += 1) {
      const issues = envRowIssues(tasks[ti].envRows)
      if (issues.length) return { si, ti, name: tasks[ti].name, msg: issues[0].msg }
    }
  }
  return null
}

/**
 * 任务正文必填问题
 * @param {Array<object>} stages 阶段
 * @returns {{si: number, ti: number, msg: string}|null}
 */
export function firstTaskBodyIssue(stages) {
  for (let si = 0; si < (stages || []).length; si += 1) {
    const tasks = stages[si].tasks || []
    for (let ti = 0; ti < tasks.length; ti += 1) {
      const t = tasks[ti]
      const name = t.name || `任务 ${si + 1}-${ti + 1}`
      const msg = taskBodyIssue(t, name)
      if (msg) return { si, ti, msg }
    }
  }
  return null
}

/**
 * 全部保存前校验，按「先整体、后局部」的顺序返回第一个问题。
 *
 * 顺序有讲究：先拦名字与阶段这种「整条流水线级别」的问题，
 * 再拦具体字段——否则用户会被一个任务里的空输入框挡住，
 * 却没发现流水线连名字都没填。
 *
 * @param {object} model 编辑态模型
 * @returns {{msg: string, focus: {kind: string, si?: number, ti?: number}}|null}
 */
export function validatePipeline(model) {
  if (!String(model?.name || '').trim()) {
    return { msg: '请填写流水线名称', focus: { kind: 'pipeline' } }
  }
  if (!(model?.stages || []).length) {
    return { msg: '至少需要一个阶段', focus: { kind: 'pipeline' } }
  }
  const v = firstVariableIssue(model.variables)
  if (v) return { msg: v.msg, focus: { kind: 'pipeline' } }
  const e = firstTaskEnvIssue(model.stages)
  if (e) {
    return { msg: `任务「${e.name}」的环境变量：${e.msg}`, focus: { kind: 'task', si: e.si, ti: e.ti } }
  }
  const b = firstTaskBodyIssue(model.stages)
  if (b) return { msg: b.msg, focus: { kind: 'task', si: b.si, ti: b.ti } }
  return null
}
