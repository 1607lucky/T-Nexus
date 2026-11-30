(() => {
  const main = document.getElementById('main')
  const tabbar = document.getElementById('tabbar')
  const topMeta = document.getElementById('top-meta')
  const topPage = document.getElementById('top-page')
  const topStatus = document.getElementById('top-status')
  const topBack = document.getElementById('btn-top-back')
  const shell = document.getElementById('app')
  const toastEl = document.getElementById('toast')
  const lockBanner = document.getElementById('lock-banner')
  const connBanner = document.getElementById('conn-banner')
  const badgeApprovals = document.getElementById('badge-approvals')
  const badgeGates = document.getElementById('badge-gates')
  const tabIndicator = document.getElementById('tab-indicator')
  const sheetEl = document.getElementById('sheet')
  const sheetTitle = document.getElementById('sheet-title')
  const sheetBody = document.getElementById('sheet-body')
  const sheetConfirm = document.getElementById('sheet-confirm')
  const sheetField = document.getElementById('sheet-field')
  const sheetInput = document.getElementById('sheet-input')
  const sheetInputLabel = document.getElementById('sheet-input-label')
  const RETURN_KEY = 'tn-web-return'
  const SORT_KEY = 'tn-web-approval-sort'
  const FILTER_KEY = 'tn-web-approval-filter'
  const LOGIN_MODE_KEY = 'tn-web-login-mode'
  const NOTIFY_LOG_FILTER_KEY = 'tn-web-notify-log-filter'
  let sheetRequireExact = ''
  let previewLoading = null

  let me = null
  let pollTimer = null
  let sse = null
  let sseState = 'idle'
  let lastSyncedAt = ''
  let requirePasskey = false
  let publicOrigin = ''
  let webAuthnUserId = ''
  let toastTimer = null
  let sheetResolver = null
  let navigating = false
  let vaultLocked = false
  let topBackTo = ''
  let counts = { approvals: 0, gates: 0 }
  let listFp = { approvals: '', gates: '' }
  let cache = { approvals: [], gates: [] }
  let passkeyAbort = null

  function haptic(ms = 12) {
    try { if (navigator.vibrate) navigator.vibrate(ms) } catch (_) { /* ignore */ }
  }

  function syncStatusBar() {
    if (!topStatus) return
    if (!me) {
      topStatus.classList.add('hidden')
      topStatus.innerHTML = ''
      return
    }
    topStatus.classList.remove('hidden')
    const html = (window.TNWebExtra && window.TNWebExtra.statusHTML)
      ? window.TNWebExtra.statusHTML({ vaultLocked, sseState, syncedAt: lastSyncedAt })
      : ''
    topStatus.innerHTML = html
  }
  function setConnBanner(offline) {
    if (!connBanner) return
    connBanner.classList.toggle('hidden', !offline)
  }
  function markSynced() {
    const d = new Date()
    const pad = (n) => String(n).padStart(2, '0')
    lastSyncedAt = `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
    syncStatusBar()
  }

  function rememberReturn() {
    try {
      const h = location.hash || ''
      const { name } = parseRoute()
      if (name && name !== 'login' && h.startsWith('#/')) {
        sessionStorage.setItem(RETURN_KEY, h)
      }
    } catch (_) { /* ignore */ }
  }
  function consumeReturn() {
    try {
      const h = sessionStorage.getItem(RETURN_KEY) || ''
      sessionStorage.removeItem(RETURN_KEY)
      if (h.startsWith('#/') && !h.startsWith('#/login')) return h
    } catch (_) { /* ignore */ }
    return ''
  }

  const EMPTY_APPROVAL_ART = `
    <svg class="void-art" viewBox="0 0 88 88" fill="none">
      <rect x="18" y="22" width="52" height="46" rx="12" stroke="currentColor" stroke-width="2" opacity=".35"/>
      <path d="M30 40h28M30 50h18" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" opacity=".55"/>
      <circle cx="62" cy="28" r="12" fill="currentColor" opacity=".16"/>
      <path d="M57 28l3.2 3.2L68 23.5" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>
    </svg>`
  const EMPTY_GATE_ART = `
    <svg class="void-art" viewBox="0 0 88 88" fill="none">
      <path d="M24 28h16M24 44h28M24 60h16" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" opacity=".45"/>
      <circle cx="60" cy="28" r="7" stroke="currentColor" stroke-width="2"/>
      <circle cx="60" cy="60" r="7" stroke="currentColor" stroke-width="2"/>
      <path d="M60 35v18" stroke="currentColor" stroke-width="2" stroke-linecap="round"/>
      <circle cx="60" cy="44" r="3" fill="currentColor"/>
    </svg>`

  function route() {
    const h = (location.hash || '#/overview').replace(/^#/, '') || '/overview'
    return h.startsWith('/') ? h : '/' + h
  }
  function parseRoute() {
    const parts = route().split('/').filter(Boolean)
    return { name: parts[0] || 'overview', id: parts[1] || '' }
  }
  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
  }
  function reducedMotion() { return window.matchMedia('(prefers-reduced-motion: reduce)').matches }

  function toast(msg) {
    toastEl.textContent = msg
    toastEl.classList.remove('hidden')
    requestAnimationFrame(() => toastEl.classList.add('show'))
    clearTimeout(toastTimer)
    toastTimer = setTimeout(() => {
      toastEl.classList.remove('show')
      setTimeout(() => toastEl.classList.add('hidden'), 220)
    }, 2200)
  }

  function setLoading(btn, on) {
    if (!btn) return
    btn.classList.toggle('loading', !!on)
    btn.disabled = !!on
  }

  async function api(path, opts = {}) {
    const res = await fetch(path, {
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
      ...opts,
    })
    const text = await res.text()
    let data = null
    try { data = text ? JSON.parse(text) : null } catch (_) { data = { error: text } }
    if (!res.ok) {
      const err = new Error((data && data.error) || ('请求失败 ' + res.status))
      err.status = res.status
      if (res.status === 401) rememberReturn()
      throw err
    }
    return data
  }

  function setBadge(el, n) {
    if (!el) return
    const prev = el.classList.contains('hidden') ? 0 : (parseInt(el.textContent, 10) || 0)
    if (n > 0) {
      el.textContent = n > 99 ? '99+' : String(n)
      el.classList.remove('hidden')
      if (n > prev) {
        el.classList.remove('pulse')
        void el.offsetWidth
        el.classList.add('pulse')
      }
    } else {
      el.classList.add('hidden')
      el.classList.remove('pulse')
    }
    syncAppBadge()
  }
  function syncAppBadge() {
    const total = (counts.approvals || 0) + (counts.gates || 0)
    try {
      if (total > 0 && navigator.setAppBadge) navigator.setAppBadge(total)
      else if (navigator.clearAppBadge) navigator.clearAppBadge()
    } catch (_) { /* ignore */ }
    try {
      localStorage.setItem('tn-web-offline-digest', JSON.stringify({
        at: Date.now(),
        approvals: counts.approvals || 0,
        gates: counts.gates || 0,
        vaultLocked: !!vaultLocked,
      }))
    } catch (_) { /* ignore */ }
  }
  function readOfflineDigest() {
    try {
      return JSON.parse(localStorage.getItem('tn-web-offline-digest') || 'null')
    } catch (_) { return null }
  }
  function ensurePreview() {
    if (window.TNWebPreview) return Promise.resolve(window.TNWebPreview)
    if (previewLoading) return previewLoading
    previewLoading = new Promise((resolve) => {
      const s = document.createElement('script')
      s.src = '/preview.js'
      s.onload = () => resolve(window.TNWebPreview || null)
      s.onerror = () => resolve(null)
      document.head.appendChild(s)
    })
    return previewLoading
  }

  function setLockBanner(locked) {
    vaultLocked = !!locked
    if (!lockBanner) return
    lockBanner.classList.toggle('hidden', !vaultLocked || !me)
    syncStatusBar()
  }

  function syncTabIndicator() {
    if (!tabIndicator || tabbar.classList.contains('hidden')) return
    const active = tabbar.querySelector('.dock-item.active')
    const i = active ? Number(active.dataset.i || 0) : 0
    tabIndicator.style.transform = `translateX(calc(${i} * 100% + ${i} * 4px))`
  }

  function setTopPage(label, backTo) {
    if (topPage) topPage.textContent = label || ''
    topBackTo = backTo || ''
    if (topBack) {
      const show = !!(me && topBackTo)
      topBack.classList.toggle('hidden', !show)
    }
  }

  if (topBack) {
    topBack.onclick = () => {
      if (topBackTo) location.hash = topBackTo
    }
  }

  function setAuthedChrome(user) {
    me = user
    shell.classList.toggle('is-login', !user)
    shell.classList.toggle('is-authed', !!user)
    if (user) {
      if (topMeta) {
        topMeta.textContent = 'T-Nexus'
        topMeta.classList.remove('hidden')
      }
      tabbar.classList.remove('hidden')
      syncStatusBar()
    } else {
      if (topMeta) topMeta.classList.add('hidden')
      tabbar.classList.add('hidden')
      setTopPage('')
      setLockBanner(false)
      if (topBack) topBack.classList.add('hidden')
    }
    const name = parseRoute().name
    const routeName = (name === 'login') ? 'overview' : name
    document.querySelectorAll('#tabbar .dock-item').forEach((b) => {
      b.classList.toggle('active', b.dataset.route === routeName)
    })
    requestAnimationFrame(syncTabIndicator)
    setBadge(badgeApprovals, counts.approvals)
    setBadge(badgeGates, counts.gates)
  }

  function remainPct(sec, fallback = 300) {
    const s = Math.max(0, Number(sec) || 0)
    const base = Math.max(s, fallback)
    return Math.max(4, Math.min(100, Math.round((s / base) * 100)))
  }
  function fmtRemain(sec) {
    const s = Math.max(0, Number(sec) || 0)
    if (s < 60) return s + 's'
    if (s < 3600) return Math.ceil(s / 60) + 'm'
    return Math.ceil(s / 3600) + 'h'
  }
  function fingerprint(list, keyFn) {
    return (list || []).map(keyFn).join('|')
  }
  function skel(n = 3) {
    return `<div class="skel">${Array.from({ length: n }, () => '<div></div>').join('')}</div>`
  }
  function emptyState(title, desc, art) {
    return `<div class="void">${art || EMPTY_APPROVAL_ART}<h3>${esc(title)}</h3><p>${esc(desc)}</p></div>`
  }
  function pageIntro(eyebrow, desc, count) {
    // 标题已在顶栏；此处仅保留说明与计数，降低重复
    return `<div class="page-intro compact">
      <div class="intro-copy">
        <p class="lead">${esc(desc)}</p>
      </div>
      <span class="count" id="page-count">${count}</span>
    </div>`
  }
  function shortTime(t) {
    if (!t) return '—'
    const d = new Date(t)
    if (Number.isNaN(d.getTime())) return String(t).slice(0, 16)
    const pad = (n) => String(n).padStart(2, '0')
    return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
  }
  function decisionLabel(d) {
    const m = { auto: '自动', approved: '放行', denied: '拒绝', blocked: '拦截', cancelled: '取消', config: '配置' }
    return m[String(d || '').toLowerCase()] || (d || '—')
  }

  /** @returns {Promise<{ok:boolean,value:string}>} */
  function openSheet({ title, body, confirmLabel, danger, input }) {
    return new Promise((resolve) => {
      sheetResolver = resolve
      sheetRequireExact = (input && input.requiredExact) ? String(input.requiredExact) : ''
      sheetTitle.textContent = title
      sheetBody.textContent = body
      sheetConfirm.textContent = confirmLabel || '确认'
      sheetConfirm.className = 'btn ' + (danger ? 'danger' : 'ok')
      if (input) {
        sheetField.classList.remove('hidden')
        sheetInputLabel.textContent = input.label || '原因'
        sheetInput.placeholder = input.placeholder || '可选批注'
        sheetInput.value = input.value || ''
        requestAnimationFrame(() => sheetInput.focus())
      } else {
        sheetField.classList.add('hidden')
        sheetInput.value = ''
      }
      sheetEl.classList.remove('hidden')
      sheetEl.setAttribute('aria-hidden', 'false')
      requestAnimationFrame(() => sheetEl.classList.add('show'))
    })
  }
  function closeSheet(ok) {
    const value = (sheetInput && !sheetField.classList.contains('hidden'))
      ? String(sheetInput.value || '').trim()
      : ''
    sheetRequireExact = ''
    sheetEl.classList.remove('show')
    setTimeout(() => {
      sheetEl.classList.add('hidden')
      sheetEl.setAttribute('aria-hidden', 'true')
      sheetField.classList.add('hidden')
    }, reducedMotion() ? 0 : 260)
    if (sheetResolver) {
      const r = sheetResolver
      sheetResolver = null
      r({ ok: !!ok, value })
    }
  }
  sheetEl.querySelectorAll('[data-sheet-close]').forEach((el) => el.addEventListener('click', () => closeSheet(false)))
  sheetConfirm.addEventListener('click', () => {
    if (sheetRequireExact) {
      const v = String(sheetInput.value || '').trim()
      if (v !== sheetRequireExact) {
        toast('请输入「' + sheetRequireExact + '」确认')
        sheetInput.focus()
        return
      }
    }
    closeSheet(true)
  })

  function bufferToBase64url(buf) {
    const bytes = new Uint8Array(buf)
    let str = ''
    bytes.forEach((b) => { str += String.fromCharCode(b) })
    return btoa(str).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
  }
  function base64urlToBuffer(s) {
    const pad = '='.repeat((4 - (s.length % 4)) % 4)
    const b64 = (s + pad).replace(/-/g, '+').replace(/_/g, '/')
    const raw = atob(b64)
    const out = new Uint8Array(raw.length)
    for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
    return out.buffer
  }
  function revivePublicKeyOptions(publicKey) {
    const o = structuredClone(publicKey)
    if (o.challenge) o.challenge = base64urlToBuffer(o.challenge)
    if (o.user && o.user.id) o.user.id = base64urlToBuffer(o.user.id)
    ;(o.allowCredentials || []).forEach((c) => { if (c.id) c.id = base64urlToBuffer(c.id) })
    ;(o.excludeCredentials || []).forEach((c) => { if (c.id) c.id = base64urlToBuffer(c.id) })
    return o
  }
  function credentialToJSON(cred) {
    return {
      id: cred.id,
      rawId: bufferToBase64url(cred.rawId),
      type: cred.type,
      response: {
        clientDataJSON: bufferToBase64url(cred.response.clientDataJSON),
        attestationObject: cred.response.attestationObject ? bufferToBase64url(cred.response.attestationObject) : undefined,
        authenticatorData: cred.response.authenticatorData ? bufferToBase64url(cred.response.authenticatorData) : undefined,
        signature: cred.response.signature ? bufferToBase64url(cred.response.signature) : undefined,
        userHandle: cred.response.userHandle ? bufferToBase64url(cred.response.userHandle) : undefined,
      },
      clientExtensionResults: cred.getClientExtensionResults ? cred.getClientExtensionResults() : {},
    }
  }

  function themeMode() {
    return localStorage.getItem('tn-web-theme') || 'dark'
  }
  function themeLabel() {
    const cur = themeMode()
    return cur === 'system' ? '跟随系统' : (cur === 'light' ? '浅色' : '深色')
  }
  function themeIconSvg() {
    const cur = themeMode()
    if (cur === 'light') {
      return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>`
    }
    if (cur === 'system') {
      return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/></svg>`
    }
    return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 14.5A8.5 8.5 0 1110.5 3 7 7 0 0021 14.5z"/></svg>`
  }
  function refreshThemeControls() {
    const btn = document.getElementById('btn-theme')
    if (btn) {
      btn.setAttribute('aria-label', '外观：' + themeLabel())
      btn.title = themeLabel()
      if (btn.classList.contains('theme-icon-btn')) btn.innerHTML = themeIconSvg()
      const icon = btn.querySelector('.theme-icon-btn')
      if (icon) icon.innerHTML = themeIconSvg()
    }
    const label = document.getElementById('theme-label')
    if (label) label.textContent = themeLabel()
  }

  function showLoginMode(mode) {
    const pk = document.getElementById('login-passkey')
    const pw = document.getElementById('login-password')
    if (!pk || !pw) return
    const usePw = mode === 'password'
    pk.classList.toggle('hidden', usePw)
    pw.classList.toggle('hidden', !usePw)
    try { localStorage.setItem(LOGIN_MODE_KEY, usePw ? 'password' : 'passkey') } catch (_) { /* ignore */ }
    const errEl = document.getElementById('login-err')
    if (errEl) errEl.textContent = ''
    if (usePw) {
      document.getElementById('username')?.focus()
    }
  }

  function renderLogin(errMsg) {
    rememberReturn()
    setAuthedChrome(null)
    setTopPage('')
    stopRealtime()
    main.classList.remove('is-enter')
    main.innerHTML = `
      <section class="gate">
        <div class="gate-brand stack">
          <div class="gate-logo" aria-label="T-Nexus">
            <span class="gate-mark" aria-hidden="true">
              <svg viewBox="0 0 1024 1024" fill="none" xmlns="http://www.w3.org/2000/svg">
                <path fill="currentColor" d="M237 264H573V332H439V694H364V332H237Z"/>
                <path fill="currentColor" d="M475 366H550V694H475ZM713 366H788V694H713ZM550 366L788 694L713 694L475 366Z"/>
                <rect class="gate-mark-bar" x="332" y="766" width="363" height="13" rx="6.5"/>
              </svg>
            </span>
            <strong class="gate-name">T-Nexus</strong>
          </div>
          <h1>登录</h1>
          <p class="lead">处理待审批与流水线卡点，与桌面同一策略与审计。</p>
        </div>
        <article class="panel gate-panel" aria-label="登录">
          <header class="gate-panel-head">
            <div>
              <p class="eyebrow">身份验证</p>
              <h2 class="gate-panel-title">选择登录方式</h2>
            </div>
            <button type="button" class="theme-icon-btn" id="btn-theme" title="${esc(themeLabel())}" aria-label="外观：${esc(themeLabel())}">
              ${themeIconSvg()}
            </button>
          </header>
          <div id="login-passkey" class="gate-mode">
            <button type="button" class="btn primary block" id="btn-passkey">通行密钥登录</button>
            <p class="setting-desc gate-hint">无需用户名。本机有密钥时可用系统提示或下方按钮。</p>
            <button type="button" class="btn ghost block" id="btn-show-pw">改用密码</button>
          </div>
          <div id="login-password" class="gate-mode hidden">
            <div class="field">
              <label for="username">用户名</label>
              <input id="username" autocomplete="username webauthn" autocapitalize="off" spellcheck="false" />
            </div>
            <div class="field">
              <label for="password">密码</label>
              <input id="password" type="password" autocomplete="current-password" />
            </div>
            <div class="actions">
              <button type="button" class="btn primary block" id="btn-login">登录</button>
              <button type="button" class="btn ghost block" id="btn-show-pk">改用通行密钥</button>
            </div>
          </div>
          <div class="err" id="login-err">${esc(errMsg || '')}</div>
        </article>
      </section>`
    document.getElementById('btn-login').onclick = doPasswordLogin
    document.getElementById('btn-passkey').onclick = () => doPasskeyLogin({ auto: false })
    document.getElementById('btn-theme').onclick = cycleTheme
    document.getElementById('btn-show-pw').onclick = () => showLoginMode('password')
    document.getElementById('btn-show-pk').onclick = () => showLoginMode('passkey')
    document.getElementById('password')?.addEventListener('keydown', (e) => { if (e.key === 'Enter') doPasswordLogin() })
    document.getElementById('username')?.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') document.getElementById('password')?.focus()
    })
    let preferred = 'passkey'
    try { preferred = localStorage.getItem(LOGIN_MODE_KEY) || 'passkey' } catch (_) { preferred = 'passkey' }
    if (preferred === 'password') showLoginMode('password')
    // 支持条件 UI 则静默挂载；否则主动唤起一次（偏好密码时不自动弹）
    queueMicrotask(async () => {
      if (preferred === 'password') return
      let canCond = false
      try {
        canCond = !!(window.PublicKeyCredential && PublicKeyCredential.isConditionalMediationAvailable &&
          await PublicKeyCredential.isConditionalMediationAvailable())
      } catch (_) { canCond = false }
      await doPasskeyLogin({ auto: true, conditional: canCond })
    })
  }

  function themeColor(dark) {
    return dark ? '#1c2028' : '#f3f4f6'
  }

  function cycleTheme() {
    const cur = themeMode()
    const next = cur === 'dark' ? 'light' : cur === 'light' ? 'system' : 'dark'
    applyThemeMode(next)
    const btn = document.getElementById('btn-theme')
    if (btn) {
      btn.title = themeLabel()
      btn.setAttribute('aria-label', '外观：' + themeLabel())
      btn.innerHTML = themeIconSvg()
    }
    toast(themeLabel())
  }

  async function doPasswordLogin() {
    const username = document.getElementById('username').value.trim()
    const password = document.getElementById('password').value
    const errEl = document.getElementById('login-err')
    const btn = document.getElementById('btn-login')
    errEl.textContent = ''
    setLoading(btn, true)
    try {
      await api('/api/web/login', { method: 'POST', body: JSON.stringify({ username, password }) })
      await boot()
    } catch (e) {
      errEl.textContent = e.message || '登录失败'
      setLoading(btn, false)
    }
  }

  let passkeyInFlight = false
  async function doPasskeyLogin(opts = {}) {
    const auto = !!opts.auto
    const wantConditional = !!opts.conditional
    const errEl = document.getElementById('login-err')
    const btn = document.getElementById('btn-passkey')
    if (!btn || !errEl) return
    if (!window.PublicKeyCredential) {
      if (!auto) errEl.textContent = '当前浏览器不支持通行密钥'
      return
    }
    // 手动点击：打断挂起的条件 UI / 自动唤起，否则会表现为「点了没反应」
    if (!auto) {
      if (passkeyAbort) {
        try { passkeyAbort.abort() } catch (_) { /* ignore */ }
        passkeyAbort = null
      }
      passkeyInFlight = false
    } else if (passkeyInFlight) {
      return
    }
    passkeyInFlight = true
    if (!auto) errEl.textContent = ''
    if (!wantConditional) setLoading(btn, true)
    try {
      let mediation = undefined
      if (wantConditional && window.PublicKeyCredential.isConditionalMediationAvailable) {
        const ok = await PublicKeyCredential.isConditionalMediationAvailable()
        if (ok) mediation = 'conditional'
      }
      // 条件 UI 不可用时，自动路径改走主动弹窗
      if (wantConditional && !mediation) {
        passkeyInFlight = false
        return doPasskeyLogin({ auto: true, conditional: false })
      }
      const begin = await api('/api/web/webauthn/login/begin', { method: 'POST', body: '{}' })
      const sessionId = begin.sessionId || begin.userId || ''
      webAuthnUserId = sessionId
      passkeyAbort = new AbortController()
      const getOpts = {
        publicKey: revivePublicKeyOptions(begin.publicKey),
        signal: passkeyAbort.signal,
      }
      if (mediation) getOpts.mediation = mediation
      const cred = await navigator.credentials.get(getOpts)
      await api('/api/web/webauthn/login/finish?sessionId=' + encodeURIComponent(sessionId), {
        method: 'POST', body: JSON.stringify(credentialToJSON(cred)),
      })
      haptic(18)
      await boot()
    } catch (e) {
      const name = e && e.name
      const cancelled = name === 'NotAllowedError' || name === 'AbortError' || name === 'InvalidStateError'
      if (wantConditional && cancelled) {
        // 条件 UI 未选用 / 被手动打断：静默
      } else if (auto && cancelled) {
        // 自动唤起被取消：静默
      } else if (!auto || !cancelled) {
        errEl.textContent = (e && e.message) || '通行密钥登录失败'
      }
      setLoading(btn, false)
    } finally {
      passkeyInFlight = false
      // 条件 UI 成功结束后清 abort；手动打断时已在入口清理
      if (passkeyAbort && !wantConditional) passkeyAbort = null
    }
  }

  async function renderOverview(opts = {}) {
    setTopPage('概览')
    if (!opts.silent) main.innerHTML = skel(3)
    const ov = await api('/api/web/overview')
    publicOrigin = ov.publicOrigin || publicOrigin
    setLockBanner(ov.vaultLocked)
    counts.approvals = ov.pendingApprovals || 0
    counts.gates = ov.pendingGates || 0
    setBadge(badgeApprovals, counts.approvals)
    setBadge(badgeGates, counts.gates)
    const d = ov.digest || {}
    const st = ov.stats7d || {}
    const timed = ov.timedOut || []
    const failed = ov.recentFailed || []
    const audit = ov.recentAudit || []
    const feedBlocks = []
    if (timed.length) {
      feedBlocks.push(`
        <section class="ov-feed">
          <header class="ov-feed-head"><h3>近期超时</h3><span>${timed.length}</span></header>
          <ul class="ov-list">${timed.slice(0, 5).map((t) => `
            <li><strong>${esc(t.tool || '—')}</strong>
            <span>${esc(t.server || '')} · ${esc(shortTime(t.timedOutAt))}</span></li>`).join('')}
          </ul>
        </section>`)
    }
    if (failed.length) {
      feedBlocks.push(`
        <section class="ov-feed">
          <header class="ov-feed-head"><h3>近期失败流水线</h3><span>${failed.length}</span></header>
          <ul class="ov-list">${failed.slice(0, 5).map((r) => `
            <li><strong>${esc(r.pipelineName || r.pipelineId || '流水线')}</strong>
            <span>${esc(r.status)} · ${esc(shortTime(r.finishedAt || r.startedAt))}</span></li>`).join('')}
          </ul>
        </section>`)
    }
    feedBlocks.push(`
      <section class="ov-feed">
        <header class="ov-feed-head"><h3>最近审计</h3><span>${audit.length || 0}</span></header>
        ${audit.length ? `<ul class="ov-list">${audit.slice(0, 8).map((e) => `
          <li>
            <div class="ov-row">
              <strong>${esc(e.tool || '—')}</strong>
              <em>${esc(decisionLabel(e.decision))}</em>
            </div>
            <span>${esc(shortTime(e.time))}${e.server ? ' · ' + esc(e.server) : ''}</span>
          </li>`).join('')}</ul>` : '<p class="ov-empty">暂无记录</p>'}
      </section>`)
    main.innerHTML = `
      <div class="overview">
        <header class="ov-head">
          <div>
            <p class="eyebrow">概览</p>
            <h2>今日态势</h2>
          </div>
        </header>
        <div class="ov-todo">
          <button type="button" class="ov-todo-card" data-go="#/approvals">
            <span>待审批</span>
            <strong>${counts.approvals}</strong>
          </button>
          <button type="button" class="ov-todo-card" data-go="#/gates">
            <span>卡点</span>
            <strong>${counts.gates}</strong>
          </button>
        </div>
        <div class="ov-today">
          <div class="ov-today-item"><span>今日超时</span><b>${d.approvalsTimedOut || 0}</b></div>
          <div class="ov-today-item"><span>今日调用</span><b>${d.mcpCalls || 0}</b></div>
        </div>
        <section class="ov-week">
          <header class="ov-feed-head"><h3>近 7 日</h3><button type="button" class="btn ghost sm" data-go="#/audit">审计</button></header>
          <div class="ov-week-grid">
            <div><span>总计</span><b>${st.total || 0}</b></div>
            <div><span>放行</span><b>${(st.auto || 0) + (st.approved || 0)}</b></div>
            <div><span>拒绝</span><b>${st.denied || 0}</b></div>
            <div><span>拦截</span><b>${st.blocked || 0}</b></div>
          </div>
          ${(window.TNWebExtra && window.TNWebExtra.sparkline) ? window.TNWebExtra.sparkline(st.byDay || []) : ''}
        </section>
        <div class="ov-links">
          <button type="button" class="btn ghost" data-go="#/history">审批历史</button>
          <button type="button" class="btn ghost" data-go="#/runs">流水线运行</button>
          <button type="button" class="btn ghost" data-go="#/audit">审计明细</button>
        </div>
        <div class="ov-feeds">${feedBlocks.join('')}</div>
      </div>`
    if (typeof ov.requirePasskey === 'boolean') requirePasskey = ov.requirePasskey
    markSynced()
    main.querySelectorAll('[data-go]').forEach((el) => {
      el.onclick = () => { location.hash = el.dataset.go }
    })
  }

  function approvalItem(item, detail, index, similarCount) {
    const title = item.toolDesc || item.tool || '待审批'
    const intentLine = item.intent ? `<div class="intent-line"><span>目的</span>${esc(item.intent)}</div>` : ''
    const summaryText = item.summary && item.summary !== item.preview ? item.summary : ''
    const pct = remainPct(item.remainingSecs)
    const previewHtml = (window.TNWebPreview && window.TNWebPreview.renderApprovalPreview)
      ? window.TNWebPreview.renderApprovalPreview(item)
      : ''
    if (detail) {
      const similarBtns = similarCount > 1 ? `
        <button type="button" class="btn ghost" data-act="deny-similar">同类拒绝 (${similarCount})</button>
        <button type="button" class="btn ok" data-act="allow-similar">同类放行 (${similarCount})</button>` : ''
      return `
        <div class="detail-screen">
          <div class="detail-kpi">
            <div class="kpi"><strong>${esc(fmtRemain(item.remainingSecs))}</strong><span>剩余</span></div>
            <div class="kpi"><strong>${item.isDanger ? '高风险' : '待审'}</strong><span>级别</span></div>
            <div class="kpi"><strong>${esc(item.source || '—')}</strong><span>来源</span></div>
          </div>
          <article class="item detail ${item.isDanger ? 'danger' : ''}" data-id="${esc(item.id)}">
            <div class="item-body">
              <div class="item-top">
                <h3 class="item-title">${esc(title)}</h3>
                ${item.isDanger ? '<span class="chip danger">高风险</span>' : '<span class="chip ok">待审</span>'}
              </div>
              ${intentLine}
              ${summaryText ? `<div class="item-summary">${esc(summaryText)}</div>` : ''}
              <div class="item-meta">
                <span class="tool-tag">${esc(item.tool || '—')}</span>
                ${item.server ? `<span class="sep">${esc(item.server)}</span>` : ''}
                <button type="button" class="btn ghost sm" data-copy-preview="${esc((item.intent ? ('目的：' + item.intent + '\n') : '') + (item.summary || item.preview || item.tool || ''))}">复制摘要</button>
              </div>
              ${previewHtml}
              ${similarCount > 1 ? `<p class="similar-hint">另有 ${similarCount - 1} 条同类待批</p>` : ''}
            </div>
          </article>
          <div class="action-dock stack">
            <div class="action-row">
              <button type="button" class="btn soft-danger" data-act="deny">拒绝</button>
              <button type="button" class="btn ok" data-act="allow">放行</button>
            </div>
            ${similarBtns ? `<div class="action-row">${similarBtns}</div>` : ''}
          </div>
        </div>`
    }
    const listSummary = (item.intent ? ('目的：' + item.intent + '\n') : '') + (item.summary || item.preview || '')
    return `
      <article class="item clickable ${item.isDanger ? 'danger' : ''}" style="--i:${index}" data-id="${esc(item.id)}">
        <div class="item-index">
          <span class="num">${String(index + 1).padStart(2, '0')}</span>
          <span class="ring" style="--p:${pct}"></span>
        </div>
        <div class="item-body">
          <div class="item-top">
            <h3 class="item-title">${esc(title)}</h3>
            ${item.isDanger ? '<span class="chip danger">高风险</span>' : '<span class="chip">待审</span>'}
          </div>
          <div class="item-summary">${esc(listSummary)}</div>
          <div class="item-meta">
            <span class="tool-tag">${esc(item.tool || '—')}</span>
            <span class="sep">${esc(fmtRemain(item.remainingSecs))}</span>
          </div>
        </div>
      </article>`
  }

  function approvalSortMode() {
    return localStorage.getItem(SORT_KEY) || 'time'
  }
  function approvalFilterState() {
    try { return JSON.parse(localStorage.getItem(FILTER_KEY) || '{}') } catch (_) { return {} }
  }
  function filterApprovals(list) {
    const f = approvalFilterState()
    const q = String(f.q || '').trim().toLowerCase()
    let out = list || []
    if (f.danger === '1') out = out.filter((x) => x.isDanger)
    if (f.urgent === '1') out = out.filter((x) => (x.remainingSecs | 0) > 0 && (x.remainingSecs | 0) <= 120)
    if (f.source) out = out.filter((x) => String(x.source || '').toLowerCase() === f.source)
    if (q) {
      out = out.filter((x) => {
        const blob = [x.tool, x.server, x.intent, x.summary, x.preview, x.source].join(' ').toLowerCase()
        return blob.includes(q)
      })
    }
    return out
  }

  function paintApprovalsList(list, focusId, silent, similarCount) {
    const box = document.getElementById('list')
    if (!box) return
    const Extra = window.TNWebExtra || {}
    const filtered = filterApprovals(list)
    const sorted = Extra.sortApprovals ? Extra.sortApprovals(filtered, approvalSortMode()) : filtered
    const countEl = document.getElementById('page-count')
    if (countEl) countEl.textContent = String(sorted.length)
    if (focusId) {
      const item = (list || []).find((x) => x.id === focusId)
      if (!item) {
        setTopPage('审批详情', '#/approvals')
        box.innerHTML = emptyState('该项已结束', '可能已处理或超时。', EMPTY_APPROVAL_ART) +
          '<button type="button" class="btn ghost block" data-go="#/approvals" style="margin-top:12px">返回列表</button>'
        box.querySelector('[data-go]')?.addEventListener('click', () => { location.hash = '#/approvals' })
        return
      }
      setTopPage('审批详情', '#/approvals')
      box.innerHTML = approvalItem(item, true, 0, similarCount || 1)
      bindApprovalActions(box, item.id)
      box.querySelectorAll('[data-copy-preview]').forEach((btn) => {
        btn.onclick = async () => {
          const t = btn.dataset.copyPreview || ''
          try {
            await navigator.clipboard.writeText(t)
            toast('已复制摘要')
          } catch (_) { toast('复制失败') }
        }
      })
      return
    }
    if (!sorted.length) {
      box.innerHTML = emptyState(
        (list || []).length ? '无匹配结果' : '暂无待审批',
        (list || []).length ? '试试清空筛选或换个关键词。' : '需要确认的操作会出现在这里。',
        EMPTY_APPROVAL_ART,
      )
      return
    }
    const f = approvalFilterState()
    const sources = [...new Set((list || []).map((x) => x.source).filter(Boolean))]
    const groups = Extra.groupSimilar ? Extra.groupSimilar(sorted) : []
    const batchBar = groups.length ? `
      <div class="batch-bar">
        <span>发现 ${groups.length} 组同类待批</span>
        <button type="button" class="btn ghost sm" id="btn-batch-allow">同类全部放行</button>
        <button type="button" class="btn soft-danger sm" id="btn-batch-deny">同类全部拒绝</button>
      </div>` : ''
    const sortBar = `
      <div class="filter-bar">
        <input id="ap-q" placeholder="搜索工具 / 目的 / 服务器" value="${esc(f.q || '')}" />
      </div>
      <div class="sort-bar">
        <button type="button" class="chip-btn ${approvalSortMode() === 'time' ? 'on' : ''}" data-sort="time">剩余时间</button>
        <button type="button" class="chip-btn ${approvalSortMode() === 'danger' ? 'on' : ''}" data-sort="danger">风险优先</button>
        <button type="button" class="chip-btn ${f.danger === '1' ? 'on' : ''}" data-filter="danger">仅高风险</button>
        <button type="button" class="chip-btn ${f.urgent === '1' ? 'on' : ''}" data-filter="urgent">将超时</button>
        ${sources.map((s) => `<button type="button" class="chip-btn ${f.source === s ? 'on' : ''}" data-source="${esc(s)}">${esc(s)}</button>`).join('')}
        <button type="button" class="btn ghost sm" data-go="#/history">历史</button>
      </div>`
    // 列表较长时窗口化渲染，减少首屏 DOM
    const WIN = 40
    const slice = sorted.length > WIN ? sorted.slice(0, WIN) : sorted
    const moreHint = sorted.length > WIN
      ? `<p class="swipe-hint">已显示前 ${WIN} 条（共 ${sorted.length}），可用筛选缩小范围</p>`
      : '<p class="swipe-hint">左右滑动卡片：右滑放行 · 左滑拒绝</p>'
    box.innerHTML = `${sortBar}${batchBar}<div class="queue ${silent ? 'silent' : ''}">${slice.map((item, i) => approvalItem(item, false, i)).join('')}</div>
      ${moreHint}`
    const saveFilter = (patch) => {
      const next = { ...approvalFilterState(), ...patch }
      localStorage.setItem(FILTER_KEY, JSON.stringify(next))
      paintApprovalsList(cache.approvals, '', true)
    }
    const qEl = document.getElementById('ap-q')
    if (qEl) {
      let t = null
      qEl.oninput = () => {
        clearTimeout(t)
        t = setTimeout(() => saveFilter({ q: qEl.value.trim() }), 220)
      }
    }
    box.querySelectorAll('[data-sort]').forEach((btn) => {
      btn.onclick = () => {
        localStorage.setItem(SORT_KEY, btn.dataset.sort)
        paintApprovalsList(cache.approvals, '', true)
      }
    })
    box.querySelectorAll('[data-filter]').forEach((btn) => {
      btn.onclick = () => {
        const key = btn.dataset.filter
        const cur = approvalFilterState()
        saveFilter({ [key]: cur[key] === '1' ? '' : '1' })
      }
    })
    box.querySelectorAll('[data-source]').forEach((btn) => {
      btn.onclick = () => {
        const cur = approvalFilterState()
        saveFilter({ source: cur.source === btn.dataset.source ? '' : btn.dataset.source })
      }
    })
    box.querySelectorAll('[data-go]').forEach((el) => {
      el.onclick = () => { location.hash = el.dataset.go }
    })
    const runBatch = async (allow) => {
      const ids = groups.flat().map((x) => x.id)
      if (!ids.length) return
      const sheet = await openSheet({
        title: allow ? `同类放行 ${ids.length} 项？` : `同类拒绝 ${ids.length} 项？`,
        body: allow ? '将处理列表中全部同类待批。' : '可填写统一拒绝原因。',
        confirmLabel: allow ? '全部放行' : '全部拒绝',
        danger: !allow,
        input: allow ? null : { label: '拒绝原因', placeholder: '可选批注', value: '' },
      })
      if (!sheet.ok) return
      try {
        const res = await resolveApprovals(ids, allow, sheet.value || '')
        toast(`已处理 ${res.resolved || ids.length} 项`)
        await renderApprovals('', { silent: true })
      } catch (e) { toast(e.message || '处理失败') }
    }
    const ba = document.getElementById('btn-batch-allow')
    const bd = document.getElementById('btn-batch-deny')
    if (ba) ba.onclick = () => runBatch(true)
    if (bd) bd.onclick = () => runBatch(false)
    box.querySelectorAll('.item[data-id]').forEach((el) => {
      const id = el.dataset.id
      el.onclick = () => { location.hash = '#/approvals/' + id }
      if (Extra.bindSwipe) {
        Extra.bindSwipe(el, {
          onAllow: async () => {
            try {
              await resolveApprovals([id], true, '')
              toast('已放行')
              await renderApprovals('', { silent: true })
            } catch (e) { toast(e.message || '失败') }
          },
          onDeny: async () => {
            const sheet = await openSheet({
              title: '拒绝？',
              body: '可填写原因。',
              confirmLabel: '拒绝',
              danger: true,
              input: { label: '拒绝原因', placeholder: '可选批注', value: '' },
            })
            if (!sheet.ok) return
            try {
              await resolveApprovals([id], false, sheet.value || '')
              toast('已拒绝')
              await renderApprovals('', { silent: true })
            } catch (e) { toast(e.message || '失败') }
          },
        })
      }
    })
  }

  async function renderApprovals(focusId, opts = {}) {
    const silent = !!opts.silent
    setTopPage(focusId ? '审批详情' : '审批', focusId ? '#/approvals' : '')
    if (!silent) {
      main.innerHTML = `${pageIntro(focusId ? '审批详情' : '审批', focusId ? '正在打开深链目标…' : '与桌面同一队列，放行即执行', '—')}<div id="list">${skel(3)}</div>`
    }
    await ensurePreview()
    let list
    try {
      list = await api('/api/web/approvals')
    } catch (e) {
      if (!silent) {
        main.innerHTML = `${pageIntro('审批', '加载失败', '—')}<div id="list">${emptyState('加载失败', e.message || '请重试', EMPTY_APPROVAL_ART)}
          <button type="button" class="btn primary block" id="btn-retry-ap" style="margin-top:12px">重新加载</button></div>`
        document.getElementById('btn-retry-ap').onclick = () => renderApprovals(focusId, { silent: false })
      }
      throw e
    }
    cache.approvals = list
    listFp.approvals = fingerprint(list, (x) => x.id + ':' + (x.remainingSecs | 0))
    counts.approvals = list.length
    setBadge(badgeApprovals, counts.approvals)
    if (silent && !document.getElementById('list')) {
      main.innerHTML = `${pageIntro('审批', '与桌面同一队列，放行即执行', list.length)}<div id="list"></div>`
    } else if (!silent) {
      const intro = document.querySelector('.page-intro .lead')
      if (intro && !focusId) intro.textContent = '与桌面同一队列，放行即执行'
    }
    let similarCount = 1
    if (focusId) {
      try {
        const sim = await api('/api/web/approvals/' + encodeURIComponent(focusId) + '/similar')
        similarCount = (sim.ids || []).length || 1
      } catch (_) { similarCount = 1 }
    }
    paintApprovalsList(list, focusId, silent, similarCount)
    markSynced()
  }

  async function resolveApprovals(ids, allow, reason) {
    if (vaultLocked) {
      toast('本机已锁定，请先在桌面解锁')
      throw new Error('本机已锁定')
    }
    if (ids.length === 1) {
      await api('/api/web/approvals/' + encodeURIComponent(ids[0]) + '/resolve', {
        method: 'POST',
        body: JSON.stringify({ allow, reason: reason || '' }),
      })
      return { resolved: 1, failed: 0 }
    }
    return api('/api/web/approvals', {
      method: 'POST',
      body: JSON.stringify({ ids, allow, reason: reason || '' }),
    })
  }

  function bindApprovalActions(root, focusId) {
    root.querySelectorAll('[data-act]').forEach((btn) => {
      btn.onclick = async (e) => {
        e.stopPropagation()
        const act = btn.dataset.act
        const allow = act.startsWith('allow')
        const similar = act.includes('similar')
        let ids = [focusId]
        if (similar) {
          try {
            const sim = await api('/api/web/approvals/' + encodeURIComponent(focusId) + '/similar')
            ids = sim.ids || [focusId]
          } catch (_) {}
        }
        let rejectReason = '远程审核拒绝'
        const focusItem = (cache.approvals || []).find((x) => x.id === focusId)
        if (allow && focusItem && focusItem.isDanger) {
          const sheet = await openSheet({
            title: '高风险操作确认放行？',
            body: (focusItem.tool || '该操作') + ' 被标记为高风险。请核对意图与范围，并输入「放行」确认。',
            confirmLabel: '确认放行',
            danger: true,
            input: {
              label: '输入「放行」以确认',
              placeholder: '放行',
              value: '',
              requiredExact: '放行',
            },
          })
          if (!sheet.ok) return
        }
        if (allow && ids.length > 1) {
          const sheet = await openSheet({
            title: `同类一并放行 ${ids.length} 条？`,
            body: '将按同一决定处理同工具、目标与摘要的待批项。',
            confirmLabel: '确认放行',
          })
          if (!sheet.ok) return
        }
        if (!allow) {
          const sheet = await openSheet({
            title: similar ? `同类一并拒绝 ${ids.length} 条？` : '拒绝此操作？',
            body: '拒绝后调用方会收到取消结果；可填写批注写入审计。',
            confirmLabel: '确认拒绝',
            danger: true,
            input: {
              label: '拒绝原因',
              placeholder: '例如：范围过大 / 应先只读确认',
              value: '',
            },
          })
          if (!sheet.ok) return
          rejectReason = sheet.value || '远程审核拒绝'
        }
        setLoading(btn, true)
        try {
          const res = await resolveApprovals(ids, allow, allow ? '' : rejectReason)
          const okN = Number(res.resolved) || ids.length
          const fail = Number(res.failed) || 0
          haptic(allow ? 18 : 28)
          toast(fail ? `已处理 ${okN}，失败 ${fail}` : (allow ? `已放行 ${okN} 条` : `已拒绝 ${okN} 条`))
          location.hash = '#/approvals'
          await renderApprovals('')
          await refreshCounts()
        } catch (err) {
          toast(err.message || '操作失败')
          setLoading(btn, false)
        }
      }
    })
  }

  function gateItem(g, detail, index) {
    const pct = remainPct(g.remainingSecs, 1800)
    const vars = detail ? (g.promptVars || []).map((v) => `
      <div class="field">
        <label>${esc(v.label || v.key)}${v.required ? ' *' : ''}</label>
        <input data-var="${esc(v.key)}" value="${esc(v.value || '')}" />
      </div>`).join('') : ''
    if (detail) {
      return `
        <div class="detail-screen">
          <div class="detail-kpi">
            <div class="kpi"><strong>${esc(fmtRemain(g.remainingSecs))}</strong><span>剩余</span></div>
            <div class="kpi"><strong>${esc(g.stageName || '阶段')}</strong><span>阶段</span></div>
            <div class="kpi"><strong>${esc(g.taskName || '任务')}</strong><span>任务</span></div>
          </div>
          <article class="item detail" data-run="${esc(g.runId)}">
            <div class="item-body">
              <div class="item-top">
                <h3 class="item-title">${esc(g.pipelineName || '流水线')}</h3>
                <span class="chip warn">卡点</span>
              </div>
              <div class="item-summary">${esc(g.message || '请人工确认后继续')}</div>
              ${vars ? `<div class="var-grid">${vars}</div>` : ''}
            </div>
          </article>
          <div class="action-dock">
            <button type="button" class="btn soft-danger" data-act="deny">拒绝</button>
            <button type="button" class="btn ok" data-act="allow">继续</button>
          </div>
        </div>`
    }
    return `
      <article class="item clickable" style="--i:${index}" data-run="${esc(g.runId)}">
        <div class="item-index">
          <span class="num">${String(index + 1).padStart(2, '0')}</span>
          <span class="ring" style="--p:${pct}"></span>
        </div>
        <div class="item-body">
          <div class="item-top">
            <h3 class="item-title">${esc(g.pipelineName || '流水线')}</h3>
            <span class="chip warn">卡点</span>
          </div>
          <div class="item-summary">${esc(g.message || '请人工确认后继续')}</div>
          <div class="item-meta">
            <span>${esc(g.stageName || '阶段')}</span>
            <span class="sep">${esc(fmtRemain(g.remainingSecs))}</span>
          </div>
        </div>
      </article>`
  }

  function paintGatesList(list, focusId, silent) {
    const box = document.getElementById('list')
    if (!box) return
    const countEl = document.getElementById('page-count')
    if (countEl) countEl.textContent = String(list.length)
    if (!list.length) {
      box.innerHTML = emptyState('暂无卡点', '流水线等待确认时会出现在这里。', EMPTY_GATE_ART)
      return
    }
    if (focusId) {
      const g = list.find((x) => x.runId === focusId)
      setTopPage('卡点详情', '#/gates')
      if (!g) {
        box.innerHTML = emptyState('该卡点已结束', '可能已确认或超时。', EMPTY_GATE_ART)
        return
      }
      const ctx = (g.run && window.TNWebExtra && window.TNWebExtra.renderGateRunContext)
        ? window.TNWebExtra.renderGateRunContext(g.run) : ''
      box.innerHTML = `${gateItem(g, true, 0)}${ctx}`
      bindGateActions(box)
      return
    }
    box.innerHTML = `<div class="queue ${silent ? 'silent' : ''}">${list.map((g, i) => gateItem(g, false, i)).join('')}</div>`
    box.querySelectorAll('.item[data-run]').forEach((el) => {
      el.onclick = () => { location.hash = '#/gates/' + el.dataset.run }
    })
  }

  async function renderGates(focusId, opts = {}) {
    const silent = !!opts.silent
    setTopPage(focusId ? '卡点详情' : '卡点', focusId ? '#/gates' : '')
    if (!silent) {
      main.innerHTML = `${pageIntro(focusId ? '卡点详情' : '卡点', focusId ? '正在打开深链目标…' : '流水线人工确认，可填写变量后继续', '—')}<div id="list">${skel(2)}</div>`
    }
    let list
    try {
      list = await api('/api/web/gates')
    } catch (e) {
      if (!silent) {
        main.innerHTML = `${pageIntro('卡点', '加载失败', '—')}<div id="list">${emptyState('加载失败', e.message || '请重试', EMPTY_GATE_ART)}
          <button type="button" class="btn primary block" id="btn-retry-gate" style="margin-top:12px">重新加载</button></div>`
        document.getElementById('btn-retry-gate').onclick = () => renderGates(focusId, { silent: false })
      }
      throw e
    }
    if (focusId) {
      try {
        const detail = await api('/api/web/gates/' + encodeURIComponent(focusId))
        list = list.map((g) => g.runId === focusId ? { ...g, ...detail } : g)
        if (!list.find((g) => g.runId === focusId)) list = [detail, ...list]
      } catch (_) { /* keep list */ }
    }
    cache.gates = list
    listFp.gates = fingerprint(list, (x) => x.runId + ':' + (x.remainingSecs | 0))
    counts.gates = list.length
    setBadge(badgeGates, counts.gates)
    if (silent && !document.getElementById('list')) {
      main.innerHTML = `${pageIntro('卡点', '流水线人工确认，可填写变量后继续', list.length)}<div id="list"></div>`
    }
    paintGatesList(list, focusId, silent)
    markSynced()
  }

  function bindGateActions(root) {
    root.querySelectorAll('[data-act]').forEach((btn) => {
      btn.onclick = async (e) => {
        e.stopPropagation()
        if (vaultLocked) { toast('本机已锁定，请先在桌面解锁'); return }
        const runId = root.querySelector('[data-run]')?.dataset.run
        const allow = btn.dataset.act === 'allow'
        const vars = {}
        root.querySelectorAll('[data-var]').forEach((inp) => { vars[inp.dataset.var] = inp.value })
        let rejectReason = '远程审核拒绝继续'
        if (!allow) {
          const sheet = await openSheet({
            title: '拒绝继续？',
            body: '流水线将按拒绝结果结束当前等待；可填写批注。',
            confirmLabel: '确认拒绝',
            danger: true,
            input: {
              label: '拒绝原因',
              placeholder: '例如：变量未确认 / 时机不对',
              value: '',
            },
          })
          if (!sheet.ok) return
          rejectReason = sheet.value || '远程审核拒绝继续'
        }
        setLoading(btn, true)
        try {
          await api('/api/web/gates/' + encodeURIComponent(runId) + '/resolve', {
            method: 'POST',
            body: JSON.stringify({ allow, reason: allow ? '' : rejectReason, vars: allow ? vars : {} }),
          })
          haptic(allow ? 18 : 28)
          toast(allow ? '已继续' : '已拒绝')
          location.hash = '#/gates'
          await renderGates('')
          await refreshCounts()
        } catch (err) {
          toast(err.message || '操作失败')
          setLoading(btn, false)
        }
      }
    })
  }

  function accountBack() {
    return ''
  }

  async function renderAccount(section) {
    const page = section || ''
    if (page === 'notify') { await renderAccountNotify(); return }
    if (page === 'security') { await renderAccountSecurity(); return }
    if (page === 'sessions') { await renderAccountSessions(); return }
    if (page === 'appearance') { await renderAccountAppearance(); return }
    if (page === 'homescreen') { await renderAccountHomescreen(); return }
    if (page) {
      location.hash = '#/account'
      return
    }
    setTopPage('我的')
    const initial = (me.displayName || me.username || '?').trim().charAt(0).toUpperCase()
    const UX = window.TNWebUX || {}
    const standalone = !!(UX.isStandalone && UX.isStandalone())
    main.innerHTML = `
      <div class="profile">
        <section class="profile-card">
          <div class="profile-top">
            <div class="avatar">${esc(initial)}</div>
            <div>
              <div class="profile-name">${esc(me.displayName || me.username)}</div>
              <div class="profile-id">@${esc(me.username)}</div>
            </div>
          </div>
        </section>

        <nav class="menu-list" aria-label="设置">
          <button type="button" class="menu-item" data-go="#/account/notify">
            <span class="menu-copy"><strong>通知</strong><em>地址、签名与投递状态</em></span>
            <span class="menu-chevron" aria-hidden="true">›</span>
          </button>
          <button type="button" class="menu-item" data-go="#/account/security">
            <span class="menu-copy"><strong>安全</strong><em>密码与通行密钥</em></span>
            <span class="menu-chevron" aria-hidden="true">›</span>
          </button>
          <button type="button" class="menu-item" data-go="#/account/sessions">
            <span class="menu-copy"><strong>登录会话</strong><em>设备摘要与踢下线</em></span>
            <span class="menu-chevron" aria-hidden="true">›</span>
          </button>
          <button type="button" class="menu-item" data-go="#/account/appearance">
            <span class="menu-copy"><strong>主题</strong><em id="theme-label">${esc(themeLabel())}</em></span>
            <span class="menu-chevron" aria-hidden="true">›</span>
          </button>
          <button type="button" class="menu-item" data-go="#/account/homescreen">
            <span class="menu-copy"><strong>主屏幕</strong><em>${standalone ? '已从主屏幕打开' : '安装、推送与缓存'}</em></span>
            <span class="menu-chevron" aria-hidden="true">›</span>
          </button>
        </nav>

        <section class="profile-card danger-zone">
          <button type="button" class="btn soft-danger block" id="btn-logout">退出登录</button>
        </section>
      </div>`
    main.querySelectorAll('[data-go]').forEach((el) => {
      el.onclick = () => { location.hash = el.dataset.go }
    })
    document.getElementById('btn-logout').onclick = async () => {
      const sheet = await openSheet({
        title: '退出登录？',
        body: '退出后需重新验证身份。',
        confirmLabel: '退出',
        danger: true,
      })
      if (!sheet.ok) return
      rememberReturn()
      await api('/api/web/logout', { method: 'POST', body: '{}' })
      location.hash = '#/login'
      renderLogin('')
    }
  }

  async function renderAccountHomescreen() {
    setTopPage('主屏幕', '#/account')
    const UX = window.TNWebUX || {}
    const standalone = !!(UX.isStandalone && UX.isStandalone())
    const canInstall = !!(UX.canInstallPWA && UX.canInstallPWA())
    const iosGuide = !!(UX.needsIOSInstallGuide && UX.needsIOSInstallGuide())
    let pushOn = false
    try { pushOn = localStorage.getItem('tn-web-push') === '1' } catch (_) { pushOn = false }
    const offline = readOfflineDigest()
    const offlineHint = offline
      ? `<p class="setting-desc">最近缓存：待审批 ${offline.approvals || 0} · 卡点 ${offline.gates || 0}${offline.at ? ' · ' + esc(shortTime(new Date(offline.at).toISOString())) : ''}（仅供离线参考）</p>`
      : '<p class="setting-desc">暂无离线摘要。</p>'
    main.innerHTML = `
      <div class="profile">
        <section class="profile-card" id="pwa-card">
          <h3 class="profile-card-title">安装</h3>
          ${standalone ? '<p class="setting-desc">已从主屏幕打开。</p>' : ''}
          ${canInstall ? '<button type="button" class="btn primary block" id="btn-pwa">添加到主屏幕</button>' : ''}
          ${iosGuide ? `<div class="pwa-ios-guide">
            <p class="setting-desc">请用浏览器菜单：<strong>分享</strong> → <strong>添加到主屏幕</strong>。</p>
          </div>` : ''}
          ${!standalone && !canInstall && !iosGuide ? '<p class="setting-desc">可在支持的浏览器中添加到主屏幕，获得更接近 App 的体验。</p>' : ''}
          <button type="button" class="btn ghost block" id="btn-copy-origin" style="margin-top:10px">复制本机访问地址</button>
        </section>
        <section class="profile-card">
          <h3 class="profile-card-title">浏览器推送</h3>
          <label class="check"><input type="checkbox" id="push-toggle" ${pushOn ? 'checked' : ''}/> 后台提醒</label>
          <p class="setting-desc">与通知地址相互独立。请在本机打开的页面里开启；已装到主屏幕的，请从主屏幕再开一次。</p>
          <button type="button" class="btn ghost block" id="btn-test-push" style="margin-top:10px">发送测试推送</button>
        </section>
        <section class="profile-card">
          <h3 class="profile-card-title">离线缓存</h3>
          ${offlineHint}
          <button type="button" class="btn ghost block" id="btn-clear-pwa">清除离线缓存</button>
        </section>
      </div>`
    const pwaBtn = document.getElementById('btn-pwa')
    if (pwaBtn && UX.installPWA) pwaBtn.onclick = () => UX.installPWA()
    const pushToggle = document.getElementById('push-toggle')
    if (pushToggle && UX.enablePush) {
      UX.pushStatus && UX.pushStatus().then((on) => { pushToggle.checked = !!on }).catch(() => {})
      pushToggle.onchange = async () => {
        try {
          if (pushToggle.checked) {
            await UX.enablePush()
            toast('已开启浏览器推送')
          } else {
            await UX.disablePush()
            toast('已关闭浏览器推送')
          }
        } catch (e) {
          pushToggle.checked = !pushToggle.checked
          toast(e.message || '操作失败')
        }
      }
    }
    const testPush = document.getElementById('btn-test-push')
    if (testPush) {
      testPush.onclick = async () => {
        try {
          if (UX.enablePush && !(await (UX.pushStatus ? UX.pushStatus() : Promise.resolve(false)))) {
            await UX.enablePush()
            if (pushToggle) pushToggle.checked = true
          }
          await api('/api/web/push/test', { method: 'POST', body: '{}' })
          toast('测试推送已发送，请查看系统通知')
        } catch (e) {
          toast(e.message || '发送失败')
        }
      }
    }
    const copyBtn = document.getElementById('btn-copy-origin')
    if (copyBtn) {
      copyBtn.onclick = async () => {
        const link = (publicOrigin || location.origin || '').replace(/\/$/, '') || location.origin
        try {
          await navigator.clipboard.writeText(link)
          toast('已复制：' + link)
        } catch (_) {
          toast(link)
        }
      }
    }
    const clearBtn = document.getElementById('btn-clear-pwa')
    if (clearBtn && UX.clearSiteData) {
      clearBtn.onclick = async () => {
        const sheet = await openSheet({
          title: '清除离线缓存？',
          body: '将卸载本机 Service Worker 并清空缓存，下次打开会重新下载界面。',
          confirmLabel: '清除',
          danger: true,
        })
        if (!sheet.ok) return
        await UX.clearSiteData()
        toast('已清除，即将刷新')
        setTimeout(() => location.reload(), 500)
      }
    }
  }

  function applyThemeMode(next) {
    localStorage.setItem('tn-web-theme', next)
    const dark = next === 'dark' || (next === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches)
    document.documentElement.classList.toggle('dark', dark)
    document.documentElement.classList.toggle('light', !dark)
    const color = themeColor(dark)
    const meta = document.querySelector('meta[name="theme-color"]')
    if (meta) meta.setAttribute('content', color)
    // 同步 manifest 观感（已安装时状态栏）
    try {
      const m = document.querySelector('link[rel="manifest"]')
      if (m) m.href = '/manifest.webmanifest?theme=' + (dark ? 'dark' : 'light')
    } catch (_) { /* ignore */ }
    refreshThemeControls()
  }

  async function renderAccountAppearance() {
    setTopPage('主题', '#/account')
    const cur = themeMode()
    const opts = [
      { id: 'dark', label: '深色', desc: '深色背景，适合夜间' },
      { id: 'light', label: '浅色', desc: '浅色背景，适合明亮环境' },
      { id: 'system', label: '跟随系统', desc: '与设备外观保持一致' },
    ]
    main.innerHTML = `
      <div class="profile">
        <section class="profile-card">
          <h3 class="profile-card-title">外观</h3>
          <p class="setting-desc">选择界面主题，立即生效并保存在本机。</p>
          <div class="theme-options" role="radiogroup" aria-label="主题">
            ${opts.map((o) => `
              <button type="button" class="theme-option ${cur === o.id ? 'on' : ''}" data-theme="${o.id}" role="radio" aria-checked="${cur === o.id}">
                <span class="theme-option-ico" aria-hidden="true">${themeIconSvgFor(o.id)}</span>
                <span class="theme-option-copy">
                  <strong>${esc(o.label)}</strong>
                  <em>${esc(o.desc)}</em>
                </span>
                <span class="theme-option-check" aria-hidden="true">${cur === o.id ? '✓' : ''}</span>
              </button>`).join('')}
          </div>
        </section>
      </div>`
    main.querySelectorAll('[data-theme]').forEach((btn) => {
      btn.onclick = () => {
        applyThemeMode(btn.dataset.theme)
        toast(themeLabel())
        renderAccountAppearance()
      }
    })
  }

  function themeIconSvgFor(mode) {
    if (mode === 'light') {
      return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>`
    }
    if (mode === 'system') {
      return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/></svg>`
    }
    return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 14.5A8.5 8.5 0 1110.5 3 7 7 0 0021 14.5z"/></svg>`
  }

  async function renderAccountNotify() {
    setTopPage('通知', '#/account')
    const fmt = me.notifyFormat === 'bot' ? 'bot' : 'json'
    const SECRET_MASK = '••••••••'
    const hasSecret = !!me.hasWebhookSecret
    let logFilter = 'all'
    try { logFilter = localStorage.getItem(NOTIFY_LOG_FILTER_KEY) || 'all' } catch (_) { logFilter = 'all' }
    let logHtml = '<p class="setting-desc">暂无投递记录</p>'
    try {
      const logs = await api('/api/web/me/notify-log')
      const all = logs || []
      const filtered = all.filter((d) => {
        if (logFilter === 'ok') return !!d.ok
        if (logFilter === 'fail') return !d.ok
        if (logFilter === 'test') return d.kind === 'test'
        return true
      })
      if (all.length) {
        logHtml = `
          <div class="sort-bar">
            <button type="button" class="chip-btn ${logFilter === 'all' ? 'on' : ''}" data-logf="all">全部</button>
            <button type="button" class="chip-btn ${logFilter === 'ok' ? 'on' : ''}" data-logf="ok">成功</button>
            <button type="button" class="chip-btn ${logFilter === 'fail' ? 'on' : ''}" data-logf="fail">失败</button>
            <button type="button" class="chip-btn ${logFilter === 'test' ? 'on' : ''}" data-logf="test">测试</button>
          </div>
          ${filtered.length ? `<ul class="sess-list">${filtered.slice(0, 12).map((d) => `
            <li class="${d.ok ? '' : 'current'}">
              <div>
                <strong>${d.ok ? '成功' : '失败'} · ${esc(d.kind || '—')}</strong>
                <span>${esc(shortTime(d.at))}${d.urlHost ? ' · ' + esc(d.urlHost) : ''}</span>
                ${d.error ? `<span class="ua">${esc(d.error)}</span>` : ''}
              </div>
            </li>`).join('')}</ul>` : '<p class="setting-desc">当前筛选下无记录</p>'}`
      }
    } catch (_) { /* ignore */ }
    main.innerHTML = `
      <div class="profile">
        <section class="profile-card">
          <div class="field">
            <label for="webhook">通知地址</label>
            <input id="webhook" value="${esc(me.webhookUrl || '')}" placeholder="https://… Webhook 地址" />
          </div>
          <div class="field">
            <label for="notify-fmt">通知格式</label>
            <select id="notify-fmt">
              <option value="json" ${fmt === 'json' ? 'selected' : ''}>通用 JSON</option>
              <option value="bot" ${fmt === 'bot' ? 'selected' : ''}>飞书</option>
            </select>
          </div>
          <p class="setting-desc">选「飞书」时按群机器人文本格式推送；通用 JSON 适合自定义接收端。</p>
          <div class="field">
            <label for="webhook-secret">签名密钥</label>
            <input id="webhook-secret" type="password" autocomplete="new-password"
              value="${hasSecret ? SECRET_MASK : ''}"
              placeholder="${hasSecret ? '' : '开启签名校验时填写；可留空'}" />
          </div>
          <p class="setting-desc">填写后推送会附带 timestamp 与 sign，用于签名校验。已保存时显示为黑点，重新输入即可覆盖。</p>
          <label class="check"><input type="checkbox" id="notify-a" ${me.notifyOnApproval ? 'checked' : ''}/> 审批入队通知</label>
          <label class="check"><input type="checkbox" id="notify-g" ${me.notifyOnGate ? 'checked' : ''}/> 卡点通知</label>
          <button type="button" class="btn primary block" id="btn-save-notify">保存</button>
          <button type="button" class="btn ghost block" id="btn-test-notify" style="margin-top:10px">发送测试通知</button>
          <div class="err" id="notify-err"></div>
        </section>
        <section class="profile-card">
          <h3 class="profile-card-title">最近投递</h3>
          ${logHtml}
        </section>
      </div>`
    const secretInput = document.getElementById('webhook-secret')
    if (secretInput && hasSecret) {
      let touched = false
      secretInput.addEventListener('focus', () => {
        if (!touched && secretInput.value === SECRET_MASK) {
          secretInput.value = ''
          touched = true
        }
      })
      secretInput.addEventListener('input', () => { touched = true })
      secretInput.addEventListener('blur', () => {
        if (!secretInput.value.trim() && hasSecret) {
          secretInput.value = SECRET_MASK
          touched = false
        }
      })
    }
    document.getElementById('btn-save-notify').onclick = async () => {
      const errEl = document.getElementById('notify-err')
      const btn = document.getElementById('btn-save-notify')
      errEl.textContent = ''
      setLoading(btn, true)
      try {
        const secretVal = document.getElementById('webhook-secret').value
        const unchangedMask = hasSecret && secretVal === SECRET_MASK
        const body = {
          webhookUrl: document.getElementById('webhook').value.trim(),
          notifyFormat: document.getElementById('notify-fmt').value,
          notifyOnApproval: document.getElementById('notify-a').checked,
          notifyOnGate: document.getElementById('notify-g').checked,
        }
        if (secretVal.trim() && !unchangedMask) body.webhookSecret = secretVal.trim()
        const out = await api('/api/web/me', {
          method: 'PATCH',
          body: JSON.stringify(body),
        })
        me = out.user || out
        setAuthedChrome(me)
        toast('通知设置已保存')
        setLoading(btn, false)
        renderAccountNotify()
      } catch (e) {
        errEl.textContent = e.message || '保存失败'
        setLoading(btn, false)
      }
    }
    main.querySelectorAll('[data-logf]').forEach((btn) => {
      btn.onclick = () => {
        try { localStorage.setItem(NOTIFY_LOG_FILTER_KEY, btn.dataset.logf) } catch (_) { /* ignore */ }
        renderAccountNotify()
      }
    })
    document.getElementById('btn-test-notify').onclick = async () => {
      const errEl = document.getElementById('notify-err')
      const btn = document.getElementById('btn-test-notify')
      errEl.textContent = ''
      setLoading(btn, true)
      try {
        await api('/api/web/me/notify-test', { method: 'POST', body: '{}' })
        toast('测试通知已发送')
        setLoading(btn, false)
        await renderAccountNotify()
      } catch (e) {
        const msg = e.message || '发送失败'
        toast(msg)
        setLoading(btn, false)
        await renderAccountNotify()
        const again = document.getElementById('notify-err')
        if (again) again.textContent = msg
      }
    }
  }

  async function renderAccountSecurity() {
    setTopPage('安全', '#/account')
    let passkeys = []
    try { passkeys = await api('/api/web/webauthn/credentials') } catch (_) { passkeys = [] }
    const policy = requirePasskey
      ? '<p class="setting-desc warn-text">桌面已开启强制通行密钥：已登记密钥的账号须用通行密钥登录。</p>'
      : ''
    main.innerHTML = `
      <div class="profile">
        ${policy}
        <section class="profile-card">
          <h3 class="profile-card-title">修改密码</h3>
          <p class="setting-desc">更新后将踢掉其它登录会话，当前设备保持登录。</p>
          <div class="field"><label>当前密码</label><input id="pw-cur" type="password" autocomplete="current-password" /></div>
          <div class="field"><label>新密码</label><input id="pw-new" type="password" autocomplete="new-password" /></div>
          <button type="button" class="btn primary block" id="btn-save-pw">更新密码</button>
          <div class="err" id="sec-err"></div>
        </section>
        <section class="profile-card">
          <h3 class="profile-card-title">通行密钥</h3>
          <p class="setting-desc">登记后可免填用户名登录。若旧密钥无法自动登录，请删除后重新登记。</p>
          <ul class="sess-list" id="passkey-list">${passkeys.length ? passkeys.map((p) => `
            <li>
              <div><strong>${esc(p.name || '通行密钥')}</strong><span>${esc(p.id).slice(0, 18)}…</span></div>
              <button type="button" class="btn ghost sm" data-del-passkey="${esc(p.id)}">删除</button>
            </li>`).join('') : '<li class="empty">尚未登记</li>'}
          </ul>
          <button type="button" class="btn ghost block" id="btn-reg-passkey">登记通行密钥</button>
        </section>
      </div>`
    document.getElementById('btn-save-pw').onclick = async () => {
      const errEl = document.getElementById('sec-err')
      const btn = document.getElementById('btn-save-pw')
      const cur = document.getElementById('pw-cur').value
      const nw = document.getElementById('pw-new').value
      errEl.textContent = ''
      if (!nw) { errEl.textContent = '请填写新密码'; return }
      setLoading(btn, true)
      try {
        const out = await api('/api/web/me', {
          method: 'PATCH',
          body: JSON.stringify({ currentPassword: cur, newPassword: nw }),
        })
        me = out.user || out
        document.getElementById('pw-cur').value = ''
        document.getElementById('pw-new').value = ''
        const n = out.sessionsRevoked || 0
        toast(n > 0 ? `密码已更新，已踢掉 ${n} 个其它会话` : '密码已更新')
        setLoading(btn, false)
      } catch (e) {
        errEl.textContent = e.message || '更新失败'
        setLoading(btn, false)
      }
    }
    main.querySelectorAll('[data-del-passkey]').forEach((btn) => {
      btn.onclick = async () => {
        const sheet = await openSheet({
          title: '删除通行密钥？',
          body: '删除后需重新登记才能用该密钥登录。',
          confirmLabel: '删除',
          danger: true,
        })
        if (!sheet.ok) return
        try {
          await api('/api/web/webauthn/credentials/' + encodeURIComponent(btn.dataset.delPasskey), { method: 'DELETE' })
          toast('已删除')
          await renderAccountSecurity()
        } catch (e) { toast(e.message || '删除失败') }
      }
    })
    document.getElementById('btn-reg-passkey').onclick = async () => {
      const errEl = document.getElementById('sec-err')
      const btn = document.getElementById('btn-reg-passkey')
      errEl.textContent = ''
      if (!window.PublicKeyCredential) { errEl.textContent = '当前浏览器不支持通行密钥'; return }
      setLoading(btn, true)
      try {
        const begin = await api('/api/web/webauthn/register/begin', { method: 'POST', body: '{}' })
        const publicKey = begin.publicKey || begin
        const cred = await navigator.credentials.create({ publicKey: revivePublicKeyOptions(publicKey) })
        await api('/api/web/webauthn/register/finish', { method: 'POST', body: JSON.stringify(credentialToJSON(cred)) })
        me = await api('/api/web/me')
        setAuthedChrome(me)
        toast('通行密钥已登记，下次可免用户名登录')
        await renderAccountSecurity()
      } catch (e) {
        errEl.textContent = e.message || '登记失败'
        setLoading(btn, false)
      }
    }
  }

  function summarizeUA(ua) {
    const s = String(ua || '')
    if (!s) return '未知设备'
    let browser = '浏览器'
    if (/Edg\//i.test(s)) browser = 'Edge'
    else if (/Chrome\//i.test(s) && !/Chromium/i.test(s)) browser = 'Chrome'
    else if (/Safari\//i.test(s) && !/Chrome/i.test(s)) browser = 'Safari'
    else if (/Firefox\//i.test(s)) browser = 'Firefox'
    let device = '本机'
    if (/iPhone|iPad|Android/i.test(s)) device = '手机'
    else if (/Mobile/i.test(s)) device = '手机'
    else device = '电脑'
    return `${browser} · ${device}`
  }

  async function renderAccountSessions() {
    setTopPage('登录会话', '#/account')
    let sessions = []
    try { sessions = await api('/api/web/sessions') } catch (_) { sessions = [] }
    const others = sessions.filter((s) => !s.current).length
    main.innerHTML = `
      <div class="profile">
        <section class="profile-card">
          <p class="setting-desc">当前共 ${sessions.length} 个会话${others ? `，其中 ${others} 个可踢下线` : ''}。</p>
          <ul class="sess-list">${sessions.map((s) => `
            <li class="${s.current ? 'current' : ''}">
              <div>
                <strong>${esc(summarizeUA(s.userAgent || s.device || s.fingerprint))}${s.current ? ' · 当前' : ''}</strong>
                <span>${esc(s.remoteIp || '—')} · ${esc(shortTime(s.lastSeenAt))}</span>
              </div>
              ${s.current ? '' : `<button type="button" class="btn ghost sm" data-revoke="${esc(s.id)}">吊销</button>`}
            </li>`).join('') || '<li class="empty">暂无其它会话</li>'}
          </ul>
          <button type="button" class="btn soft-danger block" id="btn-revoke-others" ${others ? '' : 'disabled'}>踢掉其它全部</button>
        </section>
      </div>`
    document.getElementById('btn-revoke-others').onclick = async () => {
      const sheet = await openSheet({
        title: '踢掉其它会话？',
        body: '其它设备或浏览器将立即退出，需重新登录。',
        confirmLabel: '确认踢下线',
        danger: true,
      })
      if (!sheet.ok) return
      try {
        const res = await api('/api/web/sessions', { method: 'POST', body: JSON.stringify({ action: 'revoke_others' }) })
        toast(`已踢掉 ${res.revoked || 0} 个会话`)
        await renderAccount('sessions')
      } catch (e) { toast(e.message || '操作失败') }
    }
    main.querySelectorAll('[data-revoke]').forEach((btn) => {
      btn.onclick = async () => {
        try {
          await api('/api/web/sessions/' + encodeURIComponent(btn.dataset.revoke), { method: 'DELETE' })
          toast('已吊销')
          await renderAccount('sessions')
        } catch (e) { toast(e.message || '操作失败') }
      }
    })
  }

  async function refreshCounts() {
    if (!me) return
    try {
      const [a, g] = await Promise.all([api('/api/web/approvals'), api('/api/web/gates')])
      cache.approvals = a || []
      cache.gates = g || []
      counts.approvals = cache.approvals.length
      counts.gates = cache.gates.length
      setBadge(badgeApprovals, counts.approvals)
      setBadge(badgeGates, counts.gates)
      return { a: cache.approvals, g: cache.gates }
    } catch (_) {
      return null
    }
  }

  async function syncVaultLock() {
    if (!me) return
    try {
      const ov = await api('/api/web/overview')
      if (typeof ov.vaultLocked === 'boolean') setLockBanner(ov.vaultLocked)
      else if (typeof ov.locked === 'boolean') setLockBanner(ov.locked)
      if (typeof ov.requirePasskey === 'boolean') requirePasskey = ov.requirePasskey
      if (ov.publicOrigin) publicOrigin = ov.publicOrigin
      if (typeof ov.pendingApprovals === 'number') {
        counts.approvals = ov.pendingApprovals
        setBadge(badgeApprovals, counts.approvals)
      }
      if (typeof ov.pendingGates === 'number') {
        counts.gates = ov.pendingGates
        setBadge(badgeGates, counts.gates)
      }
    } catch (_) { /* ignore */ }
  }

  function applyVaultStatusPayload(data) {
    if (!data || typeof data !== 'object') return
    if (typeof data.vaultLocked === 'boolean') setLockBanner(data.vaultLocked)
    else if (typeof data.locked === 'boolean') setLockBanner(data.locked)
    else if (typeof data.unlocked === 'boolean') setLockBanner(!data.unlocked)
  }

  async function silentRefresh() {
    if (!me) return
    const { name, id } = parseRoute()
    try {
      if (name === 'overview') {
        await renderOverview({ silent: true })
        return
      }
      // 非概览页也要同步锁定态，避免桌面解锁后仍显示锁定
      const lockSync = syncVaultLock()
      if (name !== 'approvals' && name !== 'gates') {
        await Promise.all([refreshCounts(), lockSync])
        return
      }
      await lockSync
      if (name === 'approvals') {
        const list = await api('/api/web/approvals')
        const fp = fingerprint(list, (x) => x.id + ':' + Math.floor((x.remainingSecs || 0) / 5))
        counts.approvals = list.length
        setBadge(badgeApprovals, counts.approvals)
        const countEl = document.getElementById('page-count')
        if (countEl) countEl.textContent = String(list.length)
        if (!id && fp !== listFp.approvals) {
          listFp.approvals = fingerprint(list, (x) => x.id + ':' + (x.remainingSecs | 0))
          cache.approvals = list
          paintApprovalsList(list, '', true)
        } else {
          listFp.approvals = fingerprint(list, (x) => x.id + ':' + (x.remainingSecs | 0))
          cache.approvals = list
          if (id && !list.find((x) => x.id === id)) {
            await renderApprovals(id, { silent: true })
          }
        }
      } else {
        const list = await api('/api/web/gates')
        const fp = fingerprint(list, (x) => x.runId + ':' + Math.floor((x.remainingSecs || 0) / 5))
        counts.gates = list.length
        setBadge(badgeGates, counts.gates)
        const countEl = document.getElementById('page-count')
        if (countEl) countEl.textContent = String(list.length)
        if (!id && fp !== listFp.gates) {
          listFp.gates = fingerprint(list, (x) => x.runId + ':' + (x.remainingSecs | 0))
          cache.gates = list
          paintGatesList(list, '', true)
        } else {
          listFp.gates = fingerprint(list, (x) => x.runId + ':' + (x.remainingSecs | 0))
          cache.gates = list
          if (id && !list.find((x) => x.runId === id)) {
            await renderGates(id, { silent: true })
          }
        }
      }
    } catch (_) { /* ignore */ }
  }

  async function render(opts = {}) {
    const { name, id } = parseRoute()
    const animate = !opts.silent
    if (!me) { renderLogin(''); return }
    setAuthedChrome(me)
    if (animate && !reducedMotion()) {
      main.classList.remove('is-enter')
      void main.offsetWidth
      main.classList.add('is-enter')
    }
    try {
      if (name === 'gates') await renderGates(id, opts)
      else if (name === 'account') await renderAccount(id)
      else if (name === 'approvals') await renderApprovals(id, opts)
      else if (name === 'audit' && window.TNWebExtra) await window.TNWebExtra.renderAudit(opts)
      else if (name === 'history' && window.TNWebExtra) await window.TNWebExtra.renderHistory()
      else if (name === 'runs' && window.TNWebExtra) await window.TNWebExtra.renderRuns(id)
      else if (name === 'login') { location.hash = '#/overview'; await renderOverview(opts) }
      else await renderOverview(opts)
    } catch (e) {
      if (e.status === 401) { me = null; renderLogin(''); return }
      main.innerHTML = `<div class="err">${esc(e.message || '加载失败')}</div>`
    }
  }

  async function navigateRender() {
    if (navigating) return
    navigating = true
    try {
      await render({ silent: false })
    } finally {
      navigating = false
    }
  }

  function stopRealtime() {
    clearInterval(pollTimer)
    pollTimer = null
    if (sse) {
      try { sse.close() } catch (_) {}
      sse = null
    }
  }

  function startRealtime() {
    stopRealtime()
    sseState = 'connecting'
    syncStatusBar()
    pollTimer = setInterval(() => { silentRefresh().catch(() => {}) }, 30000)
    if (!navigator.onLine) setConnBanner(true)
    if (typeof EventSource === 'undefined') {
      sseState = 'closed'
      syncStatusBar()
      return
    }
    try {
      sse = new EventSource('/api/web/events')
      const onPush = () => { markSynced(); silentRefresh().catch(() => {}) }
      sse.addEventListener('approval:queued', onPush)
      sse.addEventListener('approval:resolved', onPush)
      sse.addEventListener('pipeline:gate', onPush)
      sse.addEventListener('pipeline:finished', onPush)
      sse.addEventListener('vault:status', (ev) => {
        try { applyVaultStatusPayload(JSON.parse(ev.data || '{}')) } catch (_) { /* ignore */ }
        markSynced()
      })
      sse.addEventListener('ping', (ev) => {
        try { applyVaultStatusPayload(JSON.parse(ev.data || '{}')) } catch (_) { /* ignore */ }
      })
      sse.onopen = () => { sseState = 'open'; setConnBanner(false); syncStatusBar() }
      sse.onerror = () => {
        sseState = 'closed'
        syncStatusBar()
      }
    } catch (_) { /* ignore */ }
  }

  async function boot() {
    try {
      me = await api('/api/web/me')
      setAuthedChrome(me)
      try {
        const ov = await api('/api/web/overview')
        setLockBanner(ov.vaultLocked)
        if (typeof ov.requirePasskey === 'boolean') requirePasskey = ov.requirePasskey
        publicOrigin = ov.publicOrigin || ''
        counts.approvals = ov.pendingApprovals || 0
        counts.gates = ov.pendingGates || 0
        markSynced()
      } catch (_) {
        await refreshCounts()
      }
      const ret = consumeReturn()
      if (ret) {
        // replaceState 避免触发 hashchange 造成二次渲染
        history.replaceState(null, '', ret)
      } else if (!location.hash || location.hash === '#/login') {
        history.replaceState(null, '', '#/overview')
      }
      await render({ silent: false })
      startRealtime()
    } catch (_) {
      me = null
      renderLogin('')
    }
  }

  async function refreshCurrent() {
    haptic(10)
    markSynced()
    await render({ silent: true })
  }

  window.TNWeb = {
    api, esc, shortTime, decisionLabel, pageIntro, skel, toast, setTopPage, openSheet, setLoading,
    emptyState, haptic, refreshCurrent,
    main, get me() { return me },
  }

  tabbar.querySelectorAll('.dock-item').forEach((b) => {
    b.onclick = () => { location.hash = '#/' + b.dataset.route }
  })
  window.addEventListener('hashchange', () => { navigateRender().catch(() => {}) })
  window.addEventListener('resize', syncTabIndicator)
  window.addEventListener('online', () => {
    setConnBanner(false)
    if (me) {
      startRealtime()
      silentRefresh().catch(() => {})
      toast('网络已恢复')
    }
  })
  window.addEventListener('offline', () => {
    setConnBanner(true)
    sseState = 'closed'
    syncStatusBar()
    const d = readOfflineDigest()
    if (d) {
      toast(`离线中 · 上次待审 ${d.approvals || 0} / 卡点 ${d.gates || 0}`)
    }
  })
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState !== 'visible' || !me) return
    const { name } = parseRoute()
    if (name === 'approvals' || name === 'gates' || name === 'overview') {
      // 打开队列页时刷新角标；读完仍按真实计数显示
      syncAppBadge()
      silentRefresh().catch(() => {})
    }
  })
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
    const mode = localStorage.getItem('tn-web-theme') || 'system'
    if (mode !== 'system') return
    const dark = window.matchMedia('(prefers-color-scheme: dark)').matches
    document.documentElement.classList.toggle('dark', dark)
    document.documentElement.classList.toggle('light', !dark)
  })
  boot()
})()
