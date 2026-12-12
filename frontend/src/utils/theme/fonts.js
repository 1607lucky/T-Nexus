// 字体登记与解析：内置字库、系统字体兜底、下拉选项合并。
//
// 字体标识有两种：内置 id（如 'jetbrains'）与系统字体（'sys:<family>'）。
// 解析函数必须把两种都认下来——用户换了机器、系统里没有那个字体时，
// 仍要给出一个能渲染的 CSS font-family，而不是空白。

/** UI 字体兜底链：中文优先落 PingFang / 雅黑 */
export const UI_FALLBACK =
  'system-ui, -apple-system, "Segoe UI", Roboto, "PingFang SC", "Microsoft YaHei", sans-serif'

/** 终端字体兜底链 */
export const TERM_FALLBACK = 'Consolas, "Courier New", monospace'

/** 内置 UI 字体 */
export const UI_FONTS = [
  { id: 'system', label: '系统默认', value: UI_FALLBACK },
  { id: 'segoe', label: 'Segoe UI', value: '"Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif' },
  { id: 'yahei', label: '微软雅黑', value: '"Microsoft YaHei", "PingFang SC", "Segoe UI", sans-serif' },
  { id: 'pingfang', label: '苹方 / 冬青黑', value: '"PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif' },
  { id: 'noto', label: 'Noto Sans', value: '"Noto Sans SC", "Noto Sans", "Segoe UI", sans-serif' },
]

/** 内置终端（等宽）字体 */
export const TERMINAL_FONTS = [
  { id: 'consolas', label: 'Consolas', value: 'Consolas, "Courier New", monospace' },
  { id: 'cascadia', label: 'Cascadia Code', value: '"Cascadia Code", "Cascadia Mono", Consolas, monospace' },
  { id: 'jetbrains', label: 'JetBrains Mono', value: '"JetBrains Mono", Consolas, monospace' },
  { id: 'fira', label: 'Fira Code', value: '"Fira Code", Consolas, monospace' },
  { id: 'source-code', label: 'Source Code Pro', value: '"Source Code Pro", Consolas, monospace' },
  { id: 'sarasa', label: '等距更纱 / 雅黑 Mono', value: '"Sarasa Mono SC", "Microsoft YaHei Mono", Consolas, monospace' },
  { id: 'courier', label: 'Courier New', value: '"Courier New", Courier, monospace' },
]

/**
 * 系统字体的标识
 * @param {string} family 字体族名
 * @returns {string} sys:<family>
 */
export function systemFontId(family) {
  return `sys:${family}`
}

/**
 * 是否为系统字体标识
 * @param {string} id 标识
 * @returns {boolean}
 */
export function isSystemFontId(id) {
  return typeof id === 'string' && id.startsWith('sys:')
}

/**
 * 从标识取回字体族名
 * @param {string} id 标识
 * @returns {string} 族名；非系统标识给空串
 */
export function systemFontFamily(id) {
  if (!isSystemFontId(id)) return ''
  return id.slice(4)
}

/**
 * 加引号并清掉内嵌引号，避免 font-family 被截断
 * @param {string} name 族名
 * @returns {string} "Family"
 */
function quoteFamily(name) {
  const n = String(name || '').replace(/"/g, '')
  return `"${n}"`
}

/**
 * 系统 UI 字体选项
 * @param {string} family 族名
 * @returns {{id: string, label: string, value: string, system: boolean}}
 */
export function makeSystemUiFont(family) {
  return { id: systemFontId(family), label: family, value: `${quoteFamily(family)}, ${UI_FALLBACK}`, system: true }
}

/**
 * 系统终端字体选项
 * @param {string} family 族名
 * @returns {{id: string, label: string, value: string, system: boolean}}
 */
export function makeSystemTerminalFont(family) {
  return { id: systemFontId(family), label: family, value: `${quoteFamily(family)}, ${TERM_FALLBACK}`, system: true }
}

/**
 * 按标识解析 UI 字体：内置 → 系统标识 → 当作族名兜底 → 默认
 * @param {string} id 标识
 * @returns {object} 字体选项
 */
export function getUiFont(id) {
  const found = UI_FONTS.find((f) => f.id === id)
  if (found) return found
  if (isSystemFontId(id)) return makeSystemUiFont(systemFontFamily(id))
  if (id) return makeSystemUiFont(id)
  return UI_FONTS[0]
}

/**
 * 按标识解析终端字体（同 UI 的兜底顺序）
 * @param {string} id 标识
 * @returns {object} 字体选项
 */
export function getTerminalFont(id) {
  const found = TERMINAL_FONTS.find((f) => f.id === id)
  if (found) return found
  if (isSystemFontId(id)) return makeSystemTerminalFont(systemFontFamily(id))
  if (id) return makeSystemTerminalFont(id)
  return TERMINAL_FONTS[0]
}

/**
 * 合并系统 UI 字体到下拉项（去重，内置在前）
 * @param {Array<{family?: string, Family?: string}>} systemFonts 后端列出的系统字体
 * @returns {Array<object>} 下拉项
 */
export function mergeUiFontOptions(systemFonts = []) {
  const seen = new Set(UI_FONTS.map((f) => f.id))
  const extras = []
  for (const f of systemFonts) {
    const family = f?.family || f?.Family
    if (!family) continue
    const item = makeSystemUiFont(family)
    if (seen.has(item.id)) continue
    seen.add(item.id)
    extras.push(item)
  }
  return [...UI_FONTS, ...extras]
}

/**
 * 合并系统终端字体：等宽字体排在其它系统字体之前，方便找
 * @param {Array<{family?: string, mono?: boolean, Family?: string, Mono?: boolean}>} systemFonts 系统字体
 * @returns {Array<object>} 下拉项
 */
export function mergeTerminalFontOptions(systemFonts = []) {
  const seen = new Set(TERMINAL_FONTS.map((f) => f.id))
  const mono = []
  const other = []
  for (const f of systemFonts) {
    const family = f?.family || f?.Family
    if (!family) continue
    const item = makeSystemTerminalFont(family)
    if (seen.has(item.id)) continue
    seen.add(item.id)
    if (f.mono || f.Mono) mono.push(item)
    else other.push(item)
  }
  return [...TERMINAL_FONTS, ...mono, ...other]
}
