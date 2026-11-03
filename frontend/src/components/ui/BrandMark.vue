<template>
  <span class="brand-mark" :style="{ width: size + 'px', height: size + 'px', borderRadius: radius + 'px' }" aria-hidden="true">
    <svg viewBox="0 0 24 24" fill="none">
      <path
        d="M6.6 17.8V6.6L17.4 17.4V6.2"
        stroke="currentColor"
        stroke-width="2.1"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
      <circle cx="6.6" cy="6.6" r="1.9" fill="currentColor" />
      <circle cx="17.4" cy="17.4" r="1.9" fill="currentColor" />
    </svg>
  </span>
</template>

<script setup>
defineProps({
  size: { type: Number, default: 26 },
  radius: { type: Number, default: 8 },
})
</script>

<style scoped>
.brand-mark {
  display: inline-grid;
  place-items: center;
  flex: 0 0 auto;
  color: var(--on-accent);
  background:
    linear-gradient(150deg, color-mix(in oklch, var(--accent) 88%, white) 0%, var(--accent) 46%, var(--accent-strong) 100%);
  box-shadow:
    inset 0 1px 0 oklch(100% 0 0 / 0.35),
    inset 0 0 0 1px oklch(100% 0 0 / 0.1),
    0 4px 12px color-mix(in oklch, var(--accent) 26%, transparent);
}
.brand-mark svg {
  width: 68%;
  height: 68%;
}
</style>
