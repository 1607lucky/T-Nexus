/**
 * 服务器、数据库、Vault 列表的纯过滤与占位符构造工具。
 */

/**
 * 过滤服务器列表
 * @param {Array<object>} list 服务器列表
 * @param {{query?: string, policy?: string}} opts 筛选条件
 * @returns {Array<object>}
 */
export function filterServers(list, { query = '', policy = '' } = {}) {
  const q = String(query || '').trim().toLowerCase()
  const pol = String(policy || '').trim()
  return (list || []).filter((s) => {
    if (pol && (s.aiPolicy || 'disabled') !== pol) return false
    if (!q) return true
    const hay = `${s.alias || ''} ${s.host || ''} ${s.user || ''} ${s.os || ''} ${s.jumpHost || ''}`.toLowerCase()
    return hay.includes(q)
  })
}

/**
 * 过滤数据库列表
 * @param {Array<object>} list 数据库列表
 * @param {{query?: string, engine?: string, policy?: string}} opts 筛选条件
 * @returns {Array<object>}
 */
export function filterDatabases(list, { query = '', engine = '', policy = '' } = {}) {
  const q = String(query || '').trim().toLowerCase()
  const eng = String(engine || '').trim()
  const pol = String(policy || '').trim()
  return (list || []).filter((d) => {
    if (eng && (d.engine || '') !== eng) return false
    if (pol && (d.aiPolicy || 'disabled') !== pol) return false
    if (!q) return true
    const hay = `${d.alias || ''} ${d.host || ''} ${d.database || ''} ${d.user || ''} ${d.sshTunnel || ''}`.toLowerCase()
    return hay.includes(q)
  })
}

/**
 * 过滤 Vault 服务凭据列表
 * @param {Array<object>} list 凭据列表
 * @param {{query?: string, server?: string}} opts 筛选条件
 * @returns {Array<object>}
 */
export function filterVaultItems(list, { query = '', server = '' } = {}) {
  const q = String(query || '').trim().toLowerCase()
  const srv = String(server || '').trim()
  return (list || []).filter((it) => {
    if (srv === '__shared__' && it.serverAlias) return false
    if (srv && srv !== '__shared__' && it.serverAlias !== srv) return false
    if (!q) return true
    const fields = Array.isArray(it.secretFields) ? it.secretFields.join(' ') : ''
    const hay = `${it.id || ''} ${it.label || ''} ${it.kind || ''} ${it.serverAlias || ''} ${it.notes || ''} ${fields}`.toLowerCase()
    return hay.includes(q)
  })
}

/**
 * 构造 Vault 占位符（单字段用 {{vault:id}}，多字段带首字段名）
 * @param {{id?: string, secretFields?: Array<string>}} row 凭据行
 * @returns {string}
 */
export function vaultPlaceholder(row) {
  const id = String(row?.id || '').trim()
  if (!id) return ''
  const fields = Array.isArray(row?.secretFields) ? row.secretFields.filter(Boolean) : []
  if (fields.length > 1) return `{{vault:${id}.${fields[0]}}}`
  return `{{vault:${id}}}`
}
