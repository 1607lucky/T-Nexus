/* 远程审核扩展页：审计 / 历史 / 运行 / 状态 / 滑动手势 */
(() => {
  const api = (...args) => window.TNWeb.api(...args)
  const esc = (s) => window.TNWeb.esc(s)
  const shortTime = (t) => window.TNWeb.shortTime(t)
  const decisionLabel = (d) => window.TNWeb.decisionLabel(d)
  const pageIntro = (...a) => window.TNWeb.pageIntro(...a)
  const skel = (n) => window.TNWeb.skel(n)
  const toast = (m) => window.TNWeb.toast(m)
  const setTopPage = (t, back) => window.TNWeb.setTopPage(t, back)
  const openSheet = (o) => window.TNWeb.openSheet(o)
  const setLoading = (b, on) => window.TNWeb.setLoading(b, on)
  const emptyState = (a, b, c) => window.TNWeb.emptyState(a, b, c)
  const haptic = (ms) => window.TNWeb.haptic && window.TNWeb.haptic(ms)

  function similarKey(it) {
    const sum = String(it.summary || it.preview || '').replace(/\s+/g, ' ').trim().toLowerCase()
    return String(it.tool || '').toLowerCase() + '|' + String(it.server || '').toLowerCase() + '|' + sum
  }

  function sortApprovals(list, mode) {
    const arr = (list || []).slice()
    if (mode === 'danger') {
      arr.sort((a, b) => (b.isDanger ? 1 : 0) - (a.isDanger ? 1 : 0) || (a.remainingSecs | 0) - (b.remainingSecs | 0))
    } else {
      arr.sort((a, b) => (a.remainingSecs | 0) - (b.remainingSecs | 0))
    }
    return arr
  }

  function groupSimilar(list) {
    const map = new Map()
    for (const it of list || []) {
      const k = similarKey(it)
      if (!map.has(k)) map.set(k, [])
      map.get(k).push(it)
    }
    return [...map.values()].filter((g) => g.length > 1)
  }

  function bindSwipe(el, { onAllow, onDeny }) {
    if (!el || el.dataset.swipeBound) return
    el.dataset.swipeBound = '1'
    let x0 = 0, y0 = 0, dx = 0, active = false
    const threshold = 88
    el.addEventListener('touchstart', (e) => {
      const t = e.changedTouches[0]
      x0 = t.clientX; y0 = t.clientY; dx = 0; active = true
      el.classList.add('swiping')
    }, { passive: true })
    el.addEventListener('touchmove', (e) => {
      if (!active) return
      const t = e.changedTouches[0]
      const adx = t.clientX - x0
      const ady = t.clientY - y0
      if (Math.abs(ady) > Math.abs(adx) && Math.abs(ady) > 12) {
        active = false
        el.style.transform = ''
        el.classList.remove('swiping', 'swipe-allow', 'swipe-deny')
        return
      }
      dx = adx
      const capped = Math.max(-120, Math.min(120, dx))
      el.style.transform = `translateX(${capped}px)`
      el.classList.toggle('swipe-allow', capped > 40)
      el.classList.toggle('swipe-deny', capped < -40)
    }, { passive: true })
    const end = () => {
      if (!active) return
      active = false
      el.classList.remove('swiping')
      const goAllow = dx > threshold
      const goDeny = dx < -threshold
      el.style.transform = ''
      el.classList.remove('swipe-allow', 'swipe-deny')
      if (goAllow) { haptic(14); onAllow && onAllow() }
      else if (goDeny) { haptic(22); onDeny && onDeny() }
      dx = 0
    }
    el.addEventListener('touchend', end)
    el.addEventListener('touchcancel', end)
  }

  function sparkline(byDay, keys) {
    const days = (byDay || []).slice(-7)
    if (!days.length) return '<p class="ov-empty">暂无趋势数据</p>'
    const max = Math.max(1, ...days.map((d) => d.count || 0))
    const bars = days.map((d) => {
      const h = Math.max(4, Math.round(((d.count || 0) / max) * 56))
      return `<div class="chart-bar" title="${esc(d.key)}：${d.count || 0}"><i style="height:${h}px"></i><span>${esc(String(d.key || '').slice(5))}</span></div>`
    }).join('')
    return `<div class="chart-bars">${bars}</div>`
  }

  function statusHTML({ vaultLocked, sseState, syncedAt }) {
    const lock = vaultLocked
      ? '<span class="status-chip warn" title="本机已锁定">锁定</span>'
      : '<span class="status-chip ok" title="本机在线">本机</span>'
    const sse = sseState === 'open'
      ? '<span class="status-chip ok" title="实时已连接">实时</span>'
      : sseState === 'connecting'
        ? '<span class="status-chip" title="实时连接中">连接中</span>'
        : '<span class="status-chip warn" title="实时断开">断开</span>'
    const sync = syncedAt ? `<span class="status-chip muted top-sync" title="最近同步">${esc(syncedAt)}</span>` : ''
    return `${lock}${sse}${sync}`
  }

  async function renderAudit(opts = {}) {
    const main = window.TNWeb.main
    setTopPage('审计', '#/overview')
    const decision = opts.decision || ''
    const keyword = opts.keyword || ''
    const source = opts.source || ''
    const offset = opts.offset || 0
    if (!opts.silent) main.innerHTML = `${pageIntro('审计', '只读策略结果与调用记录', '—')}<div id="audit-box">${skel(3)}</div>`
    const q = new URLSearchParams({ limit: '40', offset: String(offset) })
    if (decision) q.set('decision', decision)
    if (keyword) q.set('keyword', keyword)
    if (source) q.set('source', source)
    const res = await api('/api/web/audit?' + q.toString())
    const items = res.items || []
    const total = res.total || 0
    const countEl = document.getElementById('page-count')
    if (countEl) countEl.textContent = String(total)
    const box = document.getElementById('audit-box') || main
    box.innerHTML = `
      <div class="filter-bar">
        <select id="audit-dec">
          <option value="">全部决策</option>
          <option value="approved">放行</option>
          <option value="denied">拒绝</option>
          <option value="blocked">拦截</option>
          <option value="auto">自动</option>
          <option value="resolved">已审结</option>
        </select>
        <input id="audit-kw" placeholder="搜索工具 / 服务器 / 原因" value="${esc(keyword)}" />
        <button type="button" class="btn ghost sm" id="audit-go">筛选</button>
      </div>
      <div class="sort-bar">
        <button type="button" class="chip-btn ${!source ? 'on' : ''}" data-src="">全部来源</button>
        <button type="button" class="chip-btn ${source === '内置 AI' ? 'on' : ''}" data-src="内置 AI">内置 AI</button>
        <button type="button" class="chip-btn ${source === 'mcp' ? 'on' : ''}" data-src="mcp">MCP</button>
        <button type="button" class="chip-btn ${source === 'ui' ? 'on' : ''}" data-src="ui">界面</button>
      </div>
      ${items.length ? `<ul class="ov-list audit-full">${items.map((e) => `
        <li>
          <div class="ov-row"><strong>${esc(e.tool || '—')}</strong><em>${esc(decisionLabel(e.decision))}</em></div>
          <span>${esc(shortTime(e.time))}${e.server ? ' · ' + esc(e.server) : ''}${e.source ? ' · ' + esc(e.source) : ''}</span>
          ${e.reason ? `<span class="audit-reason">${esc(e.reason)}</span>` : ''}
        </li>`).join('')}</ul>` : emptyState('暂无记录', '换个筛选条件试试。')}
      <div class="pager">
        <button type="button" class="btn ghost sm" id="audit-prev" ${offset <= 0 ? 'disabled' : ''}>上一页</button>
        <span>${offset + 1}-${Math.min(offset + items.length, total)} / ${total}</span>
        <button type="button" class="btn ghost sm" id="audit-next" ${offset + items.length >= total ? 'disabled' : ''}>下一页</button>
      </div>`
    const decEl = document.getElementById('audit-dec')
    if (decEl) decEl.value = decision
    const go = (src) => {
      location.hash = '#/audit'
      renderAudit({
        decision: document.getElementById('audit-dec').value,
        keyword: document.getElementById('audit-kw').value.trim(),
        source: typeof src === 'string' ? src : source,
        offset: 0,
      })
    }
    document.getElementById('audit-go').onclick = () => go()
    document.getElementById('audit-kw').onkeydown = (e) => { if (e.key === 'Enter') go() }
    box.querySelectorAll('[data-src]').forEach((btn) => {
      btn.onclick = () => go(btn.dataset.src || '')
    })
    document.getElementById('audit-prev').onclick = () => renderAudit({ decision, keyword, source, offset: Math.max(0, offset - 40) })
    document.getElementById('audit-next').onclick = () => renderAudit({ decision, keyword, source, offset: offset + 40 })
  }

  async function renderHistory() {
    setTopPage('审批历史', '#/approvals')
    const main = window.TNWeb.main
    main.innerHTML = `${pageIntro('历史', '已放行与已拒绝的记录', '—')}<div id="hist-box">${skel(3)}</div>`
    const res = await api('/api/web/audit?decision=resolved&limit=50')
    const items = res.items || []
    const box = document.getElementById('hist-box')
    const countEl = document.getElementById('page-count')
    if (countEl) countEl.textContent = String(res.total || items.length)
    box.innerHTML = items.length
      ? `<ul class="ov-list">${items.map((e) => `
          <li>
            <div class="ov-row"><strong>${esc(e.tool || '—')}</strong><em>${esc(decisionLabel(e.decision))}</em></div>
            <span>${esc(shortTime(e.time))}${e.server ? ' · ' + esc(e.server) : ''}</span>
            ${e.reason ? `<span class="audit-reason">${esc(e.reason)}</span>` : ''}
          </li>`).join('')}</ul>`
      : emptyState('暂无历史', '处理过的审批会出现在这里。')
  }

  async function renderRuns(focusId) {
    setTopPage(focusId ? '运行详情' : '流水线运行', focusId ? '#/runs' : '#/overview')
    const main = window.TNWeb.main
    if (focusId) {
      main.innerHTML = `<div id="run-box">${skel(2)}</div>`
      const run = await api('/api/web/pipeline-runs/' + encodeURIComponent(focusId))
      const box = document.getElementById('run-box')
      box.innerHTML = `
        <section class="profile-card">
          <h3 class="profile-card-title">${esc(run.pipelineName || run.pipelineId || '流水线')}</h3>
          <div class="detail-kpi" style="margin:10px 0 12px">
            <div class="kpi"><strong>${esc(run.status || '—')}</strong><span>状态</span></div>
            <div class="kpi"><strong>${esc(run.trigger || '—')}</strong><span>触发</span></div>
            <div class="kpi"><strong>${esc((run.stages || []).length)}</strong><span>阶段</span></div>
          </div>
          <p class="setting-desc">${esc(shortTime(run.startedAt))} → ${esc(shortTime(run.finishedAt))}</p>
          ${run.error ? `<p class="err">${esc(run.error)}</p>` : ''}
          <div class="pipe-stages">${(run.stages || []).map((st) => `
            <div class="pipe-stage">
              <div class="pipe-stage-name">${esc(st.name)} · ${esc(st.status)}</div>
              <ul class="pipe-tasks">${(st.tasks || []).map((t) => `
                <li class="pipe-task ${t.status === 'failed' || t.error ? 'fail' : ''}">
                  <span>${esc(t.name)}${t.server ? ' · ' + esc(t.server) : ''}</span>
                  <em>${esc(t.status)}${t.durationMs ? ' · ' + t.durationMs + 'ms' : ''}</em>
                  ${t.error ? `<span class="task-err">${esc(t.error)}</span>` : ''}
                  ${t.output ? `<span class="task-out">${esc(String(t.output).slice(0, 400))}</span>` : ''}
                </li>`).join('')}</ul>
            </div>`).join('')}</div>
        </section>`
      return
    }
    main.innerHTML = `${pageIntro('运行', '只读查看近期流水线运行', '—')}<div id="runs-box">${skel(3)}</div>`
    const list = await api('/api/web/pipeline-runs?limit=40')
    const box = document.getElementById('runs-box')
    const countEl = document.getElementById('page-count')
    if (countEl) countEl.textContent = String((list || []).length)
    box.innerHTML = (list || []).length
      ? `<div class="queue">${list.map((r, i) => `
          <article class="item clickable" style="--i:${i}" data-id="${esc(r.id)}">
            <div class="item-index"><span class="num">${String(i + 1).padStart(2, '0')}</span></div>
            <div class="item-body">
              <div class="item-top"><h3 class="item-title">${esc(r.pipelineName || r.pipelineId || '流水线')}</h3>
                <span class="chip">${esc(r.status)}</span></div>
              <div class="item-meta"><span>${esc(shortTime(r.startedAt || r.finishedAt))}</span>
                <span class="sep">${esc(r.trigger || '')}</span></div>
            </div>
          </article>`).join('')}</div>`
      : emptyState('暂无运行记录', '流水线执行后会出现在这里。')
    box.querySelectorAll('.item[data-id]').forEach((el) => {
      el.onclick = () => { location.hash = '#/runs/' + el.dataset.id }
    })
  }

  function renderGateRunContext(run) {
    if (!run) return ''
    return `
      <section class="gate-ctx">
        <p class="eyebrow">运行上下文</p>
        <div class="ov-row"><strong>${esc(run.pipelineName || run.pipelineId)}</strong><em>${esc(run.status)}</em></div>
        <div class="pipe-stages compact">${(run.stages || []).map((st) => `
          <div class="pipe-stage">
            <div class="pipe-stage-name">${esc(st.name)} · ${esc(st.status)}</div>
            <ul class="pipe-tasks">${(st.tasks || []).map((t) => `
              <li class="pipe-task"><span>${esc(t.name)}</span><em>${esc(t.status)}</em></li>`).join('')}</ul>
          </div>`).join('')}</div>
      </section>`
  }

  window.TNWebExtra = {
    similarKey, sortApprovals, groupSimilar, bindSwipe, sparkline, statusHTML,
    renderAudit, renderHistory, renderRuns, renderGateRunContext,
  }
})()
