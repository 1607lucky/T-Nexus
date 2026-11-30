/* T-Nexus PWA · 分层缓存 / 推送 / 更新 */
const CACHE_SHELL = 'tn-web-shell-v7'
const CACHE_RUNTIME = 'tn-web-runtime-v7'
const SHELL = [
  '/',
  '/index.html',
  '/offline.html',
  '/app.css',
  '/tokens.css',
  '/app.js',
  '/extra.js',
  '/ux.js',
  '/icon.svg',
  '/icon-192.png',
  '/icon-512.png',
  '/icon-180.png',
  '/manifest.webmanifest',
]

self.addEventListener('install', (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(CACHE_SHELL)
    // 逐项预缓存，避免单文件失败拖垮整组
    await Promise.all(SHELL.map(async (url) => {
      try {
        await cache.add(url)
      } catch (_) { /* ignore single miss */ }
    }))
    await self.skipWaiting()
  })())
})

self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    const keep = new Set([CACHE_SHELL, CACHE_RUNTIME])
    const keys = await caches.keys()
    await Promise.all(keys.filter((k) => !keep.has(k)).map((k) => caches.delete(k)))
    await self.clients.claim()
  })())
})

function isShellAsset(path) {
  return path === '/' || path === '/index.html' || path === '/offline.html' ||
    path === '/app.css' || path === '/tokens.css' || path === '/app.js' ||
    path === '/extra.js' || path === '/ux.js' || path === '/manifest.webmanifest' ||
    path.startsWith('/icon')
}

self.addEventListener('fetch', (event) => {
  const req = event.request
  if (req.method !== 'GET') return
  const url = new URL(req.url)
  if (url.origin !== self.location.origin) return
  if (url.pathname.startsWith('/api/')) return

  // 导航：cache-first
  if (isShellAsset(url.pathname)) {
    event.respondWith((async () => {
      const cached = await caches.match(req, { ignoreSearch: true })
      if (cached) {
        // 后台刷新
        fetch(req).then((res) => {
          if (res && res.ok) caches.open(CACHE_SHELL).then((c) => c.put(req, res)).catch(() => {})
        }).catch(() => {})
        return cached
      }
      try {
        const res = await fetch(req)
        if (res && res.ok) {
          const copy = res.clone()
          caches.open(CACHE_SHELL).then((c) => c.put(req, copy)).catch(() => {})
        }
        return res
      } catch (_) {
        if (req.mode === 'navigate') {
          const offline = await caches.match('/offline.html')
          if (offline) return offline
          const index = await caches.match('/index.html')
          if (index) return index
        }
        throw new Error('offline')
      }
    })())
    return
  }

  // 其它静态（如 preview.js）：stale-while-revalidate
  event.respondWith((async () => {
    const cache = await caches.open(CACHE_RUNTIME)
    const cached = await cache.match(req)
    const network = fetch(req).then((res) => {
      if (res && res.ok) cache.put(req, res.clone()).catch(() => {})
      return res
    }).catch(() => null)
    if (cached) {
      network.catch(() => {})
      return cached
    }
    const res = await network
    if (res) return res
    if (req.mode === 'navigate') {
      const offline = await caches.match('/offline.html')
      if (offline) return offline
    }
    throw new Error('offline')
  })())
})

self.addEventListener('message', (event) => {
  const data = event.data || {}
  if (data.type === 'SKIP_WAITING') self.skipWaiting()
})

self.addEventListener('push', (event) => {
  let payload = { title: 'T-Nexus', body: '有新的待办', url: '/#/approvals' }
  try {
    if (event.data) {
      const j = event.data.json()
      payload = { ...payload, ...j }
    }
  } catch (_) {
    try {
      const t = event.data && event.data.text()
      if (t) payload.body = t
    } catch (_) { /* ignore */ }
  }
  event.waitUntil(
    self.registration.showNotification(payload.title || 'T-Nexus', {
      body: payload.body || '',
      icon: '/icon-192.png',
      badge: '/icon-192.png',
      data: { url: payload.url || '/#/approvals' },
      tag: payload.tag || 'tn-web-todo',
      renotify: true,
    }),
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const target = (event.notification.data && event.notification.data.url) || '/#/approvals'
  event.waitUntil((async () => {
    const all = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
    for (const c of all) {
      if ('focus' in c) {
        await c.focus()
        try { c.navigate(target) } catch (_) {
          c.postMessage({ type: 'NAVIGATE', url: target })
        }
        return
      }
    }
    await self.clients.openWindow(target)
  })())
})
