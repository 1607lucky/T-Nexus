<template>
  <div class="ov-cols">
    <section v-if="!focusDuty" class="app-card ov-trend">
      <div class="section-head">
        <div>
          <h3 class="block-label">调用趋势</h3>
          <p class="section-hint">近 7 天工具调用与拒绝分布</p>
        </div>
        <div class="ov-legend">
          <span class="ov-legend-item"><i class="ov-swatch accent" />调用</span>
          <span class="ov-legend-item"><i class="ov-swatch danger" />拒绝</span>
        </div>
      </div>

      <SparkBars :data="trend" :height="96" />

      <div class="ov-metrics">
        <div v-for="m in metrics" :key="m.label" class="ov-metric">
          <span class="ov-metric-value">
            <AnimatedNumber :value="m.value" :decimals="m.decimals || 0" />
            <em v-if="m.unit">{{ m.unit }}</em>
          </span>
          <span class="ov-metric-label">{{ m.label }}</span>
        </div>
      </div>
    </section>

    <OverviewServiceCard :status="status" :online="online" :full="focusDuty" @navigate="(v) => emit('navigate', v)" />
  </div>
</template>

<script setup>
import SparkBars from '../ui/SparkBars.vue'
import AnimatedNumber from '../ui/AnimatedNumber.vue'
import OverviewServiceCard from './OverviewServiceCard.vue'

// 趋势 + 服务状态并排。
// 有待审时趋势整块隐藏（调用量不是当下要看的），服务状态占满整行。
defineProps({
  trend: { type: Array, default: () => [] },
  metrics: { type: Array, default: () => [] },
  status: { type: Object, default: () => ({}) },
  online: { type: Boolean, default: false },
  focusDuty: { type: Boolean, default: false },
})

const emit = defineEmits(['navigate'])
</script>
