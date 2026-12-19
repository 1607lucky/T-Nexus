// 服务器页的纯数据转换与校验：表单 ↔ 后端载荷、白名单文本 ↔ 数组、
// 危险正则批量合并与错误摘要。抽出来是因为这些都是「看着简单但易错」的
// 映射规则（空行、首尾空白、已存在去重），要有单测兜底而不是靠手点。

/** AI 策略预设。value 直接就是后端字段值。 */
export const POLICY_OPTIONS = [
  { value: 'disabled', label: 'disabled · 不对 AI 开放' },
  { value: 'readonly', label: 'readonly · 只读 auto，改动拒绝' },
  { value: 'approval', label: 'approval · 非元工具一律审批' },
  { value: 'allowlist', label: 'allowlist · 只读白名单 auto，改动一律审批' },
  { value: 'trusted', label: 'trusted · 只读 auto，改动一律审批' },
]

const POLICY_SHORT = {
  disabled: '禁止',
  readonly: '只读',
  approval: '审批',
  allowlist: '白名单',
  trusted: '信任',
}

/**
 * 表格里的策略短标签
 * @param {string} value 策略值
 * @returns {string}
 */
export function policyShort(value) {
  return POLICY_SHORT[value] || value || '禁止'
}

/**
 * 字符串数组转多行文本
 * @param {Array<string>|null|undefined} list 白名单
 * @returns {string}
 */
export function allowlistToText(list) {
  return Array.isArray(list) ? list.filter(Boolean).join('\n') : ''
}

/**
 * 多行文本转去空数组
 * @param {string|null|undefined} text 多行文本
 * @returns {Array<string>}
 */
export function textToAllowlist(text) {
  return String(text || '')
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
}

/**
 * 按行切分并去空（出站 host、批量正则共用）
 * @param {string|null|undefined} text 多行文本
 * @returns {Array<string>}
 */
export function splitLines(text) {
  return String(text || '')
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
}

/** 表单初值。新建与「编辑后重置」共用，避免两处字段漂移。 */
export function blankServerForm() {
  return {
    alias: '',
    host: '',
    port: 22,
    user: '',
    password: '',
    keyFile: '',
    keyPassphrase: '',
    aiPolicy: 'approval',
    aiAllowSudo: false,
    aiAllowlistText: '',
    jumpHost: '',
    hasPassword: false,
    hasKeyPassphrase: false,
    proxyMode: 'none',
    proxyType: 'http',
    proxyHost: '',
    proxyPort: 7890,
    proxyUser: '',
    proxyPassword: '',
    proxyHasPassword: false,
  }
}

/**
 * 表单 → 代理载荷
 * @param {object} form 表单
 * @returns {{mode: string, type: string, host: string, port: number, user: string, password: string}}
 */
export function proxyPayload(form) {
  return {
    mode: form.proxyMode === 'manual' ? 'manual' : 'none',
    type: form.proxyType === 'socks' ? 'socks' : 'http',
    host: form.proxyHost || '',
    port: Number(form.proxyPort) || 0,
    user: form.proxyUser || '',
    password: form.proxyPassword || '',
  }
}

/**
 * 表单 → 服务器载荷
 * @param {object} form 表单
 * @param {{editing?: boolean, originalAlias?: string, secretForSave?: Function}} opts 上下文
 *        secretForSave 负责「未改动的掩码值不覆盖已存密码」
 * @returns {object}
 */
export function serverPayload(form, { editing = false, originalAlias = '', secretForSave = (v) => v } = {}) {
  const policy = form.aiPolicy || 'approval'
  return {
    alias: String(form.alias || '').trim(),
    previousAlias: editing ? originalAlias || '' : '',
    host: String(form.host || '').trim(),
    port: form.port || 22,
    user: String(form.user || '').trim(),
    password: secretForSave(form.password),
    keyFile: form.keyFile || '',
    keyPassphrase: secretForSave(form.keyPassphrase),
    aiPolicy: policy,
    aiAllowSudo: !!form.aiAllowSudo,
    aiAllowlist: policy === 'allowlist' ? textToAllowlist(form.aiAllowlistText) : [],
    jumpHost: String(form.jumpHost || '').trim(),
    proxy: proxyPayload({ ...form, proxyPassword: secretForSave(form.proxyPassword) }),
  }
}

/**
 * 保存前校验：必填项与代理必填项。返回空串表示通过。
 * @param {object} form 表单
 * @returns {string} 用户可读的错误文案
 */
export function validateServerForm(form) {
  if (!String(form.alias || '').trim() || !String(form.host || '').trim() || !String(form.user || '').trim()) {
    return '请填写别名、主机与用户'
  }
  return validateProxyForm(form)
}

/**
 * 代理子表单校验（仅手动代理时生效）
 * @param {object} form 表单
 * @returns {string}
 */
export function validateProxyForm(form) {
  if (form.proxyMode !== 'manual') return ''
  if (!String(form.proxyHost || '').trim() || !Number(form.proxyPort)) return '请填写代理主机与端口'
  return ''
}

/**
 * 合并一批危险正则到现有列表：已存在的跳过，返回新列表与新增条数。
 * @param {Array<string>} existing 现有规则
 * @param {Array<string>} incoming 待加入规则
 * @returns {{next: Array<string>, added: number}}
 */
export function mergePatterns(existing, incoming) {
  const next = [...(existing || [])]
  let added = 0
  for (const p of incoming || []) {
    if (!next.includes(p)) {
      next.push(p)
      added++
    }
  }
  return { next, added }
}

/**
 * 批量校验失败时的错误摘要（最多列 5 条，避免弹窗撑爆）。
 * @param {Array<{ok?: boolean, pattern?: string, error?: string}>} results 逐条校验结果
 * @returns {string} 无失败时返回空串
 */
export function batchErrorText(results) {
  const bad = (results || []).filter((r) => !r?.ok)
  if (!bad.length) return ''
  const detail = bad
    .slice(0, 5)
    .map((r) => `${r.pattern || '(空)'} → ${r.error}`)
    .join('\n')
  return `有 ${bad.length} 条正则无效，整批未添加：\n${detail}`
}

/**
 * 编辑单条正则时的重复检查（排除自身）
 * @param {Array<string>} list 现有规则
 * @param {string} pattern 新值
 * @param {number} index 被编辑项下标
 * @returns {boolean} 是否与其它项重复
 */
export function isDuplicatePattern(list, pattern, index) {
  return (list || []).some((x, i) => i !== index && x === pattern)
}
