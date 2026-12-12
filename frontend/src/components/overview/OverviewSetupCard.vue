<template>
  <section v-if="show" class="app-card ov-setup">
    <div class="section-head">
      <div>
        <h3 class="block-label">开始使用</h3>
        <p class="section-hint">约 5 分钟：登记资产 → 确认策略 → 接入 → 试一次只读</p>
      </div>
      <button type="button" class="ov-link" @click="emit('dismiss')">稍后再说</button>
    </div>
    <ol class="ov-setup-list">
      <li v-for="step in steps" :key="step.id" class="ov-setup-item" :class="{ done: step.done }">
        <span class="ov-setup-mark" aria-hidden="true">{{ step.done ? '✓' : step.n }}</span>
        <div class="ov-setup-body">
          <strong>{{ step.title }}</strong>
          <p>{{ step.hint }}</p>
        </div>
        <button v-if="!step.done && step.nav" type="button" class="btn btn-sm btn-soft" @click="emit('navigate', step.nav)">
          {{ step.cta }}
        </button>
      </li>
    </ol>
  </section>
</template>

<script setup>
// 上手引导卡：四步走完自动消失，用户也可以手动关掉（落盘）。
// 步骤与完成度由 utils/overviewDigest.buildSetupSteps 计算，这里只渲染。
defineProps({
  show: { type: Boolean, default: false },
  steps: { type: Array, default: () => [] },
})

const emit = defineEmits(['dismiss', 'navigate'])
</script>
