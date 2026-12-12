<template>
  <section class="app-card ov-gov" :class="{ 'ov-gov--compact': compact }">
    <div class="section-head">
      <div>
        <h3 class="block-label">近 7 日治理</h3>
        <p class="section-hint">{{ headline }}</p>
      </div>
      <button type="button" class="ov-link" @click="emit('navigate', 'audit')">审计详情</button>
    </div>
    <div v-if="!compact" class="ov-gov-grid">
      <div v-for="m in metrics" :key="m.label" class="ov-gov-cell">
        <strong><AnimatedNumber :value="m.value" /></strong>
        <span>{{ m.label }}</span>
      </div>
    </div>
    <div v-if="!compact && (topTools.length || topReasons.length)" class="ov-gov-tops">
      <div v-if="topTools.length" class="ov-gov-col">
        <h4>高频工具</h4>
        <ul>
          <li v-for="t in topTools" :key="t.key">
            <span :title="t.key">{{ shortText(t.key) }}</span><em>{{ t.count }}</em>
          </li>
        </ul>
      </div>
      <div v-if="topReasons.length" class="ov-gov-col">
        <h4>主要拒因</h4>
        <ul>
          <li v-for="t in topReasons" :key="t.key">
            <span :title="t.key">{{ shortText(t.key, 42) }}</span><em>{{ t.count }}</em>
          </li>
        </ul>
      </div>
    </div>
  </section>
</template>

<script setup>
import AnimatedNumber from '../ui/AnimatedNumber.vue'
import { shortText } from '../../utils/overviewDigest'

// 近 7 日治理：四格分布 + 高频工具 / 主要拒因。
// 有待审时切成 compact：只留一句总结，把注意力让给待办。
defineProps({
  metrics: { type: Array, default: () => [] },
  topTools: { type: Array, default: () => [] },
  topReasons: { type: Array, default: () => [] },
  headline: { type: String, default: '' },
  compact: { type: Boolean, default: false },
})

const emit = defineEmits(['navigate'])
</script>
