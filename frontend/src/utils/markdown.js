import { marked } from 'marked'
import DOMPurify from 'dompurify'

marked.setOptions({
  breaks: true,
  gfm: true,
})

// 对话内容会进 v-html：模型输出、远端技能/日志文本都算不可信输入。
// marked 只负责转 HTML，不做安全过滤（javascript: 链接原样保留），
// 所以渲染完必须过 DOMPurify；CSP 只挡外连，挡不住 DOM 级注入。
const PURIFY_CONFIG = {
  USE_PROFILES: { html: true },
  // 代码块工具条上的复制按钮靠这个属性做事件委托
  ADD_ATTR: ['data-md-copy'],
}

// 外链统一加 rel，避免 WebView 里被 opener 反向操纵
DOMPurify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A') {
    node.setAttribute('rel', 'noopener noreferrer')
  }
})

function sanitizeHtml(html) {
  return DOMPurify.sanitize(html, PURIFY_CONFIG)
}

function escapeHtml(text) {
  return String(text || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

/** 去掉 markdown 原文里的裸 HTML，降低 v-html XSS 面。 */
function stripRawHtml(md) {
  return String(md || '').replace(/<\/?[a-zA-Z][^>]*>/g, '')
}

function enhanceMarkdownHtml(html) {
  let out = String(html || '')
  // 代码块：包一层工具条 + 复制按钮（点击由对话页事件委托处理）
  out = out.replace(/<pre><code([^>]*)>([\s\S]*?)<\/code><\/pre>/g, (_, attrs, code) => {
    return `<div class="md-code-wrap"><button type="button" class="md-code-copy" data-md-copy="1">复制</button><pre><code${attrs}>${code}</code></pre></div>`
  })
  // 表格横向滚动
  out = out.replace(/<table>/g, '<div class="md-table-wrap"><table>').replace(/<\/table>/g, '</table></div>')
  // 长链接可断行
  out = out.replace(/<a /g, '<a class="md-link" ')
  return out
}

/**
 * 将 Markdown 转为安全 HTML（供对话气泡 v-html）。
 * @param {string} md
 * @returns {string}
 */
export function renderMarkdown(md) {
  const text = String(md || '')
  if (!text.trim()) return ''
  try {
    const html = marked.parse(stripRawHtml(text), { async: false })
    const raw = typeof html === 'string' ? html : String(html)
    // 顺序：marked 转 HTML → 注入复制按钮/表格包裹 → 消毒（保留 data-md-copy）
    return sanitizeHtml(enhanceMarkdownHtml(raw))
  } catch {
    return escapeHtml(text).replace(/\n/g, '<br>')
  }
}

/**
 * 从 markdown 渲染容器里取出代码块纯文本（复制用）。
 * @param {HTMLElement} btn
 * @returns {string}
 */
export function codeTextFromCopyButton(btn) {
  const wrap = btn?.closest?.('.md-code-wrap')
  const code = wrap?.querySelector?.('code')
  if (!code) return ''
  return code.textContent || ''
}
