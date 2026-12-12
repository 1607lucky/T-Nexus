<template>
  <span class="pulse" :class="{ sm }" aria-hidden="true" />
</template>

<script setup>
// 「正在运行」的呼吸点：会话列表、消息区、工具条、底栏都要用同一个节奏。
// 之前每个组件各写一份 keyframes，改颜色/时长要改四处，所以收成一个组件。

defineProps({
  sm: { type: Boolean, default: false },
})
</script>

<style scoped>
.pulse {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--accent, #409eff);
  animation: pulse 1.4s ease-out infinite;
}
.pulse.sm { width: 7px; height: 7px; }
@keyframes pulse {
  0% { transform: scale(0.92); box-shadow: 0 0 0 0 color-mix(in oklch, var(--accent) 45%, transparent); }
  70% { transform: scale(1); box-shadow: 0 0 0 8px transparent; }
  100% { transform: scale(0.92); box-shadow: 0 0 0 0 transparent; }
}
@media (prefers-reduced-motion: reduce) {
  .pulse { animation: none; opacity: 0.85; }
}
</style>
