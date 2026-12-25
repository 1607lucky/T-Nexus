// 强调色（accent）的解析与主题令牌派生。
//
// 三件事必须分开：**可选色板**（accents.js 的静态数据）、**用户选择**（一个 id 或
// 自定义 hex）、**落到 DOM 的变量**（--el-color-primary-* 与 --accent-*）。
// 中间这一层做「id → 色板」「hex → 色板」，最后一层才碰 document 样式。
// 分开后，色板换算可以脱离浏览器单测，只有 applyElementPrimaryCssVars 需要 DOM。

import { mixHex, normalizeHex, parseHex } from './colorMix'
import { UI_ACCENTS } from './accents'

/** 自定义强调色的识别：3 位或 6 位 hex */
export function isCustomUiAccent(id) {
  return typeof id === 'string' && /^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/.test(id.trim())
}

/**
 * 由任意 hex 生成浅色/深色强调色板
 * @param {string} hex 用户挑的颜色
 * @returns {{id: string, label: string, light: object, dark: object}} 与内置色板同结构
 */
export function buildAccentFromHex(hex) {
  const accent = normalizeHex(hex)
  return {
    id: 'custom',
    label: '自定义',
    light: { accent, accentBg: mixHex(accent, '#ffffff', 0.88) },
    dark: {
      accent: mixHex(accent, '#ffffff', 0.28),
      // 仅作回退；实际 DOM 由 resolveAccentBg 生成半透明主题色
      accentBg: mixHex(accent, '#000000', 0.55),
    },
  }
}

/**
 * 深色模式强调底用半透明主题色，避免写死深紫/酒红底看不出主题色
 * @param {string} accentHex 强调色
 * @param {boolean} dark 是否深色
 * @param {string} lightBg 浅色模式下的底色
 * @returns {string} CSS 颜色
 */
export function resolveAccentBg(accentHex, dark, lightBg) {
  if (!dark) return lightBg
  return `color-mix(in srgb, ${accentHex} 22%, transparent)`
}

/**
 * 同步 OpenDesign 令牌（--accent / --accent-soft 等）与用户选择的强调色。
 * design-system.css 里仅为首屏回退值，运行时以此为准。
 * @param {string} accentHex 强调色
 * @param {boolean} dark 是否深色
 * @param {string} lightBg 浅色模式底色
 * @returns {{accent: string, accentStrong: string, accentSoft: string, onAccent: string}} 令牌
 */
export function buildAccentDesignTokens(accentHex, dark, lightBg) {
  const accent = normalizeHex(accentHex || '#3574f0')
  const accentSoft = resolveAccentBg(accent, dark, lightBg)
  const accentStrong = dark ? mixHex(accent, '#ffffff', 0.18) : mixHex(accent, '#000000', 0.15)
  const { r, g, b } = parseHex(accent)
  const luminance = (0.299 * r + 0.587 * g + 0.114 * b) / 255
  const onAccent = dark && luminance > 0.62 ? mixHex(accent, '#000000', 0.78) : '#ffffff'
  return { accent, accentStrong, accentSoft, onAccent }
}

/**
 * 按 id 取色板：自定义 hex 现算，内置 id 查表，未知 id 退回首项
 * @param {string} id 色板 id 或 hex
 * @returns {object} 色板
 */
export function getUiAccent(id) {
  if (isCustomUiAccent(id)) return buildAccentFromHex(id)
  return UI_ACCENTS.find((a) => a.id === id) || UI_ACCENTS[0]
}

/**
 * 调色盘预定义色：各预设浅色强调色
 * @returns {Array<string>} hex 列表
 */
export function collectUiAccentPredefineColors() {
  return UI_ACCENTS.map((a) => a.light.accent)
}

/**
 * 将强调色同步为 Element Plus primary 色阶（按钮/链接悬浮、树选中等依赖这些变量）。
 * 暗色模式需向深色底混色，否则 light-9 会变成近白色，SFTP 文件树选中会刺眼。
 * @param {HTMLElement} root 样式挂载点（一般是 documentElement）
 * @param {string} accentHex 强调色
 * @param {boolean} [dark] 是否深色
 * @returns {void}
 */
export function applyElementPrimaryCssVars(root, accentHex, dark = false) {
  if (!root?.style) return
  const accent = normalizeHex(accentHex || '#3574f0')
  const { r, g, b } = parseHex(accent)
  root.style.setProperty('--el-color-primary', accent)
  root.style.setProperty('--el-color-primary-rgb', `${r}, ${g}, ${b}`)
  if (dark) {
    // 与 JetBrains New UI 暗色底一致：light-* 向 #1e1f22 混，dark-2 向白提亮
    const base = '#1e1f22'
    root.style.setProperty('--el-color-primary-light-3', mixHex(accent, base, 0.3))
    root.style.setProperty('--el-color-primary-light-5', mixHex(accent, base, 0.5))
    root.style.setProperty('--el-color-primary-light-7', mixHex(accent, base, 0.7))
    root.style.setProperty('--el-color-primary-light-8', mixHex(accent, base, 0.8))
    root.style.setProperty('--el-color-primary-light-9', mixHex(accent, base, 0.9))
    root.style.setProperty('--el-color-primary-dark-2', mixHex(accent, '#ffffff', 0.2))
    return
  }
  root.style.setProperty('--el-color-primary-light-3', mixHex(accent, '#ffffff', 0.3))
  root.style.setProperty('--el-color-primary-light-5', mixHex(accent, '#ffffff', 0.5))
  root.style.setProperty('--el-color-primary-light-7', mixHex(accent, '#ffffff', 0.7))
  root.style.setProperty('--el-color-primary-light-8', mixHex(accent, '#ffffff', 0.8))
  root.style.setProperty('--el-color-primary-light-9', mixHex(accent, '#ffffff', 0.9))
  root.style.setProperty('--el-color-primary-dark-2', mixHex(accent, '#000000', 0.2))
}
