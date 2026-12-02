<template>
  <div
    class="stat"
    :class="[`tone-${tone}`, { clickable }]"
    :role="clickable ? 'button' : undefined"
    :tabindex="clickable ? 0 : undefined"
    @click="clickable && $emit('click')"
    @keydown.enter="clickable && $emit('click')"
  >
    <div class="stat-top">
      <span class="stat-label">{{ label }}</span>
      <span class="stat-icon"><slot name="icon" /></span>
    </div>
    <div class="stat-value">
      <template v-if="pending"><span class="stat-dash">—</span></template>
      <template v-else>
        <AnimatedNumber :value="Number(value) || 0" />
        <span v-if="unit" class="stat-unit">{{ unit }}</span>
      </template>
    </div>
    <div class="stat-foot">
      <slot>
        <span class="stat-hint">{{ hint }}</span>
      </slot>
    </div>
  </div>
</template>

<script setup>
import AnimatedNumber from './AnimatedNumber.vue'

defineProps({
  label: { type: String, default: '' },
  value: { type: [Number, String], default: 0 },
  unit: { type: String, default: '' },
  hint: { type: String, default: '' },
  tone: { type: String, default: 'accent' },
  pending: { type: Boolean, default: false },
  clickable: { type: Boolean, default: false },
})
defineEmits(['click'])
</script>

<style scoped>
.stat {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 15px 16px 14px;
  background: var(--surface);
  border: 1px solid var(--card-border);
  border-radius: var(--r-lg);
  box-shadow: var(--card-shadow);
  min-width: 0;
  overflow: hidden;
  transition:
    border-color var(--dur-fast) var(--ease-out),
    background var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.stat::after {
  content: "";
  position: absolute;
  inset: 0 0 auto 0;
  height: 1px;
  background: linear-gradient(90deg, transparent, color-mix(in oklch, var(--accent) 45%, transparent), transparent);
  opacity: 0;
  transition: opacity var(--dur) var(--ease-out);
}
.stat.clickable { cursor: pointer; }
.stat.clickable:hover { border-color: color-mix(in oklch, var(--accent) 36%, var(--hairline)); background: color-mix(in oklch, var(--accent) 4%, var(--surface)); }
.stat.clickable:active { transform: scale(0.99); }
.stat.clickable:hover::after { opacity: 1; }

.tone-danger { --stat-tone: var(--danger); }
.tone-warning { --stat-tone: var(--warning); }
.tone-muted { --stat-tone: var(--muted); }
.tone-accent { --stat-tone: var(--accent); }

.stat-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--sp-2);
}
.stat-label {
  font-size: var(--fs-sm);
  font-weight: 500;
  color: var(--muted);
  letter-spacing: 0.01em;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.stat-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--stat-tone, var(--muted));
  opacity: 0.85;
}
.stat-icon :deep(svg) { width: 16px; height: 16px; }

.stat-value {
  display: flex;
  align-items: baseline;
  gap: 5px;
  font-size: 28px;
  font-weight: 650;
  line-height: 1.15;
  color: var(--fg);
  letter-spacing: -0.03em;
  font-variant-numeric: tabular-nums;
}
.stat-value :deep(.animated-number) { color: inherit; }
.tone-danger .stat-value { color: var(--danger); }
.stat-unit {
  font-size: var(--fs-sm);
  font-weight: 500;
  color: var(--muted);
  letter-spacing: 0;
}
.stat-dash { color: var(--muted); font-weight: 400; }

.stat-foot {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 18px;
  font-size: var(--fs-sm);
  color: var(--muted);
}
.stat-hint {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
