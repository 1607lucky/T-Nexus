<template>
  <section class="app-card ov-audit-card">
    <div class="section-head">
      <div>
        <h3 class="block-label">最近审计</h3>
        <p class="section-hint">工具调用的放行与拦截记录</p>
      </div>
      <button type="button" class="ov-link" @click="emit('navigate', 'audit')">完整审计</button>
    </div>

    <div v-if="rows.length" class="ov-audit">
      <button v-for="e in rows" :key="e.id || `${e.time}-${e.tool}`" type="button" class="ov-audit-row" @click="emit('open', e)">
        <time class="mono">{{ shortTime(e.time) }}</time>
        <span class="ov-state" :class="decisionMeta(e.decision).tone">{{ decisionMeta(e.decision).label }}</span>
        <span class="ov-audit-tool mono">{{ e.tool }}</span>
        <span class="ov-audit-server">{{ e.server || 'local' }}</span>
        <span class="ov-audit-ms mono">{{ e.ms != null ? `${e.ms} ms` : '—' }}</span>
      </button>
    </div>

    <div v-else class="ov-empty ov-empty--row">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
        <path d="M8 6h13M8 12h13M8 18h13" />
        <path d="M3.5 6h.5M3.5 12h.5M3.5 18h.5" />
      </svg>
      <span class="app-empty-title">暂无审计记录</span>
      <span class="app-empty-desc">MCP 客户端发起调用后，这里会显示放行、拒绝与拦截明细。</span>
    </div>
  </section>
</template>

<script setup>
import { decisionMeta, shortTime } from '../../utils/overviewDigest'

// 最近审计：一行一次调用，点进去带 auditId（敏感字段 id 一并带上）。
defineProps({
  rows: { type: Array, default: () => [] },
})

const emit = defineEmits(['navigate', 'open'])
</script>
