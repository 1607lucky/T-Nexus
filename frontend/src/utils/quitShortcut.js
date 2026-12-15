/**
 * 判断键盘事件是否为全局「退出应用」快捷键（Ctrl+Q / Cmd+Q）。
 * 排除输入法组词态以及 Alt/Shift 组合键，避免误触其它快捷键或文本输入。
 */
export function isQuitShortcut(e) {
  if (!e) return false
  if (e.isComposing || e.keyCode === 229) return false
  if (e.altKey || e.shiftKey) return false
  if (!(e.ctrlKey || e.metaKey)) return false
  return e.key === 'q' || e.key === 'Q'
}
