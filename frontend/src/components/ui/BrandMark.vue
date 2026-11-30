<template>
  <span
    class="brand-mark"
    :style="{ width: size + 'px', height: size + 'px', borderRadius: radius + 'px' }"
    aria-hidden="true"
  >
    <!-- 与 build/icons/appicon.svg 同款 TN；底用主题强调色，字形跟随 --on-accent -->
    <svg viewBox="0 0 1024 1024" fill="none" xmlns="http://www.w3.org/2000/svg">
      <path fill="currentColor" d="M237 264H573V332H439V694H364V332H237Z" />
      <path fill="currentColor" d="M475 366H550V694H475ZM713 366H788V694H713ZM550 366L788 694L713 694L475 366Z" />
      <rect class="brand-mark-bar" x="332" y="766" width="363" height="13" rx="6.5" />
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
  width: 100%;
  height: 100%;
  display: block;
}
.brand-mark-bar {
  fill: currentColor;
  opacity: 0.82;
}
</style>
