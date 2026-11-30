/** 远程审核：审批详情预览（SQL / Shell 高亮 + 流水线结构） */
(() => {
  const SQL_KW = new Set([
    'SELECT', 'FROM', 'WHERE', 'AND', 'OR', 'NOT', 'IN', 'IS', 'NULL', 'AS', 'ON',
    'JOIN', 'LEFT', 'RIGHT', 'INNER', 'OUTER', 'FULL', 'CROSS', 'UNION', 'ALL',
    'INSERT', 'INTO', 'VALUES', 'UPDATE', 'SET', 'DELETE', 'CREATE', 'ALTER', 'DROP',
    'TABLE', 'INDEX', 'VIEW', 'TRUNCATE', 'REPLACE', 'WITH', 'ORDER', 'BY', 'GROUP',
    'HAVING', 'LIMIT', 'OFFSET', 'DISTINCT', 'CASE', 'WHEN', 'THEN', 'ELSE', 'END',
    'EXISTS', 'BETWEEN', 'LIKE', 'ILIKE', 'RETURNING', 'CASCADE', 'CONSTRAINT',
    'PRIMARY', 'KEY', 'FOREIGN', 'REFERENCES', 'DEFAULT', 'TRUE', 'FALSE',
  ])
  const SH_KW = new Set([
    'if', 'then', 'else', 'elif', 'fi', 'for', 'while', 'until', 'do', 'done',
    'case', 'esac', 'in', 'function', 'export', 'local', 'return', 'exit', 'break',
    'continue', 'sudo', 'bash', 'sh', 'zsh', 'curl', 'wget', 'ssh', 'scp', 'docker',
    'kubectl', 'systemctl', 'git', 'npm', 'pip', 'python', 'python3', 'chmod', 'chown',
    'mkdir', 'rm', 'cp', 'mv', 'ls', 'cat', 'echo', 'grep', 'awk', 'sed', 'find',
  ])

  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
  }

  function isSQLTool(tool) {
    return /^(db_query|db_exec|db_explain)$/.test(String(tool || ''))
  }

  function looksLikeSQL(text) {
    return /\b(SELECT|INSERT|UPDATE|DELETE|CREATE|ALTER|DROP|WITH|TRUNCATE)\b/i.test(String(text || ''))
  }

  function formatSQL(raw) {
    let s = String(raw || '').trim()
    if (!s) return ''
    if (s.includes('\n')) return s
    // 轻量断行：关键字前换行
    return s
      .replace(/\s+(SELECT|FROM|WHERE|AND|OR|JOIN|LEFT JOIN|RIGHT JOIN|INNER JOIN|GROUP BY|ORDER BY|HAVING|LIMIT|VALUES|SET)\b/gi, '\n$1')
      .trim()
  }

  function highlightSQL(src) {
    const text = String(src || '')
    let html = ''
    let i = 0
    const n = text.length
    let mode = 'code' // code | squote | linec | blockc
    const emit = (cls, t) => { html += `<span class="${cls}">${esc(t)}</span>` }
    while (i < n) {
      const c = text[i]
      const n1 = text[i + 1] || ''
      if (mode === 'linec') {
        let j = i
        while (j < n && text[j] !== '\n') j++
        emit('code-comment', text.slice(i, j))
        i = j
        mode = 'code'
        continue
      }
      if (mode === 'blockc') {
        let j = i
        while (j < n - 1 && !(text[j] === '*' && text[j + 1] === '/')) j++
        j = j < n - 1 ? j + 2 : n
        emit('code-comment', text.slice(i, j))
        i = j
        mode = 'code'
        continue
      }
      if (mode === 'squote') {
        let j = i + 1
        while (j < n) {
          if (text[j] === "'" && text[j + 1] === "'") { j += 2; continue }
          if (text[j] === "'") { j++; break }
          j++
        }
        emit('code-string', text.slice(i, j))
        i = j
        mode = 'code'
        continue
      }
      if (c === '-' && n1 === '-') { mode = 'linec'; continue }
      if (c === '/' && n1 === '*') { mode = 'blockc'; continue }
      if (c === "'") { mode = 'squote'; continue }
      if (/[0-9]/.test(c)) {
        let j = i
        while (j < n && /[0-9.]/.test(text[j])) j++
        emit('code-number', text.slice(i, j))
        i = j
        continue
      }
      if (/[A-Za-z_]/.test(c)) {
        let j = i
        while (j < n && /[\w$]/.test(text[j])) j++
        const w = text.slice(i, j)
        if (SQL_KW.has(w.toUpperCase())) emit('code-kw', w.toUpperCase())
        else html += esc(w)
        i = j
        continue
      }
      html += esc(c)
      i++
    }
    return html
  }

  function highlightShell(src) {
    const text = String(src || '')
    let html = ''
    let i = 0
    const n = text.length
    let mode = 'code'
    const emit = (cls, t) => { html += `<span class="${cls}">${esc(t)}</span>` }
    while (i < n) {
      const c = text[i]
      if (mode === 'squote') {
        let j = i + 1
        while (j < n && text[j] !== "'") j++
        if (j < n) j++
        emit('code-string', text.slice(i, j))
        i = j
        mode = 'code'
        continue
      }
      if (mode === 'dquote') {
        let j = i + 1
        while (j < n) {
          if (text[j] === '\\') { j += 2; continue }
          if (text[j] === '"') { j++; break }
          j++
        }
        emit('code-string', text.slice(i, j))
        i = j
        mode = 'code'
        continue
      }
      if (mode === 'linec') {
        let j = i
        while (j < n && text[j] !== '\n') j++
        emit('code-comment', text.slice(i, j))
        i = j
        mode = 'code'
        continue
      }
      if (c === '#') { mode = 'linec'; continue }
      if (c === "'") { mode = 'squote'; continue }
      if (c === '"') { mode = 'dquote'; continue }
      if (/[A-Za-z_]/.test(c)) {
        let j = i
        while (j < n && /[\w.-]/.test(text[j])) j++
        const w = text.slice(i, j)
        if (SH_KW.has(w)) emit('code-kw', w)
        else html += esc(w)
        i = j
        continue
      }
      html += esc(c)
      i++
    }
    return html
  }

  function formatShell(raw) {
    const s = String(raw || '').trim()
    if (!s) return ''
    if (s.includes('\n')) return s
    return s
      .replace(/\s*(&&|\|\||;)\s*/g, '$1\n')
      .replace(/\s*\|\s*/g, ' |\n  ')
      .trim()
  }

  function markMap(marks) {
    const m = {}
    ;(marks || []).forEach((mk) => {
      const key = `${mk.stage}:${mk.task}`
      m[key] = mk.kind || 'modified'
      if (mk.task < 0) m[`${mk.stage}:*`] = mk.kind || 'modified'
    })
    return m
  }

  function markClass(kind) {
    if (kind === 'added' || kind === 'add') return 'mk-add'
    if (kind === 'removed' || kind === 'delete' || kind === 'deleted') return 'mk-del'
    if (kind === 'modified' || kind === 'mod') return 'mk-mod'
    return ''
  }

  function renderPipeline(p) {
    if (!p || !p.pipeline) return ''
    const pipe = p.pipeline
    const marks = markMap(p.marks)
    const changes = (p.changes || []).map((c) => `<li>${esc(c)}</li>`).join('')
    const warnings = (p.warnings || []).map((w) => `<li>${esc(w)}</li>`).join('')
    const stages = (pipe.stages || []).map((st, si) => {
      const stageMark = marks[`${si}:*`] || ''
      const tasks = (st.tasks || []).map((t, ti) => {
        const mk = marks[`${si}:${ti}`] || ''
        return `<li class="pipe-task ${markClass(mk)}"><span>${esc(t.name || t.type || '任务')}</span>${t.server ? `<em>${esc(t.server)}</em>` : ''}</li>`
      }).join('')
      return `
        <div class="pipe-stage ${markClass(stageMark)}">
          <div class="pipe-stage-name">${esc(st.name || ('阶段 ' + (si + 1)))}</div>
          <ul class="pipe-tasks">${tasks || '<li class="pipe-task muted">无任务</li>'}</ul>
        </div>`
    }).join('')
    return `
      <div class="preview-block pipeline">
        <div class="preview-label">流水线预览 · ${esc(p.action || '变更')}</div>
        <div class="pipe-title">${esc(pipe.name || pipe.id || '流水线')}</div>
        ${warnings ? `<ul class="pipe-warn">${warnings}</ul>` : ''}
        ${changes ? `<ul class="pipe-changes">${changes}</ul>` : ''}
        <div class="pipe-stages">${stages}</div>
        <div class="pipe-legend"><span class="mk-add">新增</span><span class="mk-mod">修改</span><span class="mk-del">删除</span></div>
      </div>`
  }

  function renderCode(tool, text, danger) {
    const raw = String(text || '').trim()
    if (!raw) return ''
    let kind = 'text'
    let plain = raw
    let html = esc(raw)
    if (isSQLTool(tool) || looksLikeSQL(raw)) {
      kind = 'sql'
      plain = formatSQL(raw)
      html = highlightSQL(plain)
    } else if (!/^db_/.test(String(tool || ''))) {
      kind = 'shell'
      plain = formatShell(raw)
      html = highlightShell(plain)
    }
    const lines = plain.split('\n').length
    const long = lines > 12 || plain.length > 900
    const label = kind === 'sql' ? 'SQL 预览' : (kind === 'shell' ? '命令 / 脚本预览' : '内容预览')
    return `
      <div class="preview-block code ${danger ? 'danger' : ''} ${long ? 'collapsible' : ''}">
        <div class="preview-label-row">
          <div class="preview-label">${label}${long ? ' · 较长' : ''}</div>
          <div class="preview-actions">
            ${long ? '<button type="button" class="btn ghost sm" data-preview-toggle>展开</button>' : ''}
            <button type="button" class="btn ghost sm" data-preview-copy>复制</button>
          </div>
        </div>
        <pre class="code-pre ${long ? 'is-collapsed' : ''}" data-kind="${kind}" data-plain="${esc(plain)}"><code>${html}</code></pre>
      </div>`
  }

  function renderApprovalPreview(item) {
    if (!item) return ''
    if (item.pipeline) return renderPipeline(item.pipeline)
    return renderCode(item.tool, item.preview || item.summary || '', !!item.isDanger)
  }

  document.addEventListener('click', (e) => {
    const toggle = e.target && e.target.closest && e.target.closest('[data-preview-toggle]')
    if (toggle) {
      const block = toggle.closest('.preview-block')
      const pre = block && block.querySelector('.code-pre')
      if (!pre) return
      const open = pre.classList.toggle('is-collapsed') === false
      toggle.textContent = open ? '收起' : '展开'
      return
    }
    const copyBtn = e.target && e.target.closest && e.target.closest('[data-preview-copy]')
    if (copyBtn) {
      const block = copyBtn.closest('.preview-block')
      const pre = block && block.querySelector('.code-pre')
      const text = (pre && (pre.dataset.plain || pre.textContent)) || ''
      if (!text) return
      const done = () => {
        if (window.TNWeb && window.TNWeb.toast) window.TNWeb.toast('已复制')
      }
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(done).catch(() => {
          if (window.TNWeb && window.TNWeb.toast) window.TNWeb.toast('复制失败')
        })
      }
    }
  })

  window.TNWebPreview = { renderApprovalPreview, esc }
})()
