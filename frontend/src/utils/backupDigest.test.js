import { describe, expect, it } from 'vitest'
import {
  LABEL_MAX,
  autoBackupGuard,
  blankBackupForm,
  buildBackupPayload,
  exportFileName,
  formFromBackupSettings,
  formatSize,
  lastBackupLabel,
  locationLabel,
  s3OptionLabel,
  sanitizeBackupLabel,
} from './backupDigest'

describe('blankBackupForm', () => {
  it('默认提醒 14 天、间隔 7 天、保留 10 份、仅本机', () => {
    const f = blankBackupForm()
    expect(f.backupRemindDays).toBe(14)
    expect(f.autoBackupIntervalDays).toBe(7)
    expect(f.autoBackupKeep).toBe(10)
    expect(f.autoBackupTarget).toBe('local')
    expect(f.autoBackupEnabled).toBe(false)
  })
  it('每次返回独立对象', () => {
    const a = blankBackupForm()
    a.backupLabel = 'x'
    expect(blankBackupForm().backupLabel).toBe('')
  })
})

describe('sanitizeBackupLabel', () => {
  it('非法文件名字符换成连字符', () => {
    expect(sanitizeBackupLabel('prod:01/02')).toBe('prod-01-02')
  })
  it('空白折叠成单个连字符', () => {
    expect(sanitizeBackupLabel('办公  本机')).toBe('办公-本机')
  })
  it('连续连字符折叠', () => {
    expect(sanitizeBackupLabel('a---b')).toBe('a-b')
  })
  it('去掉首尾的连接符与点', () => {
    expect(sanitizeBackupLabel('..prod-')).toBe('prod')
    expect(sanitizeBackupLabel('-_-prod..')).toBe('prod')
  })
  it('空与纯空白给空串', () => {
    expect(sanitizeBackupLabel('')).toBe('')
    expect(sanitizeBackupLabel('   ')).toBe('')
    expect(sanitizeBackupLabel(null)).toBe('')
  })
  it('截断到上限', () => {
    expect(sanitizeBackupLabel('a'.repeat(100))).toHaveLength(LABEL_MAX)
  })
  it('中文与下划线保留', () => {
    expect(sanitizeBackupLabel('生产_环境')).toBe('生产_环境')
  })
})

describe('exportFileName', () => {
  it('按 YYYYMMDD 拼文件名', () => {
    expect(exportFileName('prod', new Date(2026, 0, 2))).toBe('t-nexus-backup-prod-20260102.zip')
  })
  it('月份日期补零', () => {
    expect(exportFileName('prod', new Date(2026, 10, 9))).toBe('t-nexus-backup-prod-20261109.zip')
  })
  it('标识为空时用占位', () => {
    expect(exportFileName('', new Date(2026, 0, 2))).toBe('t-nexus-backup-标识-20260102.zip')
  })
  it('先清洗再拼', () => {
    expect(exportFileName(' 办公 本机 ', new Date(2026, 0, 2))).toBe('t-nexus-backup-办公-本机-20260102.zip')
  })
})

describe('lastBackupLabel', () => {
  it('空值给尚未备份', () => {
    expect(lastBackupLabel('')).toBe('尚未备份')
    expect(lastBackupLabel(null)).toBe('尚未备份')
  })
  it('非法时间退化成文件名里的日期段', () => {
    expect(lastBackupLabel('t-nexus-auto-20260102.zip')).toBe('20260102')
  })
  it('合法时间给本地化时间', () => {
    expect(lastBackupLabel('2026-01-02T03:04:05Z')).not.toBe('尚未备份')
  })
})

describe('formatSize', () => {
  it('按段换算', () => {
    expect(formatSize(512)).toBe('512 B')
    expect(formatSize(2048)).toBe('2.0 KB')
    expect(formatSize(3 * 1024 * 1024)).toBe('3.0 MB')
  })
  it('非法值按 0', () => {
    expect(formatSize(null)).toBe('0 B')
    expect(formatSize('abc')).toBe('0 B')
  })
})

describe('locationLabel / s3OptionLabel', () => {
  it('位置文案', () => {
    expect(locationLabel('s3')).toBe('对象存储')
    expect(locationLabel('local')).toBe('本机')
    expect(locationLabel('')).toBe('本机')
  })
  it('下拉项带 bucket', () => {
    expect(s3OptionLabel({ alias: 'a', bucket: 'b' })).toBe('a · b')
  })
  it('下拉项无 bucket 只给别名', () => {
    expect(s3OptionLabel({ alias: 'a' })).toBe('a')
  })
  it('空项给空串', () => {
    expect(s3OptionLabel(null)).toBe('')
  })
})

describe('autoBackupGuard', () => {
  it('未开自动备份永远放行', () => {
    expect(autoBackupGuard({ autoBackupEnabled: false, backupLabel: '' })).toEqual({ ok: true, message: '' })
  })
  it('开了但没标识被拦', () => {
    const r = autoBackupGuard({ autoBackupEnabled: true, backupLabel: '  ' })
    expect(r.ok).toBe(false)
    expect(r.message).toContain('标识')
  })
  it('开了且有标识放行', () => {
    expect(autoBackupGuard({ autoBackupEnabled: true, backupLabel: 'prod' }).ok).toBe(true)
  })
})

describe('buildBackupPayload', () => {
  it('保留后端其它字段', () => {
    expect(buildBackupPayload({ enabled: true, extra: 1 }, {}).extra).toBe(1)
  })
  it('标识先清洗', () => {
    expect(buildBackupPayload({}, { backupLabel: ' prod:01 ' }).backupLabel).toBe('prod-01')
  })
  it('目标非法回落本机', () => {
    expect(buildBackupPayload({}, { autoBackupTarget: 'ftp' }).autoBackupTarget).toBe('local')
  })
  it('数值字段非法归零', () => {
    const p = buildBackupPayload({}, { backupRemindDays: 'abc', autoBackupIntervalDays: -3 })
    expect(p.backupRemindDays).toBe(0)
    expect(p.autoBackupIntervalDays).toBe(0)
  })
  it('布尔字段强制布尔', () => {
    const p = buildBackupPayload({}, { autoBackupEnabled: 1, autoBackupIncludeAudit: 0 })
    expect(p.autoBackupEnabled).toBe(true)
    expect(p.autoBackupIncludeAudit).toBe(false)
  })
})

describe('formFromBackupSettings', () => {
  it('空设置时数值归零、开关回落关闭（与后端缺省一致）', () => {
    const f = formFromBackupSettings(null)
    expect(f.backupLabel).toBe('')
    expect(f.backupRemindDays).toBe(0)
    expect(f.autoBackupIntervalDays).toBe(0)
    expect(f.autoBackupKeep).toBe(0)
    expect(f.autoBackupEnabled).toBe(false)
    expect(f.autoBackupTarget).toBe('local')
  })
  it('回填并纠正目标值', () => {
    const f = formFromBackupSettings({ backupLabel: 'x', autoBackupTarget: 'weird', autoBackupKeep: 3 })
    expect(f.backupLabel).toBe('x')
    expect(f.autoBackupTarget).toBe('local')
    expect(f.autoBackupKeep).toBe(3)
  })
  it('数值缺失归零', () => {
    expect(formFromBackupSettings({}).backupRemindDays).toBe(0)
  })
  it('每次返回独立对象', () => {
    const a = formFromBackupSettings({})
    a.backupLabel = 'x'
    expect(formFromBackupSettings({}).backupLabel).toBe('')
  })
})
