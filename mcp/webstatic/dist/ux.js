/* 远程审核 UX：下拉刷新 / PWA / 键盘安全区 / SW 更新 / 推送 */
(() => {
  let deferredPrompt = null
  let ptrBound = false
  let swReg = null
  let pushEnabled = false

  function isStandalone() {
    try {
      return window.matchMedia('(display-mode: standalone)').matches ||
        window.matchMedia('(display-mode: fullscreen)').matches ||
        window.navigator.standalone === true
    } catch (_) {
      return false
    }
  }

  function isIOS() {
    return /iPhone|iPad|iPod/i.test(navigator.userAgent) ||
      (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
  }

  window.addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault()
    deferredPrompt = e
  })

  function canInstallPWA() {
    if (isStandalone()) return false
    return !!deferredPrompt
  }

  function needsIOSInstallGuide() {
    return !isStandalone() && isIOS()
  }

  async function installPWA() {
    if (!deferredPrompt) return false
    deferredPrompt.prompt()
    const choice = await deferredPrompt.userChoice
    deferredPrompt = null
    if (window.TNWeb && window.TNWeb.toast) {
      window.TNWeb.toast(choice.outcome === 'accepted' ? '已添加' : '已取消')
    }
    return choice.outcome === 'accepted'
  }

  function bindPullToRefresh() {
    if (ptrBound) return
    const stage = document.getElementById('main')
    const shell = document.getElementById('app')
    if (!stage || !shell) return
    ptrBound = true
    let startY = 0
    let pulling = false
    let armed = false
    const hint = document.createElement('div')
    hint.className = 'ptr-hint'
    hint.textContent = '下拉刷新'
    stage.prepend(hint)

    const reset = () => {
      pulling = false
      armed = false
      hint.classList.remove('show', 'refreshing')
      hint.textContent = '下拉刷新'
    }

    stage.addEventListener('touchstart', (e) => {
      if (stage.scrollTop > 2) return
      if (!shell.classList.contains('is-authed')) return
      startY = e.touches[0].clientY
      pulling = true
    }, { passive: true })

    stage.addEventListener('touchmove', (e) => {
      if (!pulling) return
      const dy = e.touches[0].clientY - startY
      if (dy > 28 && stage.scrollTop <= 0) {
        armed = dy > 64
        hint.classList.add('show')
        hint.textContent = armed ? '松开刷新' : '下拉刷新'
      } else {
        hint.classList.remove('show')
        armed = false
      }
    }, { passive: true })

    stage.addEventListener('touchend', async () => {
      if (!pulling) return
      const go = armed
      pulling = false
      armed = false
      if (!go) {
        hint.classList.remove('show')
        return
      }
      hint.classList.add('show', 'refreshing')
      hint.textContent = '刷新中…'
      try {
        if (window.TNWeb && window.TNWeb.refreshCurrent) await window.TNWeb.refreshCurrent()
      } finally {
        setTimeout(reset, 420)
      }
    })
  }

  function bindKeyboardInset() {
    const shell = document.getElementById('app')
    if (!shell || !window.visualViewport) return
    const vv = window.visualViewport
    const sync = () => {
      const gap = Math.max(0, window.innerHeight - vv.height - vv.offsetTop)
      shell.classList.toggle('kb-open', gap > 120)
    }
    vv.addEventListener('resize', sync)
    vv.addEventListener('scroll', sync)
  }

  function showUpdateToast(reg) {
    if (!window.TNWeb || !window.TNWeb.toast) return
    const bar = document.createElement('div')
    bar.className = 'sw-update'
    bar.innerHTML = '<span>有新版本可用</span><button type="button" class="btn sm ok">刷新</button>'
    document.body.appendChild(bar)
    requestAnimationFrame(() => bar.classList.add('show'))
    bar.querySelector('button').onclick = () => {
      if (reg.waiting) reg.waiting.postMessage({ type: 'SKIP_WAITING' })
      setTimeout(() => location.reload(), 200)
    }
  }

  function registerSW() {
    if (!('serviceWorker' in navigator)) return
    window.addEventListener('load', async () => {
      try {
        swReg = await navigator.serviceWorker.register('/sw.js')
        if (swReg.waiting) showUpdateToast(swReg)
        swReg.addEventListener('updatefound', () => {
          const neo = swReg.installing
          if (!neo) return
          neo.addEventListener('statechange', () => {
            if (neo.state === 'installed' && navigator.serviceWorker.controller) {
              showUpdateToast(swReg)
            }
          })
        })
        navigator.serviceWorker.addEventListener('controllerchange', () => {
          // 新 SW 接管后刷新一次
        })
        navigator.serviceWorker.addEventListener('message', (ev) => {
          const data = ev.data || {}
          if (data.type === 'NAVIGATE' && data.url) {
            location.href = data.url
          }
        })
      } catch (_) { /* ignore */ }
    })
  }

  function urlBase64ToUint8Array(base64String) {
    const padding = '='.repeat((4 - (base64String.length % 4)) % 4)
    const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/')
    const raw = atob(base64)
    const out = new Uint8Array(raw.length)
    for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i)
    return out
  }

  async function enablePush() {
    if (!window.isSecureContext) {
      throw new Error('推送需要安全连接（HTTPS 或本机）')
    }
    if (!('Notification' in window) || !('serviceWorker' in navigator) || !('PushManager' in window)) {
      throw new Error('当前环境不支持浏览器推送（部分系统需从主屏幕打开后再开）')
    }
    const perm = await Notification.requestPermission()
    if (perm !== 'granted') throw new Error('未授予通知权限')
    if (!swReg) {
      try { swReg = await navigator.serviceWorker.register('/sw.js') } catch (_) { /* ignore */ }
    }
    const reg = swReg || await navigator.serviceWorker.ready
    await navigator.serviceWorker.ready
    const vapid = await (window.TNWeb ? window.TNWeb.api('/api/web/push/vapid') : fetch('/api/web/push/vapid').then((r) => r.json()))
    const key = vapid.publicKey
    if (!key) throw new Error('推送公钥不可用')
    const appKey = urlBase64ToUint8Array(key)
    let sub = await reg.pushManager.getSubscription()
    // 已有订阅但与当前 VAPID 不一致时重建，避免静默投递失败
    if (sub) {
      try {
        const cur = sub.options && sub.options.applicationServerKey
        if (cur) {
          const a = new Uint8Array(cur)
          let same = a.length === appKey.length
          if (same) {
            for (let i = 0; i < a.length; i++) {
              if (a[i] !== appKey[i]) { same = false; break }
            }
          }
          if (!same) {
            await sub.unsubscribe().catch(() => {})
            sub = null
          }
        }
      } catch (_) { /* ignore */ }
    }
    if (!sub) {
      sub = await reg.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: appKey,
      })
    }
    const json = sub.toJSON()
    if (!json.endpoint || !json.keys || !json.keys.p256dh || !json.keys.auth) {
      throw new Error('订阅信息不完整，请重试')
    }
    await window.TNWeb.api('/api/web/push/subscribe', {
      method: 'POST',
      body: JSON.stringify({
        endpoint: json.endpoint,
        keys: { p256dh: json.keys.p256dh, auth: json.keys.auth },
      }),
    })
    pushEnabled = true
    try { localStorage.setItem('tn-web-push', '1') } catch (_) { /* ignore */ }
    return true
  }

  async function disablePush() {
    const reg = swReg || (await navigator.serviceWorker.ready.catch(() => null))
    if (!reg) return
    const sub = await reg.pushManager.getSubscription()
    if (sub) {
      const json = sub.toJSON()
      try {
        await window.TNWeb.api('/api/web/push/subscribe', {
          method: 'DELETE',
          body: JSON.stringify({
            endpoint: json.endpoint,
            keys: { p256dh: (json.keys && json.keys.p256dh) || '', auth: (json.keys && json.keys.auth) || '' },
          }),
        })
      } catch (_) { /* ignore */ }
      await sub.unsubscribe().catch(() => {})
    }
    pushEnabled = false
    try { localStorage.setItem('tn-web-push', '0') } catch (_) { /* ignore */ }
  }

  async function pushStatus() {
    try {
      if (!('serviceWorker' in navigator) || !('PushManager' in window)) return false
      const reg = await navigator.serviceWorker.ready
      const sub = await reg.pushManager.getSubscription()
      pushEnabled = !!sub
      return pushEnabled
    } catch (_) {
      return false
    }
  }

  async function clearSiteData() {
    try {
      if ('serviceWorker' in navigator) {
        const regs = await navigator.serviceWorker.getRegistrations()
        await Promise.all(regs.map((r) => r.unregister()))
      }
      if (window.caches) {
        const keys = await caches.keys()
        await Promise.all(keys.map((k) => caches.delete(k)))
      }
      try {
        localStorage.removeItem('tn-web-push')
      } catch (_) { /* ignore */ }
    } catch (_) { /* ignore */ }
  }

  function applyStandaloneClass() {
    document.documentElement.classList.toggle('is-standalone', isStandalone())
  }

  function init() {
    applyStandaloneClass()
    bindPullToRefresh()
    bindKeyboardInset()
    registerSW()
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init)
  } else {
    init()
  }

  window.TNWebUX = {
    canInstallPWA, installPWA, needsIOSInstallGuide, isStandalone,
    enablePush, disablePush, pushStatus, clearSiteData,
  }
})()
