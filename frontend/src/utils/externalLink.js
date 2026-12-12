import { BrowserOpenURL } from '../../wailsjs/runtime/runtime'

/**
 * 判断链接是否可交给系统浏览器打开。
 * 只放行 http/https/mailto：对话内容不可信，不能让 file:/javascript: 之流漏进系统。
 * @param {string} raw 原始链接
 * @returns {boolean}
 */
export function isExternalLink(raw) {
  const url = String(raw || '').trim()
  if (!url) return false
  return /^(https?:|mailto:)/i.test(url)
}

/**
 * 接管一次链接点击：外链交给系统浏览器，一律不在 WebView 内导航。
 * WebView 默认把 <a href> 当窗口内跳转，点一下整个应用就被目标网址顶掉。
 * @param {MouseEvent} event 点击事件
 * @param {HTMLAnchorElement} anchor 命中的链接
 * @returns {void}
 */
function handleAnchorClick(event, anchor) {
  const href = String(anchor.getAttribute('href') || '').trim()
  // 页内锚点（脚注、目录）放行，交给浏览器自己跳，别把长文档的目录点废
  if (href.startsWith('#')) return
  event.preventDefault()
  if (!isExternalLink(href)) return
  try {
    BrowserOpenURL(href)
  } catch {
    /* 运行时不可用时静默忽略，不阻断其余交互 */
  }
}

/**
 * 全局兜底：应用里任何 <a href> 都不在 WebView 内导航。
 * 用捕获阶段挂在 document 上，v-html 生成的链接（对话气泡、审核意见）都能覆盖，
 * 组件里不必再各自监听，避免同一次点击被处理两遍。
 * @returns {void}
 */
export function installExternalLinkGuard() {
  if (typeof document === 'undefined') return
  document.addEventListener('click', (event) => {
    if (event.defaultPrevented) return
    const anchor = event.target?.closest?.('a[href]')
    if (!anchor) return
    handleAnchorClick(event, anchor)
  }, true)
  // 中键点击走 auxclick，不拦同样会把整页顶掉
  document.addEventListener('auxclick', (event) => {
    if (event.button !== 1 || event.defaultPrevented) return
    const anchor = event.target?.closest?.('a[href]')
    if (!anchor) return
    handleAnchorClick(event, anchor)
  }, true)
}
