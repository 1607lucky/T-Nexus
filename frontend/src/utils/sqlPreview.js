// 审批预览的统一入口：把「工具 + 原文」判成 SQL / Shell / 纯文本三种形态。
//
// 这是一层策略选择（Strategy）：三种形态各自有格式化与高亮实现，调用方只认
// {kind, html, plain}。判型顺序有讲究——先看是不是 DB 工具且像 SQL，再按工具名
// 决定 shell，最后兜底纯文本，这样未知工具永远不会被误当命令高亮。

import { escapeHtml } from './preview/escape'
import { formatSQL, highlightSQL, isDBTool, looksLikeSQL } from './preview/sql'
import {
  breakShellOperators,
  formatShell,
  highlightShell,
  indentShellLines,
  unwrapShellRunner,
} from './preview/shell'

/**
 * 审批预览：DB SQL / Shell 命令 → 格式化 + 高亮；其它纯文本转义
 * @param {string} tool 工具名
 * @param {string} text 调用原文
 * @returns {{kind: 'empty'|'sql'|'shell'|'text', html: string, plain: string}} 预览结果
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
    const unwrapped = oneLine ? unwrapShellRunner(oneLine) : null
    if (unwrapped) {
      return shellRunnerPreview(unwrapped)
    }
    const plain = formatShell(raw)
    return { kind: 'shell', html: highlightShell(plain), plain }
  }
  return { kind: 'text', html: escapeHtml(raw), plain: raw }
}

/**
 * 外层 runner 包裹的脚本：runner 与引号各占一行，内层缩进后单独高亮。
 * 复制出来的文本仍是合法的一行命令（引号闭合、内层只加了空白）。
 * @param {{runner: string, quote: string, body: string}} unwrapped 拆包结果
 * @returns {{kind: string, html: string, plain: string}} 预览结果
 */
function shellRunnerPreview({ runner, quote, body }) {
  const indented = indentShellLines(breakShellOperators(body))
  const plain = `${runner} ${quote}\n${indented}\n${quote}`
  const html = [
    highlightShell(runner),
    `<span class="sh-string">${escapeHtml(quote)}</span>`,
    highlightShell(indented),
    `<span class="sh-string">${escapeHtml(quote)}</span>`,
  ].join('\n')
  return { kind: 'shell', html, plain }
}

export { formatSQL, highlightSQL, isDBTool, looksLikeSQL } from './preview/sql'
export { formatShell, highlightShell, isShellTool } from './preview/shell'
export { escapeHtml } from './preview/escape'
