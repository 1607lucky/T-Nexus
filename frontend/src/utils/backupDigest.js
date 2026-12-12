// 备份页的纯逻辑：标识清洗、文件名预览、大小/时间/位置文案、设置载荷。
// 标识会被拼进文件名，清洗规则（去非法字符、折叠空白、掐头去尾）必须与后端一致，
// 因此单独一份并逐条单测，而不是埋在 computed 里。

/** 标识最大长度（与后端 backupLabel 限制一致） */
export const LABEL_MAX = 64

/** 表单初值 */
export function blankBackupForm() {
  return {
    backupRemindDays: 14,
    backupLabel: '',
    autoBackupEnabled: false,
    autoBackupTarget: 'local',
    autoBackupDir: '',
    autoBackupS3Alias: '',
    autoBackupS3Prefix: '',
    autoBackupIntervalDays: 7,
    autoBackupIncludeAudit: false,
    autoBackupKeep: 10,
  }
}

/**
 * 清洗备份标识：非法文件名字符换 -，空白折叠成 -，去掉首尾的连接符与点。
 * @param {string} raw 原始输入
 * @returns {string} 清洗后的标识（可能为空）
 */
export function sanitizeBackupLabel(raw) {
  const s = String(raw || '').trim()
  if (!s) return ''
  return s
    .replace(/[\\/:*?"<>|]+/g, '-')
    .replace(/\s+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^[-._]+|[-._]+$/g, '')
    .slice(0, LABEL_MAX)
}

/**
 * 导出文件名预览：t-nexus-backup-<标识>-YYYYMMDD.zip
 * @param {string} label 标识（未清洗也可）
 * @param {Date} [now] 当前时间，测试注入
 * @returns {string}
 */
export function exportFileName(label, now = new Date()) {
  const safe = sanitizeBackupLabel(label) || '标识'
  const y = now.getFullYear()
  const m = String(now.getMonth() + 1).padStart(2, '0')
  const d = String(now.getDate()).padStart(2, '0')
  return `t-nexus-backup-${safe}-${y}${m}${d}.zip`
}

/**
 * 时间文案：空给「尚未备份」，非法时间退化成文件名里取日期。
 * @param {string} iso 时间
 * @returns {string}
 */
export function lastBackupLabel(iso) {
  if (!iso) return '尚未备份'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return String(iso).replace(/^t-nexus-auto-|\.zip$/gi, '') || iso
  return d.toLocaleString()
}

/**
 * 字节转可读大小
 * @param {number} n 字节数
 * @returns {string}
 */
export function formatSize(n) {
  const v = Number(n) || 0
  if (v < 1024) return `${v} B`
  if (v < 1024 * 1024) return `${(v / 1024).toFixed(1)} KB`
  return `${(v / (1024 * 1024)).toFixed(1)} MB`
}

/**
 * 备份位置文案
 * @param {string} loc 位置标识
 * @returns {string}
 */
export function locationLabel(loc) {
  return loc === 's3' ? '对象存储' : '本机'
}

/**
 * 存储下拉项文案：别名 · bucket
 * @param {{alias?: string, bucket?: string}} it 存储项
 * @returns {string}
 */
export function s3OptionLabel(it) {
  if (!it) return ''
  return `${it.alias || ''}${it.bucket ? ` · ${it.bucket}` : ''}`
}

/**
 * 自动备份的三个前置条件是否满足；返回需要回滚时的提示。
 * 只要开了自动备份却没有标识，就不许保存（后端会拒绝，前端先拦）。
 * @param {object} form 表单
 * @returns {{ok: boolean, message: string}}
 */
export function autoBackupGuard(form) {
  if (!form?.autoBackupEnabled) return { ok: true, message: '' }
  if (sanitizeBackupLabel(form.backupLabel)) return { ok: true, message: '' }
  return { ok: false, message: '启用自动备份前请先填写标识' }
}

/**
 * 拼装保存载荷：先展开后端现值保住本页没有编辑器的字段，再覆盖本页字段。
 * 数值字段统一走非负数兜底：输入框下限是 0，负值只可能来自脏数据，按 0（关闭/不限）处理。
 * @param {object} current 后端当前设置
 * @param {object} form 表单
 * @returns {object}
 */
export function buildBackupPayload(current, form) {
  const f = form || {}
  const num = (v) => {
    const n = Number(v)
    return Number.isFinite(n) && n > 0 ? n : 0
  }
  return {
    ...(current || {}),
    backupRemindDays: num(f.backupRemindDays),
    backupLabel: sanitizeBackupLabel(f.backupLabel),
    autoBackupEnabled: !!f.autoBackupEnabled,
    autoBackupTarget: f.autoBackupTarget === 's3' ? 's3' : 'local',
    autoBackupDir: f.autoBackupDir || '',
    autoBackupS3Alias: f.autoBackupS3Alias || '',
    autoBackupS3Prefix: f.autoBackupS3Prefix || '',
    autoBackupIntervalDays: num(f.autoBackupIntervalDays),
    autoBackupIncludeAudit: !!f.autoBackupIncludeAudit,
    autoBackupKeep: num(f.autoBackupKeep),
  }
}

/**
 * 后端设置 → 表单初值。数值字段按后端语义原样透传（0 表示关闭/不限），
 * 缺失时归零，与后端默认一致。
 * @param {object} settings MCP 设置
 * @returns {object}
 */
export function formFromBackupSettings(settings) {
  const s = settings || {}
  return {
    ...blankBackupForm(),
    backupRemindDays: Number(s.backupRemindDays) || 0,
    backupLabel: s.backupLabel || '',
    autoBackupEnabled: !!s.autoBackupEnabled,
    autoBackupTarget: s.autoBackupTarget === 's3' ? 's3' : 'local',
    autoBackupDir: s.autoBackupDir || '',
    autoBackupS3Alias: s.autoBackupS3Alias || '',
    autoBackupS3Prefix: s.autoBackupS3Prefix || '',
    autoBackupIntervalDays: Number(s.autoBackupIntervalDays) || 0,
    autoBackupIncludeAudit: !!s.autoBackupIncludeAudit,
    autoBackupKeep: Number(s.autoBackupKeep) || 0,
  }
}
