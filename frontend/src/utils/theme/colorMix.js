// 颜色运算：主题强调色的所有 hex 处理都收在这一个文件。
//
// 这些函数没有业务语义（不认识「强调色/暗色主题」），只做 #rgb → #rrggbb、
// 拆通道、按比例混色。单独一层的好处是：混色是纯算术，可以脱离 DOM 与主题
// 直接验证（见 colorMix.test.js），而不用打开界面盯按钮颜色。

/**
 * 归一化 hex：补 #、三位展开成六位、统一小写
 * @param {string} hex 原始颜色
 * @returns {string} 归一后的 #rrggbb
 */
export function normalizeHex(hex) {
  let h = String(hex || '').trim()
  if (!h.startsWith('#')) h = `#${h}`
  if (/^#[0-9a-fA-F]{3}$/.test(h)) {
    h = `#${h[1]}${h[1]}${h[2]}${h[2]}${h[3]}${h[3]}`
  }
  return h.toLowerCase()
}

/**
 * 拆分 RGB 通道
 * @param {string} hex 颜色
 * @returns {{r: number, g: number, b: number}} 0-255 通道
 */
export function parseHex(hex) {
  const h = normalizeHex(hex).slice(1)
  return {
    r: parseInt(h.slice(0, 2), 16),
    g: parseInt(h.slice(2, 4), 16),
    b: parseInt(h.slice(4, 6), 16),
  }
}

/**
 * 通道拼回 hex（越界值钳到 0-255）
 * @param {{r: number, g: number, b: number}} rgb 通道
 * @returns {string} #rrggbb
 */
export function toHex({ r, g, b }) {
  const c = (n) => Math.max(0, Math.min(255, Math.round(n))).toString(16).padStart(2, '0')
  return `#${c(r)}${c(g)}${c(b)}`
}

/**
 * 线性混色：t=0 取 a，t=1 取 b
 * @param {string} a 起点色
 * @param {string} b 终点色
 * @param {number} t 比例
 * @returns {string} 混色结果
 */
export function mixHex(a, b, t) {
  const A = parseHex(a)
  const B = parseHex(b)
  return toHex({
    r: A.r + (B.r - A.r) * t,
    g: A.g + (B.g - A.g) * t,
    b: A.b + (B.b - A.b) * t,
  })
}
