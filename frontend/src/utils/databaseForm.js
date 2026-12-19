import { displaySecret, secretForSave } from './secretMask'

export const DB_POLICY_OPTIONS = [
  { value: 'disabled', label: 'disabled · 禁止任何数据库 MCP', hint: '策略关闭：AI 不可操作该库' },
  { value: 'readonly', label: 'readonly · 只读工具自动放行，改动拒绝', hint: '策略层拒绝改动型工具；仍受操作列「权限」勾选约束' },
  { value: 'approval', label: 'approval · 读写均需审批', hint: '非元工具一律进审批；仍受操作列「权限」勾选约束' },
  { value: 'allowlist', label: 'allowlist · 只读白名单 auto，改动一律审批', hint: '只读命中白名单才 auto；INSERT/UPDATE/DELETE 等改动型一律审批' },
  { value: 'trusted', label: 'trusted · 只读 auto，改动一律审批', hint: '只读自动放行；改动型仍须人工审批；仍拦致命语句' },
]

export const DML_PERM_OPTIONS = [
  { value: 'select', label: 'SELECT' },
  { value: 'insert', label: 'INSERT' },
  { value: 'update', label: 'UPDATE' },
  { value: 'delete', label: 'DELETE' },
  { value: 'replace', label: 'REPLACE' },
]

export const DDL_PERM_OPTIONS = [
  { value: 'create', label: 'CREATE' },
  { value: 'alter', label: 'ALTER' },
  { value: 'drop', label: 'DROP' },
  { value: 'truncate', label: 'TRUNCATE' },
  { value: 'rename', label: 'RENAME' },
  { value: 'index', label: 'INDEX' },
  { value: 'grant', label: 'GRANT/REVOKE' },
  { value: 'admin', label: 'ADMIN（CALL/SET/事务）' },
]

export const REDIS_PERM_OPTIONS = [
  { value: 'redis_read', label: '读（GET/SCAN/INFO…）' },
  { value: 'redis_write', label: '写（SET/HSET/LPUSH…）' },
  { value: 'redis_delete', label: '删（DEL/UNLINK/EXPIRE…）' },
  { value: 'redis_admin', label: '管理（CONFIG/FLUSH…，多数仍被黑名单拦截）' },
]

export const DML_VALUES = DML_PERM_OPTIONS.map((p) => p.value)
export const DDL_VALUES = DDL_PERM_OPTIONS.map((p) => p.value)
export const REDIS_VALUES = REDIS_PERM_OPTIONS.map((p) => p.value)
export const SQL_ALL_VALUES = [...DML_VALUES, ...DDL_VALUES]

export function defaultPort(engine) {
  if (engine === 'postgres') return 5432
  if (engine === 'redis') return 6379
  if (engine === 'sqlite') return 0
  return 3306
}

export function policyShort(v) {
  const map = { disabled: '禁止', readonly: '只读', approval: '审批', allowlist: '白名单', trusted: '信任' }
  return map[v] || v || '禁止'
}

export function permsLabel(list) {
  if (!Array.isArray(list) || !list.length) return '无'
  if (list.includes('ddl') && !list.some((x) => DDL_VALUES.includes(x))) {
    return [...list.filter((x) => x !== 'ddl'), 'DDL…'].join(', ')
  }
  return list.join(', ')
}

export function allowlistToText(list) {
  return Array.isArray(list) ? list.filter(Boolean).join('\n') : ''
}

export function textToAllowlist(text) {
  return String(text || '')
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
}

export function expandLegacyPerms(list) {
  const out = []
  const seen = new Set()
  for (const raw of list || []) {
    const p = String(raw).toLowerCase()
    if (p === 'ddl') {
      DDL_VALUES.forEach((v) => {
        if (!seen.has(v)) { seen.add(v); out.push(v) }
      })
      continue
    }
    if (!seen.has(p)) { seen.add(p); out.push(p) }
  }
  return out
}

export function normalizePerms(list, readOnly, engine) {
  if (Array.isArray(list) && list.length) {
    return expandLegacyPerms(list)
  }
  if (readOnly) {
    return engine === 'redis' ? ['redis_read'] : ['select']
  }
  return []
}

export function blankDatabaseForm() {
  return {
    alias: '',
    engine: 'mysql',
    host: '',
    port: 3306,
    user: '',
    password: '',
    database: '',
    sslMode: 'disable',
    sshTunnel: '',
    aiPolicy: 'approval',
    aiAllowlistText: '',
    hasPassword: false,
  }
}

export function databaseFormFromRow(row) {
  return {
    alias: row.alias || '',
    engine: row.engine || 'mysql',
    host: row.host || '',
    port: row.port || defaultPort(row.engine),
    user: row.user || '',
    database: row.database || '',
    sslMode: row.sslMode || 'disable',
    sshTunnel: row.sshTunnel || '',
    aiPolicy: row.aiPolicy || 'approval',
    aiAllowlistText: allowlistToText(row.aiAllowlist),
    hasPassword: !!row.hasPassword,
    password: displaySecret(!!row.hasPassword),
  }
}

export function validateDatabaseForm(form) {
  if (!form.alias?.trim()) return '请填写别名'
  if (form.engine === 'sqlite') {
    if (!form.database?.trim() && !form.host?.trim()) return 'SQLite 请填写文件路径'
    return ''
  }
  if (form.engine === 'redis') {
    if (!form.host?.trim()) return '请填写主机'
    return ''
  }
  if (!form.host?.trim() || !form.user?.trim()) return '请填写别名、主机与用户'
  return ''
}

export function buildDatabasePayload(form, { editing, originalAlias, existingPerms }) {
  const policy = form.aiPolicy || 'approval'
  const alias = form.alias.trim()
  const allowed = form.engine === 'redis' ? new Set(REDIS_VALUES) : new Set(SQL_ALL_VALUES)
  const perms = (editing ? existingPerms : []).filter((p) => allowed.has(p))
  return {
    alias,
    previousAlias: editing ? originalAlias : '',
    engine: form.engine,
    host: form.host.trim(),
    port: form.port || defaultPort(form.engine),
    user: form.user.trim(),
    password: secretForSave(form.password),
    database: form.database?.trim() || '',
    sslMode: form.sslMode || 'disable',
    sshTunnel: form.engine === 'sqlite' ? '' : (form.sshTunnel?.trim() || ''),
    aiPolicy: policy,
    aiAllowlist: policy === 'allowlist' ? textToAllowlist(form.aiAllowlistText) : [],
    aiPermissions: perms,
  }
}
