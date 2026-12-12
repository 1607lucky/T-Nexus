import { describe, expect, it } from 'vitest'
import {
  changedFieldsOf,
  scriptChangedAt,
  scriptPreview,
  stageMarkOf,
  stageStatus,
  taskMarkOf,
  taskMetaChips,
  taskRunAt,
  taskStatus,
  taskSubtitle,
} from './pipelineCanvas'

const RUN = {
  stages: [
    { status: 'success', tasks: [{ status: 'success', durationMs: 1500 }, { status: 'failed' }] },
    { status: 'running', tasks: [{}] },
  ],
}

describe('运行快照读取', () => {
  it('按坐标取任务结果', () => {
    expect(taskRunAt(RUN, 0, 1)).toEqual({ status: 'failed' })
  })

  it('越界或缺失返回 null 而不是抛错', () => {
    expect(taskRunAt(RUN, 9, 9)).toBeNull()
    expect(taskRunAt(null, 0, 0)).toBeNull()
  })

  it('阶段 / 任务状态串缺省为空', () => {
    expect(stageStatus(RUN, 0)).toBe('success')
    expect(stageStatus(RUN, 9)).toBe('')
    expect(taskStatus(RUN, 0, 0)).toBe('success')
    expect(taskStatus(RUN, 1, 0)).toBe('')
  })
})

describe('变更标记', () => {
  const marks = [
    { stage: 0, task: -1, kind: 'added' },
    { stage: 1, task: 0, kind: 'modified', fields: [{ key: 'script', old: 'a', new: 'b' }] },
    { stage: 2, task: -1, kind: 'removed' },
    { stage: 2, task: 0, kind: 'added', note: '新任务' },
  ]

  it('阶段标记只认 task = -1', () => {
    expect(stageMarkOf(marks, 0).kind).toBe('added')
    expect(stageMarkOf(marks, 1)).toEqual({})
  })

  it('任务自身标记优先于阶段整体标记', () => {
    expect(taskMarkOf(marks, 2, 0).kind).toBe('added')
    expect(taskMarkOf(marks, 2, 0).note).toBe('新任务')
  })

  it('阶段整体新增 / 删除会被任务继承', () => {
    expect(taskMarkOf(marks, 2, 5).kind).toBe('removed')
    expect(taskMarkOf(marks, 0, 3).kind).toBe('added')
  })

  it('阶段整体「修改」不继承给每个任务', () => {
    const onlyStageModified = [{ stage: 3, task: -1, kind: 'modified' }]
    expect(taskMarkOf(onlyStageModified, 3, 0)).toEqual({})
  })

  it('无标记返回空对象', () => {
    expect(taskMarkOf(undefined, 0, 0)).toEqual({})
    expect(stageMarkOf(undefined, 0)).toEqual({})
  })

  it('改动字段只有 modified 标记才有', () => {
    expect(changedFieldsOf(marks, 1, 0)).toHaveLength(1)
    expect(changedFieldsOf(marks, 0, 0)).toEqual([])
  })

  it('脚本改动可被单独识别', () => {
    expect(scriptChangedAt(marks, 1, 0)).toBe(true)
    expect(scriptChangedAt(marks, 0, 0)).toBe(false)
    const other = [{ stage: 0, task: 0, kind: 'modified', fields: [{ key: 'url', old: 'a', new: 'b' }] }]
    expect(scriptChangedAt(other, 0, 0)).toBe(false)
  })
})

describe('scriptPreview', () => {
  it('取第一行有效内容', () => {
    expect(scriptPreview('\n\n  npm run build\nnpm test')).toBe('npm run build')
  })

  it('空脚本给固定文案', () => {
    expect(scriptPreview('')).toBe('尚未填写脚本')
    expect(scriptPreview('   \n  ')).toBe('尚未填写脚本')
    expect(scriptPreview(undefined)).toBe('尚未填写脚本')
  })

  it('CRLF 换行也能取首行', () => {
    expect(scriptPreview('a\r\nb')).toBe('a')
  })
})

describe('taskSubtitle', () => {
  it('上传：本机 → 远端', () => {
    expect(taskSubtitle({ type: 'upload', localPath: '/a', remotePath: '/b' })).toBe('/a → /b')
  })

  it('下载方向相反', () => {
    expect(taskSubtitle({ type: 'download', localPath: '/a', remotePath: '/b' })).toBe('/b → /a')
  })

  it('S3 上传目标缺省写「桶根」', () => {
    expect(taskSubtitle({ type: 's3_upload', localPath: '/a' })).toBe('/a → S3 桶根')
  })

  it('S3 下载源缺省写未填对象键', () => {
    expect(taskSubtitle({ type: 's3_download', localPath: '/a' })).toBe('S3 未填对象键 → /a')
  })

  it('等待任务显示秒数，0 也照实显示', () => {
    expect(taskSubtitle({ type: 'wait', waitSecs: 30 })).toBe('等待 30 秒')
    expect(taskSubtitle({ type: 'wait' })).toBe('等待 0 秒')
  })

  it('卡点缺说明时给默认提示', () => {
    expect(taskSubtitle({ type: 'approve', message: '' })).toBe('请人工确认后继续')
  })

  it('HTTP 缺字段时方法默认 GET、状态码默认 200', () => {
    expect(taskSubtitle({ type: 'http' })).toBe('GET 未填地址 · 期望 200')
  })

  it('脚本类任务回落首行脚本', () => {
    expect(taskSubtitle({ type: 'shell', script: 'make build' })).toBe('make build')
  })

  it('空任务不炸', () => {
    expect(taskSubtitle(undefined)).toBe('尚未填写脚本')
  })
})

describe('taskMetaChips', () => {
  it('服务器任务显示服务器，缺省提示未选', () => {
    expect(taskMetaChips({ type: 'ssh', server: 'web-1' }, null)).toEqual(['web-1'])
    expect(taskMetaChips({ type: 'ssh' }, null)).toEqual(['未选服务器'])
  })

  it('S3 任务显示存储别名', () => {
    expect(taskMetaChips({ type: 's3_upload', s3: 'oss-prod' }, null)).toEqual(['S3 oss-prod'])
    expect(taskMetaChips({ type: 's3_download' }, null)).toEqual(['未选 S3'])
  })

  it('重试 / 失败继续按需出现', () => {
    expect(taskMetaChips({ type: 'http', retry: 2 }, null)).toEqual(['重试 2'])
    expect(taskMetaChips({ type: 'http', continueOnFail: true }, null)).toEqual(['失败继续'])
  })

  it('脚本任务带工作目录', () => {
    expect(taskMetaChips({ type: 'shell', workdir: '/opt/app' }, null)).toEqual(['/opt/app'])
  })

  it('HTTP 重试间隔与等待任务兜底标签', () => {
    expect(taskMetaChips({ type: 'http', intervalSecs: 5 }, null)).toEqual(['间隔 5s'])
    expect(taskMetaChips({ type: 'wait' }, null)).toEqual(['等待'])
  })

  it('有运行耗时时追加在末尾', () => {
    const chips = taskMetaChips({ type: 'shell', workdir: '/w' }, { durationMs: 1500 })
    expect(chips[chips.length - 1]).toContain('1.5')
  })

  it('空任务返回空数组', () => {
    expect(taskMetaChips(null, null)).toEqual([])
  })
})
