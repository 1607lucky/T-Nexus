// 终端配色预设置的解析。
//
// xterm 的 theme 是一组固定字段的扁平对象；预设只做「按 id 取表、取不到退回首项」。
// 单独一层是为了让调用方（终端组件、主题应用）只依赖「给我一份 theme」，
// 不必知道预设表长什么样、也不该自己去 find。

import { TERMINAL_PRESETS } from './terminal'

/**
 * 按 id 取终端配色预设
 * @param {string} id 预设 id
 * @returns {object} 预设（含 id / label / theme）
 */
export function getTerminalPreset(id) {
  return TERMINAL_PRESETS.find((p) => p.id === id) || TERMINAL_PRESETS[0]
}

/**
 * 直接取 theme 对象（xterm 构造函数用）
 * @param {string} preset 预设 id
 * @returns {object} xterm theme
 */
export function terminalThemeForPreset(preset) {
  return getTerminalPreset(preset).theme
}
