// Shell 侧的预览：命令格式化（在 ; && || | 处折断）、外层 bash -c 拆包、词法高亮。
//
// 折断必须感知引号与括号：引号内的 ; 不是分隔符，函数体里的 { } 也不是。
// 这些边界都在 breakShellOperators 一处处理，格式化与拆包共用。

import { escapeHtml } from './escape'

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

export function indentShellLines(src) {
  return String(src || '')
    .split('\n')
    .map((l) => (l.trim() ? '  ' + l : l))
    .join('\n')
}

/** 识别 bash/sh -c/-lc 包裹的脚本，拆出内层便于分行 */
export function unwrapShellRunner(src) {
  const m = src.match(/^((?:sudo\s+)?(?:ba)?sh\s+-(?:l)?c)\s+(['"])([\s\S]*)\2\s*$/i)
  if (!m) return null
  const body = m[3]
  if (!body || body.length < 24) return null
  if (!/[;&|]/.test(body)) return null
  return { runner: m[1], quote: m[2], body }
}

export function breakShellOperators(src) {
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
      expectCmd = true
      i++
      continue
    }

    if (c === ' ' || c === '\t') {
      html += c
      i++
      continue
    }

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
