import { describe, expect, it } from 'vitest'
import {
  CUSTOM_SOURCE_LABEL,
  DEFAULT_DOWNLOAD_SOURCES,
  assetMetaText,
  autoStartDescription,
  autoStartSaveNotice,
  checkedAtText,
  downloadSources,
  formatMb,
  keyringBackendLabel,
  progressText,
  updatePanel,
  vaultSummary,
} from './settingsDigest'

describe('formatMb', () => {
  it('按一位小数换算 MB', () => {
    expect(formatMb(1024 * 1024)).toBe('1.0')
    expect(formatMb(1024 * 1024 * 3.5)).toBe('3.5')
  })
  it('空值与非数字按 0 处理', () => {
    expect(formatMb(null)).toBe('0.0')
    expect(formatMb(undefined)).toBe('0.0')
    expect(formatMb('abc')).toBe('0.0')
    expect(formatMb(-10)).toBe('0.0')
  })
})

describe('progressText', () => {
  it('校验阶段给固定文案', () => {
    expect(progressText({ stage: 'verify', received: 10, total: 20 })).toBe('正在校验安装包…')
  })
  it('有总大小给分子/分母', () => {
    expect(progressText({ stage: 'download', received: 1024 * 1024, total: 1024 * 1024 * 4 })).toBe(
      '正在下载 1.0 / 4.0 MB',
    )
  })
  it('无总大小只给已下载', () => {
    expect(progressText({ stage: 'download', received: 1024 * 1024, total: 0 })).toBe('正在下载 1.0 MB')
  })
  it('空参数不抛错', () => {
    expect(progressText()).toBe('正在下载 0.0 MB')
  })
})

describe('checkedAtText', () => {
  it('无时间返回空串', () => {
    expect(checkedAtText('')).toBe('')
    expect(checkedAtText(null)).toBe('')
  })
  it('非法时间返回空串', () => {
    expect(checkedAtText('not-a-date')).toBe('')
  })
  it('合法时间带上检查前缀', () => {
    const text = checkedAtText('2026-01-02T03:04:05Z')
    expect(text.startsWith('（')).toBe(true)
    expect(text.endsWith(' 检查）')).toBe(true)
  })
})

describe('assetMetaText', () => {
  it('大小与发布日期用 · 连接', () => {
    expect(assetMetaText({ size: 1024 * 1024 * 2, pubDate: '2026-01-02T00:00:00Z' })).toMatch(
      /^2\.0 MB · /,
    )
  })
  it('只有大小', () => {
    expect(assetMetaText({ size: 1024 * 1024 })).toBe('1.0 MB')
  })
  it('非法发布日期原样回显', () => {
    expect(assetMetaText({ size: 0, pubDate: '昨天' })).toBe('昨天')
  })
  it('空对象返回空串', () => {
    expect(assetMetaText()).toBe('')
  })
})

describe('downloadSources', () => {
  it('后端无列表时用内置兜底', () => {
    expect(downloadSources(null, '')).toEqual(DEFAULT_DOWNLOAD_SOURCES)
    expect(downloadSources([], '')).toEqual(DEFAULT_DOWNLOAD_SOURCES)
  })
  it('过滤空标签并沿用后端顺序', () => {
    expect(downloadSources([{ label: ' A ' }, { label: '' }, null], '')).toEqual([{ label: 'A' }])
  })
  it('填了自定义代理就补自定义源', () => {
    const list = downloadSources([{ label: 'A' }], 'https://mirror.example.com')
    expect(list.map((s) => s.label)).toEqual(['A', CUSTOM_SOURCE_LABEL])
  })
  it('后端已含自定义时不重复追加', () => {
    const list = downloadSources([{ label: CUSTOM_SOURCE_LABEL }], 'https://mirror.example.com')
    expect(list).toHaveLength(1)
  })
  it('空白代理不补自定义', () => {
    expect(downloadSources([{ label: 'A' }], '   ')).toEqual([{ label: 'A' }])
  })
})

describe('updatePanel', () => {
  it('下载中优先', () => {
    expect(updatePanel({ downloading: true, progress: { stage: 'ready' }, result: { ok: true } })).toBe(
      'downloading',
    )
  })
  it('待安装次之', () => {
    expect(updatePanel({ downloading: false, progress: { stage: 'ready' }, result: { ok: true } })).toBe(
      'ready',
    )
  })
  it('有新版本且未跳过', () => {
    expect(updatePanel({ result: { ok: true, hasUpdate: true, skipped: false } })).toBe('update')
  })
  it('新版本已被跳过', () => {
    expect(updatePanel({ result: { ok: true, hasUpdate: true, skipped: true } })).toBe('skipped')
  })
  it('已是最新', () => {
    expect(updatePanel({ result: { ok: true, hasUpdate: false } })).toBe('latest')
  })
  it('检查失败', () => {
    expect(updatePanel({ error: '网络错误' })).toBe('error')
  })
  it('什么都还没有', () => {
    expect(updatePanel({})).toBe('idle')
    expect(updatePanel()).toBe('idle')
  })
  it('result 不 ok 时不误判为最新', () => {
    expect(updatePanel({ result: { ok: false } })).toBe('idle')
  })
})

describe('keyringBackendLabel', () => {
  it('已知后端转中性文案', () => {
    expect(keyringBackendLabel('keyring')).toBe('系统钥匙串')
    expect(keyringBackendLabel('file')).toBe('本地加密文件')
  })
  it('未知后端显示占位', () => {
    expect(keyringBackendLabel('')).toBe('—')
    expect(keyringBackendLabel('weird')).toBe('—')
  })
})

describe('vaultSummary', () => {
  it('解锁 + 主密码 + 钥匙串', () => {
    expect(vaultSummary({ unlocked: true, mode: 'master', keyringBackend: 'keyring' })).toBe(
      '已解锁 · 主密码模式 · 密钥存储：系统钥匙串',
    )
  })
  it('锁定 + 基础模式 + 未知后端', () => {
    expect(vaultSummary({ unlocked: false, mode: 'basic' })).toBe('已锁定 · 基础模式 · 密钥存储：—')
  })
  it('空状态按锁定基础模式', () => {
    expect(vaultSummary()).toBe('已锁定 · 基础模式 · 密钥存储：—')
  })
})

describe('autoStartDescription', () => {
  it('不支持时给 hint 或默认文案', () => {
    expect(autoStartDescription({ supported: false, hint: '本机不支持' })).toBe('本机不支持')
    expect(autoStartDescription({ supported: false })).toBe('当前系统暂不支持开机自启。')
  })
  it('待系统批准优先于 hint 以外的状态', () => {
    expect(autoStartDescription({ supported: true, needsApproval: true })).toContain('需在「系统设置')
  })
  it('后端 hint 覆盖常规说明', () => {
    expect(autoStartDescription({ supported: true, hint: '后端提示' })).toBe('后端提示')
  })
  it('已开启', () => {
    expect(autoStartDescription({ supported: true, enabled: true })).toContain('已登记为系统登录项')
  })
  it('未开启', () => {
    expect(autoStartDescription({ supported: true, enabled: false })).toContain('登录系统后自动打开')
  })
})

describe('autoStartSaveNotice', () => {
  it('待批准给 warning', () => {
    const n = autoStartSaveNotice({ needsApproval: true }, true)
    expect(n.type).toBe('warning')
    expect(n.message).toContain('登录项与扩展')
  })
  it('开启成功', () => {
    expect(autoStartSaveNotice({ enabled: true }, true)).toEqual({
      type: 'success',
      message: '已登记为系统登录项',
    })
  })
  it('关闭成功', () => {
    expect(autoStartSaveNotice({ enabled: false }, false)).toEqual({
      type: 'success',
      message: '已关闭开机自启',
    })
  })
  it('开了但系统没登记，给 warning', () => {
    const n = autoStartSaveNotice({ enabled: false }, true)
    expect(n.type).toBe('warning')
  })
  it('关了但系统仍登记，给 warning', () => {
    const n = autoStartSaveNotice({ enabled: true }, false)
    expect(n.type).toBe('warning')
  })
})
