import { nextTick } from 'vue'

/**
 * 桌面壳偶发：页面从 display:none 切回可见后不重绘。
 * 读一次布局属性强制同步样式，代价是一次 reflow，只在切页时调用。
 * @param {import('vue').Ref<HTMLElement|null>|HTMLElement|null} target 滚动容器 ref 或元素
 * @returns {void}
 */
export function kickPaint(target) {
  nextTick(() => {
    const el = target && 'value' in target ? target.value : target
    if (el) void el.offsetHeight
  })
}
