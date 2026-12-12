// HTML 转义：高亮输出要拼进 v-html，所有来自调用方的字符都必须先过这里。
// SQL 与 Shell 两条高亮路径共用同一份，避免两处各写一套转义规则后漏掉某个字符。

/**
 * 转义 & < > "
 * @param {string} s 原始文本
 * @returns {string} 可安全拼进 HTML 的文本
 */
export function escapeHtml(s) {
  return String(s)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}
