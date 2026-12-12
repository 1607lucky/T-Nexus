import { describe, expect, it } from 'vitest'
import { PATH_MODES, pathFieldsFor, splitCodeSpans } from './taskFieldSpecs'

describe('pathFieldsFor', () => {
  it('上传先源后目标，且源在本机', () => {
    const fields = pathFieldsFor('upload')
    expect(fields.map((f) => f.key)).toEqual(['localPath', 'remotePath'])
    expect(fields[0].label).toContain('本机')
    expect(fields[1].label).toContain('远端')
  })

  it('下载方向与上传相反', () => {
    const fields = pathFieldsFor('download')
    expect(fields.map((f) => f.key)).toEqual(['remotePath', 'localPath'])
    expect(fields[0].label).toContain('远端')
    expect(fields[1].label).toContain('本机')
  })

  it('S3 上传说的是对象键而不是远端路径', () => {
    const fields = pathFieldsFor('s3_upload')
    expect(fields[1].label).toContain('对象键')
  })

  it('S3 下载源是对象键、目标是本机路径', () => {
    const fields = pathFieldsFor('s3_download')
    expect(fields.map((f) => f.key)).toEqual(['remotePath', 'localPath'])
    expect(fields[0].label).toContain('对象键')
    expect(fields[1].label).toContain('本机')
  })

  it('每个字段都有标签、占位符与至少一段说明', () => {
    PATH_MODES.forEach((mode) => {
      pathFieldsFor(mode).forEach((f) => {
        expect(f.label.length).toBeGreaterThan(0)
        expect(f.placeholder.length).toBeGreaterThan(0)
        expect(f.help.length).toBeGreaterThan(0)
      })
    })
  })

  it('默认气泡宽度 280，特殊字段可覆盖', () => {
    expect(pathFieldsFor('upload').every((f) => f.helpWidth === 280)).toBe(true)
    expect(pathFieldsFor('s3_upload')[1].helpWidth).toBe(320)
  })

  it('未知模式不猜字段', () => {
    expect(pathFieldsFor('ssh')).toEqual([])
    expect(pathFieldsFor('')).toEqual([])
    expect(pathFieldsFor(undefined)).toEqual([])
  })

  it('返回值是副本，改它不影响下一次渲染', () => {
    const first = pathFieldsFor('upload')
    first[0].label = '被改了'
    expect(pathFieldsFor('upload')[0].label).not.toBe('被改了')
  })
})

describe('splitCodeSpans', () => {
  it('无代码片段时整段作为文字', () => {
    expect(splitCodeSpans('远端目录不存在会自动创建。')).toEqual([
      { text: '远端目录不存在会自动创建。', code: false },
    ])
  })

  it('拆出中间代码片段并保留两侧文字', () => {
    expect(splitCodeSpans('写 `${VAR}` 即可')).toEqual([
      { text: '写 ', code: false },
      { text: '${VAR}', code: true },
      { text: ' 即可', code: false },
    ])
  })

  it('支持多个代码片段', () => {
    expect(splitCodeSpans('以 `/` 结尾，如 `releases/`')).toEqual([
      { text: '以 ', code: false },
      { text: '/', code: true },
      { text: ' 结尾，如 ', code: false },
      { text: 'releases/', code: true },
    ])
  })

  it('开头就是代码片段时不产生空文字段', () => {
    expect(splitCodeSpans('`a` 后')).toEqual([
      { text: 'a', code: true },
      { text: ' 后', code: false },
    ])
  })

  it('落单的反引号按普通字符处理，不吞字', () => {
    const parts = splitCodeSpans('以 ` 开头')
    expect(parts.map((p) => p.text).join('')).toBe('以 ` 开头')
    expect(parts.some((p) => p.code)).toBe(false)
  })

  it('空值返回空数组', () => {
    expect(splitCodeSpans('')).toEqual([])
    expect(splitCodeSpans(null)).toEqual([])
    expect(splitCodeSpans(undefined)).toEqual([])
  })
})
