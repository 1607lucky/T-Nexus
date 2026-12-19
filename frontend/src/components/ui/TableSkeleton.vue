<template>
  <section class="app-card sk-card" aria-busy="true" aria-label="加载中">
    <div class="sk-head">
      <span v-for="c in cols" :key="c" class="sk-bar sk-bar--head" />
    </div>
    <div v-for="r in rows" :key="r" class="sk-row">
      <span v-for="c in cols" :key="c" class="sk-bar" :style="{ width: barWidth(r, c) }" />
    </div>
  </section>
</template>

<script setup>
defineProps({
  rows: { type: Number, default: 4 },
  cols: { type: Number, default: 5 },
})

function barWidth(r, c) {
  const widths = ['68%', '82%', '54%', '74%', '60%', '48%']
  return widths[(r * 3 + c) % widths.length]
}
</script>

<style scoped>
.sk-card {
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.sk-head,
.sk-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(80px, 1fr));
  gap: 16px;
  align-items: center;
}
.sk-head {
  padding-bottom: 10px;
  border-bottom: 1px solid var(--hairline);
}
.sk-bar {
  display: block;
  height: 12px;
  border-radius: var(--r-xs);
  background: var(--surface-3);
  animation: sk-pulse 1.4s var(--ease-in-out) infinite;
}
.sk-bar--head {
  height: 10px;
  width: 48%;
  opacity: 0.7;
}
@keyframes sk-pulse {
  0%, 100% { opacity: 0.45; }
  50% { opacity: 0.85; }
}
@media (prefers-reduced-motion: reduce) {
  .sk-bar { animation: none; opacity: 0.6; }
}
</style>
