/** Shell 终端字号钳制（T-Nexus 无终端，仅供 useTheme 共用） */
export const SHELL_FONT_SIZE_DEFAULT = 13
export const SHELL_FONT_SIZE_MIN = 8
export const SHELL_FONT_SIZE_MAX = 32

export function clampShellFontSize(size) {
  const n = Number(size)
  if (!Number.isFinite(n) || n <= 0) return SHELL_FONT_SIZE_DEFAULT
  return Math.min(SHELL_FONT_SIZE_MAX, Math.max(SHELL_FONT_SIZE_MIN, Math.round(n)))
}
