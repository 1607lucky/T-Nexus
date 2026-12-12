// SQL 侧的预览：像不像 SQL、粗粒度换行、关键字高亮。
//
// 判断（looksLikeSQL / isDBTool）与排版（formatSQL）分开：前者决定「要不要当 SQL 看」，
// 后者可以单独拿一段 SQL 验证换行结果。高亮只做词法扫描，不解析语法。

import { escapeHtml } from './escape'

const SQL_CLAUSE = [
  'UNION ALL', 'UNION', 'INTERSECT', 'EXCEPT',
  'LEFT OUTER JOIN', 'RIGHT OUTER JOIN', 'FULL OUTER JOIN',
  'LEFT JOIN', 'RIGHT JOIN', 'INNER JOIN', 'CROSS JOIN', 'FULL JOIN', 'JOIN',
  'GROUP BY', 'ORDER BY', 'PARTITION BY',
  'INSERT INTO', 'DELETE FROM', 'UPDATE',
  'SELECT DISTINCT', 'SELECT',
  'FROM', 'WHERE', 'HAVING', 'LIMIT', 'OFFSET', 'VALUES', 'SET',
  'WITH', 'RETURNING', 'ON CONFLICT', 'USING',
  'AND', 'OR',
]

const SQL_KEYWORDS = new Set([
  'SELECT', 'FROM', 'WHERE', 'AND', 'OR', 'NOT', 'IN', 'IS', 'NULL', 'AS', 'ON',
  'JOIN', 'LEFT', 'RIGHT', 'INNER', 'OUTER', 'FULL', 'CROSS', 'USING',
  'GROUP', 'BY', 'ORDER', 'HAVING', 'LIMIT', 'OFFSET', 'ASC', 'DESC',
  'INSERT', 'INTO', 'VALUES', 'UPDATE', 'SET', 'DELETE', 'TRUNCATE',
  'CREATE', 'ALTER', 'DROP', 'TABLE', 'INDEX', 'VIEW', 'SCHEMA', 'DATABASE',
  'WITH', 'RECURSIVE', 'UNION', 'ALL', 'INTERSECT', 'EXCEPT', 'DISTINCT',
  'CASE', 'WHEN', 'THEN', 'ELSE', 'END', 'EXISTS', 'BETWEEN', 'LIKE', 'ILIKE',
  'RETURNING', 'CONFLICT', 'DO', 'NOTHING', 'PRIMARY', 'KEY', 'FOREIGN',
  'REFERENCES', 'CONSTRAINT', 'DEFAULT', 'CHECK', 'UNIQUE', 'CASCADE',
  'REPLACE', 'IGNORE', 'EXPLAIN', 'ANALYZE', 'SHOW', 'DESCRIBE', 'DESC',
  'PRAGMA', 'BEGIN', 'COMMIT', 'ROLLBACK', 'TRANSACTION', 'IF', 'TRUE', 'FALSE',
  'COUNT', 'SUM', 'AVG', 'MIN', 'MAX', 'CAST', 'COALESCE', 'NULLIF',
])

const SQL_LEAD = new Set([
  'SELECT', 'INSERT', 'UPDATE', 'DELETE', 'WITH', 'CREATE', 'ALTER', 'DROP',
  'TRUNCATE', 'REPLACE', 'MERGE', 'CALL', 'EXPLAIN', 'SHOW', 'DESCRIBE', 'DESC',
  'PRAGMA', 'BEGIN', 'COMMIT', 'ROLLBACK',
])

function leadingWord(s) {
  const m = String(s || '').trim().match(/^([A-Za-z_][\w$]*)/)
  return m ? m[1].toUpperCase() : ''
}

/** 是否像 SQL（相对 Redis 命令） */
export function looksLikeSQL(text) {
  const w = leadingWord(text)
  if (!w) return false
  if (SQL_LEAD.has(w)) return true
  // 常见多词前缀
  const head = String(text || '').trim().slice(0, 32).toUpperCase()
  return /^(WITH\s|SELECT\s|INSERT\s|UPDATE\s|DELETE\s|CREATE\s|ALTER\s|DROP\s|EXPLAIN\s)/.test(head)
}

export function isDBTool(tool) {
  return typeof tool === 'string' && tool.startsWith('db_')
}

/**
 * 粗粒度格式化：在主要子句前换行并缩进，保留字符串字面量。
 */
export function formatSQL(input) {
  const raw = String(input || '').trim()
  if (!raw) return ''

  // 已有多行：保留换行结构，仅压缩行尾空白
  const lines = raw.split(/\r?\n/).filter((l, idx, arr) => !(l.trim() === '' && idx > 0 && arr[idx - 1].trim() === ''))
  if (lines.length >= 2) {
    return lines.map((l) => l.replace(/[ \t]+$/g, '')).join('\n').trim()
  }

  let out = ''
  let i = 0
  const n = raw.length
  let inSingle = false
  let inDouble = false
  let inBacktick = false
  let inLineComment = false
  let inBlockComment = false

  const push = (ch) => { out += ch }

  while (i < n) {
    const c = raw[i]
    const next = raw[i + 1] || ''

    if (inLineComment) {
      push(c)
      if (c === '\n') inLineComment = false
      i++
      continue
    }
    if (inBlockComment) {
      push(c)
      if (c === '*' && next === '/') {
        push(next)
        i += 2
        inBlockComment = false
        continue
      }
      i++
      continue
    }
    if (inSingle) {
      push(c)
      if (c === "'" && next === "'") {
        push(next)
        i += 2
        continue
      }
      if (c === "'") inSingle = false
      i++
      continue
    }
    if (inDouble) {
      push(c)
      if (c === '"') inDouble = false
      i++
      continue
    }
    if (inBacktick) {
      push(c)
      if (c === '`') inBacktick = false
      i++
      continue
    }

    if (c === '-' && next === '-') {
      push(c)
      push(next)
      i += 2
      inLineComment = true
      continue
    }
    if (c === '/' && next === '*') {
      push(c)
      push(next)
      i += 2
      inBlockComment = true
      continue
    }
    if (c === "'") {
      inSingle = true
      push(c)
      i++
      continue
    }
    if (c === '"') {
      inDouble = true
      push(c)
      i++
      continue
    }
    if (c === '`') {
      inBacktick = true
      push(c)
      i++
      continue
    }

    const rest = raw.slice(i)
    let matched = null
    for (const kw of SQL_CLAUSE) {
      const re = new RegExp(`^${kw.replace(/ /g, '\\s+')}(?![\\w$])`, 'i')
      const m = rest.match(re)
      if (m) {
        matched = m[0]
        break
      }
    }
    if (matched) {
      const upper = matched.replace(/\s+/g, ' ').toUpperCase()
      if (out.length) {
        out = out.replace(/[ \t]+$/, '')
        const isJoin = /JOIN$/.test(upper) || upper === 'JOIN'
        const pad = (upper === 'AND' || upper === 'OR' || isJoin) ? '  ' : ''
        if (!/\n$/.test(out)) push('\n' + pad)
      }
      push(upper)
      i += matched.length
      if (i < n && !/\s/.test(raw[i]) && raw[i] !== '(' && raw[i] !== ',') {
        push(' ')
      }
      continue
    }

    if (c === ',') {
      push(',')
      i++
      while (i < n && (raw[i] === ' ' || raw[i] === '\t')) i++
      if (i < n && raw[i] !== '\n') push('\n  ')
      continue
    }

    if (c === ' ' || c === '\t') {
      if (!out.length || /\s$/.test(out)) {
        i++
        continue
      }
      push(' ')
      i++
      continue
    }

    push(c)
    i++
  }

  return out
    .replace(/[ \t]+\n/g, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim()
}

/**
 * 将已格式化的 SQL 转为带高亮的 HTML（已转义）
 */
export function highlightSQL(formatted) {
  const src = String(formatted || '')
  if (!src) return ''

  let html = ''
  let i = 0
  const n = src.length
  let inSingle = false
  let inDouble = false
  let inBacktick = false
  let inLineComment = false
  let inBlockComment = false

  const emit = (cls, text) => {
    html += `<span class="${cls}">${escapeHtml(text)}</span>`
  }

  while (i < n) {
    const c = src[i]
    const next = src[i + 1] || ''

    if (inLineComment) {
      let j = i
      while (j < n && src[j] !== '\n') j++
      emit('sql-comment', src.slice(i, j))
      i = j
      inLineComment = false
      continue
    }
    if (inBlockComment) {
      let j = i
      while (j < n - 1 && !(src[j] === '*' && src[j + 1] === '/')) j++
      if (j < n - 1) j += 2
      else j = n
      emit('sql-comment', src.slice(i, j))
      i = j
      inBlockComment = false
      continue
    }
    if (inSingle) {
      let j = i + 1
      while (j < n) {
        if (src[j] === "'" && src[j + 1] === "'") {
          j += 2
          continue
        }
        if (src[j] === "'") {
          j++
          break
        }
        j++
      }
      emit('sql-string', src.slice(i, j))
      i = j
      inSingle = false
      continue
    }
    if (inDouble) {
      let j = i + 1
      while (j < n && src[j] !== '"') j++
      if (j < n) j++
      emit('sql-ident', src.slice(i, j))
      i = j
      inDouble = false
      continue
    }
    if (inBacktick) {
      let j = i + 1
      while (j < n && src[j] !== '`') j++
      if (j < n) j++
      emit('sql-ident', src.slice(i, j))
      i = j
      inBacktick = false
      continue
    }

    if (c === '-' && next === '-') {
      inLineComment = true
      continue
    }
    if (c === '/' && next === '*') {
      inBlockComment = true
      continue
    }
    if (c === "'") {
      inSingle = true
      continue
    }
    if (c === '"') {
      inDouble = true
      continue
    }
    if (c === '`') {
      inBacktick = true
      continue
    }

    if (/[0-9]/.test(c)) {
      let j = i
      while (j < n && /[0-9.]/.test(src[j])) j++
      emit('sql-number', src.slice(i, j))
      i = j
      continue
    }

    if (/[A-Za-z_]/.test(c)) {
      let j = i
      while (j < n && /[\w$]/.test(src[j])) j++
      const word = src.slice(i, j)
      if (SQL_KEYWORDS.has(word.toUpperCase())) {
        emit('sql-kw', word.toUpperCase())
      } else {
        html += escapeHtml(word)
      }
      i = j
      continue
    }

    html += escapeHtml(c)
    i++
  }

  return html
}
