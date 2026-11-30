/**
 * 审批预览：SQL / Shell 格式化换行 + 关键字高亮（无第三方依赖）
 */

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

function escapeHtml(s) {
  return String(s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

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

const SHELL_KEYWORDS = new Set([
  'if', 'then', 'else', 'elif', 'fi', 'for', 'while', 'until', 'do', 'done',
  'case', 'esac', 'in', 'function', 'select', 'time', 'coproc',
  'export', 'local', 'readonly', 'declare', 'typeset', 'unset',
  'return', 'exit', 'break', 'continue', 'shift',
  'set', 'unset', 'eval', 'exec', 'source', 'alias', 'unalias',
  'cd', 'pwd', 'pushd', 'popd', 'true', 'false', 'test',
  'echo', 'printf', 'read', 'wait', 'trap', 'kill', 'jobs', 'fg', 'bg',
  'bash', 'sh', 'zsh', 'dash', 'sudo', 'env', 'command', 'builtin', 'type',
  'awk', 'sed', 'grep', 'find', 'xargs', 'curl', 'wget', 'ssh', 'scp',
  'systemctl', 'docker', 'kubectl', 'npm', 'yarn', 'pnpm', 'python', 'python3',
  'node', 'go', 'make', 'git', 'tar', 'gzip', 'chmod', 'chown', 'mkdir',
  'rm', 'cp', 'mv', 'ln', 'ls', 'cat', 'head', 'tail', 'tee', 'df', 'du',
  'free', 'ss', 'ps', 'top', 'htop', 'journalctl', 'nginx', 'redis-cli',
])

export function isShellTool(tool) {
  if (typeof tool !== 'string' || !tool) return false
  if (tool.startsWith('db_')) return false
  return /^(ssh_|sftp_|demo_|install_|run_|deploy_|web_|tail_|port_|disk_|system_|service_|write_|save_|delete_|cert_|list_|get_|evaluate_)/.test(tool)
    || tool === 'nexus_ping'
}

/**
 * 粗粒度 shell 格式化：在 ; / && / || / | 处分行（引号内不拆），保留已有多行。
 * bash/sh -c/-lc 包裹的长脚本会拆开内层再排版（复制结果仍是合法多行单引号脚本）。
 */
export function formatShell(input) {
  const raw = String(input || '').trim()
  if (!raw) return ''

  const lines = raw.split(/\r?\n/)
  if (lines.length >= 2) {
    return lines.map((l) => l.replace(/[ \t]+$/g, '')).join('\n').trim()
  }

  const unwrapped = unwrapShellRunner(raw)
  if (unwrapped) {
    const inner = breakShellOperators(unwrapped.body)
    const indented = indentShellLines(inner)
    return `${unwrapped.runner} ${unwrapped.quote}\n${indented}\n${unwrapped.quote}`
  }

  return breakShellOperators(raw)
}

function indentShellLines(src) {
  return String(src || '')
    .split('\n')
    .map((l) => (l.trim() ? '  ' + l : l))
    .join('\n')
}

/** 识别 bash/sh -c/-lc 包裹的脚本，拆出内层便于分行 */
function unwrapShellRunner(src) {
  const m = src.match(/^((?:sudo\s+)?(?:ba)?sh\s+-(?:l)?c)\s+(['"])([\s\S]*)\2\s*$/i)
  if (!m) return null
  const body = m[3]
  if (!body || body.length < 24) return null
  if (!/[;&|]/.test(body)) return null
  return { runner: m[1], quote: m[2], body }
}

function breakShellOperators(src) {
  let out = ''
  let i = 0
  const n = src.length
  let inSingle = false
  let inDouble = false
  let inBacktick = false
  let escape = false
  let depth = 0

  const endOpLine = (op) => {
    out = out.replace(/[ \t]+$/, '')
    out += ` ${op}\n  `
  }

  while (i < n) {
    const c = src[i]
    const next = src[i + 1] || ''

    if (escape) {
      out += c
      escape = false
      i++
      continue
    }
    if ((inDouble || inBacktick) && c === '\\') {
      out += c
      escape = true
      i++
      continue
    }

    if (inSingle) {
      out += c
      if (c === "'") inSingle = false
      i++
      continue
    }
    if (inDouble) {
      out += c
      if (c === '"') inDouble = false
      i++
      continue
    }
    if (inBacktick) {
      out += c
      if (c === '`') inBacktick = false
      i++
      continue
    }

    if (c === "'") {
      inSingle = true
      out += c
      i++
      continue
    }
    if (c === '"') {
      inDouble = true
      out += c
      i++
      continue
    }
    if (c === '`') {
      inBacktick = true
      out += c
      i++
      continue
    }
    if (c === '(' || c === '{' || c === '[') {
      depth++
      out += c
      i++
      continue
    }
    if (c === ')' || c === '}' || c === ']') {
      depth = Math.max(0, depth - 1)
      out += c
      i++
      continue
    }

    if (depth === 0) {
      if (c === '&' && next === '&') {
        endOpLine('&&')
        i += 2
        while (i < n && (src[i] === ' ' || src[i] === '\t')) i++
        continue
      }
      if (c === '|' && next === '|') {
        endOpLine('||')
        i += 2
        while (i < n && (src[i] === ' ' || src[i] === '\t')) i++
        continue
      }
      if (c === '|' && next !== '|') {
        endOpLine('|')
        i++
        while (i < n && (src[i] === ' ' || src[i] === '\t')) i++
        continue
      }
      if (c === ';') {
        out = out.replace(/[ \t]+$/, '')
        out += '\n'
        i++
        while (i < n && (src[i] === ' ' || src[i] === '\t')) i++
        continue
      }
    }

    if (c === ' ' || c === '\t') {
      if (!out.length || /\s$/.test(out)) {
        i++
        continue
      }
      out += ' '
      i++
      continue
    }

    out += c
    i++
  }

  return out
    .replace(/[ \t]+\n/g, '\n')
    .replace(/\n{3,}/g, '\n\n')
    .replace(/\n {2}\n/g, '\n')
    .trim()
}

/**
 * Shell 高亮（已转义 HTML）
 */
export function highlightShell(formatted) {
  const src = String(formatted || '')
  if (!src) return ''

  let html = ''
  let i = 0
  const n = src.length
  let inSingle = false
  let inDouble = false
  let inBacktick = false
  let inLineComment = false
  let escape = false
  let atLineStart = true
  let expectCmd = true

  const emit = (cls, text) => {
    html += `<span class="${cls}">${escapeHtml(text)}</span>`
  }

  while (i < n) {
    const c = src[i]
    const next = src[i + 1] || ''

    if (inLineComment) {
      let j = i
      while (j < n && src[j] !== '\n') j++
      emit('sh-comment', src.slice(i, j))
      i = j
      inLineComment = false
      continue
    }

    if (escape) {
      html += escapeHtml(c)
      escape = false
      i++
      continue
    }

    if (inSingle) {
      let j = i + 1
      while (j < n && src[j] !== "'") j++
      if (j < n) j++
      emit('sh-string', src.slice(i, j))
      i = j
      inSingle = false
      continue
    }
    if (inDouble) {
      let j = i + 1
      while (j < n) {
        if (src[j] === '\\' && j + 1 < n) {
          j += 2
          continue
        }
        if (src[j] === '"') {
          j++
          break
        }
        j++
      }
      emit('sh-string', src.slice(i, j))
      i = j
      inDouble = false
      continue
    }
    if (inBacktick) {
      let j = i + 1
      while (j < n && src[j] !== '`') j++
      if (j < n) j++
      emit('sh-string', src.slice(i, j))
      i = j
      inBacktick = false
      continue
    }

    if (c === '\\') {
      html += escapeHtml(c)
      escape = true
      i++
      continue
    }
    if (c === '#') {
      const prev = i === 0 ? '\n' : src[i - 1]
      if (prev === '\n' || prev === ' ' || prev === '\t' || prev === ';' || prev === '|') {
        inLineComment = true
        continue
      }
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

    if (c === '\n') {
      html += '\n'
      atLineStart = true
      expectCmd = true
      i++
      continue
    }

    if (c === ' ' || c === '\t') {
      html += c
      i++
      continue
    }

    atLineStart = false

    if ((c === '&' && next === '&') || (c === '|' && next === '|')) {
      emit('sh-op', src.slice(i, i + 2))
      expectCmd = true
      i += 2
      continue
    }
    if (c === '|' || c === ';' || c === '&') {
      emit('sh-op', c)
      expectCmd = true
      i++
      continue
    }
    if (c === '>' || c === '<') {
      let j = i
      while (j < n && /[<>&]/.test(src[j])) j++
      emit('sh-op', src.slice(i, j))
      i = j
      continue
    }

    if (c === '$') {
      let j = i + 1
      if (src[j] === '{') {
        while (j < n && src[j] !== '}') j++
        if (j < n) j++
      } else if (src[j] === '(') {
        let d = 1
        j++
        while (j < n && d > 0) {
          if (src[j] === '(') d++
          else if (src[j] === ')') d--
          j++
        }
      } else {
        while (j < n && /[A-Za-z0-9_@*#?$!]/.test(src[j])) j++
      }
      emit('sh-var', src.slice(i, Math.max(j, i + 1)))
      i = Math.max(j, i + 1)
      continue
    }

    if (c === '-' && /[A-Za-z0-9]/.test(next)) {
      let j = i + 1
      while (j < n && /[A-Za-z0-9_=-]/.test(src[j])) j++
      emit('sh-flag', src.slice(i, j))
      i = j
      continue
    }

    if (/[A-Za-z_./]/.test(c)) {
      let j = i
      while (j < n && /[A-Za-z0-9_./:@%+-]/.test(src[j])) j++
      const word = src.slice(i, j)
      const base = word.split('/').pop() || word
      if (expectCmd && SHELL_KEYWORDS.has(base)) {
        emit('sh-kw', word)
      } else if (SHELL_KEYWORDS.has(base) && (base === 'then' || base === 'do' || base === 'else' || base === 'elif' || base === 'fi' || base === 'done' || base === 'esac' || base === 'in')) {
        emit('sh-kw', word)
      } else {
        html += escapeHtml(word)
      }
      expectCmd = false
      i = j
      continue
    }

    if (/[0-9]/.test(c)) {
      let j = i
      while (j < n && /[0-9.]/.test(src[j])) j++
      emit('sh-number', src.slice(i, j))
      i = j
      continue
    }

    html += escapeHtml(c)
    i++
  }

  return html
}

/**
 * 审批预览：DB SQL / Shell 命令 → 格式化+高亮；其它纯文本转义
 */
export function prepareApprovalPreview(tool, text) {
  const raw = String(text || '')
  if (!raw.trim()) {
    return { kind: 'empty', html: '', plain: '' }
  }
  if (isDBTool(tool) && looksLikeSQL(raw)) {
    const plain = formatSQL(raw)
    return { kind: 'sql', html: highlightSQL(plain), plain }
  }
  if (!isDBTool(tool)) {
    // 外层 bash/sh -c 拆开后：引号仅作边界，内层按 shell 高亮便于审阅
    const oneLine = raw.includes('\n') ? '' : raw
    const srcUnwrap = oneLine ? unwrapShellRunner(oneLine) : null
    if (srcUnwrap) {
      const inner = breakShellOperators(srcUnwrap.body)
      const indented = indentShellLines(inner)
      const plain = `${srcUnwrap.runner} ${srcUnwrap.quote}\n${indented}\n${srcUnwrap.quote}`
      const html = `${highlightShell(srcUnwrap.runner)} <span class="sh-string">${escapeHtml(srcUnwrap.quote)}</span>\n${highlightShell(indented)}\n<span class="sh-string">${escapeHtml(srcUnwrap.quote)}</span>`
      return { kind: 'shell', html, plain }
    }
    const plain = formatShell(raw)
    return { kind: 'shell', html: highlightShell(plain), plain }
  }
  return { kind: 'text', html: escapeHtml(raw), plain: raw }
}
