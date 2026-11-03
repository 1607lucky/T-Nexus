<template>
  <span class="animated-number">{{ text }}</span>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps({
  value: { type: Number, default: 0 },
  duration: { type: Number, default: 720 },
  decimals: { type: Number, default: 0 },
  group: { type: Boolean, default: true },
})

const display = ref(0)
let raf = 0
const reduced = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)')?.matches

const text = computed(() => {
  const n = Number(display.value) || 0
  const fixed = n.toFixed(props.decimals)
  if (!props.group) return fixed
  const [int, frac] = fixed.split('.')
  const withGroup = int.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return frac ? `${withGroup}.${frac}` : withGroup
})

function animate(from, to) {
  cancelAnimationFrame(raf)
  if (reduced || !Number.isFinite(to)) {
    display.value = Number.isFinite(to) ? to : 0
    return
  }
  const start = performance.now()
  const step = (now) => {
    const t = Math.min(1, (now - start) / props.duration)
    // easeOutCubic
    const eased = 1 - Math.pow(1 - t, 3)
    display.value = from + (to - from) * eased
    if (t < 1) raf = requestAnimationFrame(step)
  }
  raf = requestAnimationFrame(step)
}

watch(
  () => props.value,
  (to, from) => animate(Number(from) || 0, Number(to) || 0),
  { immediate: true },
)

onBeforeUnmount(() => cancelAnimationFrame(raf))
</script>

<style scoped>
.animated-number {
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.02em;
}
</style>
