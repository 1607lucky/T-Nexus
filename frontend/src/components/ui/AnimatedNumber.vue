<template>
  <!-- 数字由动画脚本直接写入文本节点，模板里不做插值：
       否则每次 value 变化 Vue 都会先渲染成终值，动画再从 0 补间，
       屏幕上会闪一下最终数字。 -->
  <span ref="elRef" class="animated-number"></span>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps({
  value: { type: Number, default: 0 },
  duration: { type: Number, default: 480 },
  decimals: { type: Number, default: 0 },
  group: { type: Boolean, default: true },
})

const elRef = ref(null)
let raf = 0
let current = 0
const reduced = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)')?.matches

function format(n) {
  const fixed = n.toFixed(props.decimals)
  if (!props.group) return fixed
  const [int, frac] = fixed.split('.')
  const withGroup = int.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return frac ? `${withGroup}.${frac}` : withGroup
}

// 逐帧只写 DOM 文本，不进响应式：每帧改 ref 会触发组件重渲染，
// 多张 KPI 卡同时滚动时会挤满主线程，反而掉帧。
function paint(n) {
  current = n
  const el = elRef.value
  if (el) el.textContent = format(n)
}

function animate(from, to) {
  cancelAnimationFrame(raf)
  if (reduced || !Number.isFinite(to)) {
    paint(Number.isFinite(to) ? to : 0)
    return
  }
  const start = performance.now()
  const step = (now) => {
    const t = Math.min(1, (now - start) / props.duration)
    // easeOutCubic：起手快、收尾稳，与全局 --ease-out 的观感一致
    const eased = 1 - Math.pow(1 - t, 3)
    paint(from + (to - from) * eased)
    if (t < 1) raf = requestAnimationFrame(step)
  }
  raf = requestAnimationFrame(step)
}

watch(
  () => props.value,
  (to) => animate(current, Number(to) || 0),
)

// 首屏从 0 滚到终值，但时长压在 --dur-slow 一档：
// 更长的数字滚动会让「数据已到」看起来像「还在加载」。
onMounted(() => animate(0, Number(props.value) || 0))

onBeforeUnmount(() => cancelAnimationFrame(raf))
</script>

<style scoped>
.animated-number {
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.02em;
}
</style>
