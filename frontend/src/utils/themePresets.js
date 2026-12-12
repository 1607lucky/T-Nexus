// 主题预设的统一出口。
//
// 原来一个文件里塞了四类东西：色板数据、终端预设数据、字体登记、颜色运算。
// 它们改动理由完全不同（加一个主题 / 加一种字体 / 改混色算法），所以拆到 theme/ 下：
//
//   theme/accents.js        UI 强调色板（纯数据）
//   theme/terminal.js       终端配色预设（纯数据）
//   theme/colorMix.js       hex 归一 / 拆通道 / 混色（纯算术）
//   theme/fonts.js          字体登记与解析（内置 + 系统字体兜底）
//   theme/accent.js         强调色解析与 Element Plus 变量落盘
//   theme/terminalTheme.js  终端主题按 id 取表
//
// 本文件只做 re-export，保持既有 `from '../utils/themePresets'` 不受影响。

export { UI_ACCENTS } from './theme/accents'
export { TERMINAL_PRESETS } from './theme/terminal'
export { normalizeHex, parseHex, toHex, mixHex } from './theme/colorMix'
export {
  UI_FALLBACK,
  TERM_FALLBACK,
  UI_FONTS,
  TERMINAL_FONTS,
  systemFontId,
  isSystemFontId,
  systemFontFamily,
  makeSystemUiFont,
  makeSystemTerminalFont,
  getUiFont,
  getTerminalFont,
  mergeUiFontOptions,
  mergeTerminalFontOptions,
} from './theme/fonts'
export {
  isCustomUiAccent,
  buildAccentFromHex,
  resolveAccentBg,
  buildAccentDesignTokens,
  getUiAccent,
  collectUiAccentPredefineColors,
  applyElementPrimaryCssVars,
} from './theme/accent'
export { getTerminalPreset, terminalThemeForPreset } from './theme/terminalTheme'
