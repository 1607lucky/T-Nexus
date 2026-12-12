import { describe, expect, it } from 'vitest'
import {
  firstTaskBodyIssue,
  firstTaskEnvIssue,
  firstVariableIssue,
  taskBodyIssue,
  validatePipeline,
} from './pipelineValidation'

// 校验的职责是「保存前把人指到那个输入框」，所以断言里除了 msg 也钉 focus，
// 不然改着改着就会退化成「弹一句保存失败，人自己找」。

const stage = (tasks) => [{ name: 's1', tasks }]
const task = (over = {}) => ({ name: 't', type: 'shell', script: 'echo ok', ...over })

describe('taskBodyIssue', () => {
  it('ssh 要服务器与脚本', () => {
    expect(taskBodyIssue({ type: 'ssh', script: 'x' }, 'a')).toBe('任务「a」还没有选择目标服务器')
    expect(taskBodyIssue({ type: 'ssh', server: 's', script: ' ' }, 'a')).toBe('任务「a」的脚本为空')
    expect(taskBodyIssue({ type: 'ssh', server: 's', script: 'x' }, 'a')).toBe('')
  })

  it('upload / download 要服务器与两端路径', () => {
    expect(taskBodyIssue({ type: 'upload', server: 's' }, 'a')).toBe('任务「a」还没有填写本机路径')
    expect(taskBodyIssue({ type: 'upload', server: 's', localPath: '/a' }, 'a')).toBe('任务「a」还没有填写远端路径')
    expect(taskBodyIssue({ type: 'download', localPath: '/a', remotePath: '/b' }, 'a')).toBe(
      '任务「a」还没有选择目标服务器',
    )
    expect(taskBodyIssue({ type: 'download', server: 's', localPath: '/a', remotePath: '/b' }, 'a')).toBe('')
  })

  it('s3 上传 / 下载的必填项不同', () => {
    expect(taskBodyIssue({ type: 's3_upload', localPath: '/a' }, 'a')).toBe('任务「a」还没有选择 S3 配置')
    expect(taskBodyIssue({ type: 's3_upload', s3: 'x', localPath: '/a' }, 'a')).toBe('')
    expect(taskBodyIssue({ type: 's3_download', s3: 'x', localPath: '/a' }, 'a')).toBe('任务「a」还没有填写对象键')
  })

  it('wait 要正数秒，http 要合法地址', () => {
    expect(taskBodyIssue({ type: 'wait', waitSecs: 0 }, 'a')).toBe('任务「a」需要填写等待秒数')
    expect(taskBodyIssue({ type: 'wait', waitSecs: 5 }, 'a')).toBe('')
    expect(taskBodyIssue({ type: 'http', url: 'ftp://x' }, 'a')).toBe('任务「a」的检查地址需要以 http:// 或 https:// 开头')
    expect(taskBodyIssue({ type: 'http', url: 'https://x' }, 'a')).toBe('')
  })

  it('审批任务没有必填项', () => {
    expect(taskBodyIssue({ type: 'approve' }, 'a')).toBe('')
  })
})

describe('firstVariableIssue', () => {
  it('空名与非法名分别提示，带位置', () => {
    expect(firstVariableIssue([{ key: 'OK' }, { key: ' ' }])).toEqual({
      index: 1,
      msg: '第 2 个流水线变量还没有填写变量名，保存时会被忽略',
    })
    expect(firstVariableIssue([{ key: '1BAD' }])?.index).toBe(0)
    expect(firstVariableIssue([{ key: '1BAD' }])?.msg).toContain('不合法')
  })

  it('全部合法时返回 null', () => {
    expect(firstVariableIssue([{ key: 'OK' }, { key: '_x1' }])).toBeNull()
    expect(firstVariableIssue([])).toBeNull()
  })
})

describe('firstTaskEnvIssue', () => {
  it('定位到出问题的任务', () => {
    const issue = firstTaskEnvIssue(stage([task(), task({ envRows: [{ key: '', value: '' }] })]))
    expect(issue).toMatchObject({ si: 0, ti: 1, name: 't' })
    expect(issue.msg).toBeTruthy()
  })

  it('没有问题时返回 null', () => {
    expect(firstTaskEnvIssue(stage([task()]))).toBeNull()
  })
})

describe('firstTaskBodyIssue', () => {
  it('定位到第一个正文有问题的任务', () => {
    expect(firstTaskBodyIssue(stage([task(), task({ type: 'wait', waitSecs: 0 })]))).toMatchObject({ si: 0, ti: 1 })
    expect(firstTaskBodyIssue(stage([task()]))).toBeNull()
  })

  it('任务没填名字时用位置兜底显示', () => {
    const issue = firstTaskBodyIssue(stage([task({ name: '', type: 'wait', waitSecs: 0 })]))
    expect(issue.msg).toContain('任务 1-1')
  })
})

describe('validatePipeline', () => {
  const model = (over = {}) => ({
    name: '发布',
    stages: stage([task()]),
    variables: [],
    ...over,
  })

  it('先拦整条流水线级别的问题', () => {
    expect(validatePipeline(model({ name: ' ' }))).toEqual({ msg: '请填写流水线名称', focus: { kind: 'pipeline' } })
    expect(validatePipeline(model({ stages: [] }))).toEqual({ msg: '至少需要一个阶段', focus: { kind: 'pipeline' } })
    expect(validatePipeline(model({ variables: [{ key: 'bad key' }] })).focus).toEqual({ kind: 'pipeline' })
  })

  it('再拦具体任务，并带定位', () => {
    const r = validatePipeline(model({ stages: stage([task(), task({ type: 'wait', waitSecs: 0 })]) }))
    expect(r.focus).toEqual({ kind: 'task', si: 0, ti: 1 })
  })

  it('通过时返回 null', () => {
    expect(validatePipeline(model())).toBeNull()
  })
})
