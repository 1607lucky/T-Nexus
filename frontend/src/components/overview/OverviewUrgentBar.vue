<template>
  <section v-if="urgent" class="ov-urgent" :class="{ danger: urgent.isDanger }">
    <div class="ov-urgent-text">
      <strong>最紧急待审</strong>
      <span :title="urgent.summary">{{ urgent.summary }}</span>
    </div>
    <span class="ov-urgent-meta">{{ urgent.leftText }}</span>
    <button type="button" class="btn btn-sm btn-soft" @click="emit('open', urgent)">去处理</button>
    <button type="button" class="btn btn-sm btn-ghost" @click="emit('navigate', 'approvals')">全部</button>
  </section>
</template>

<script setup>
// 最紧急待审条：只显示剩余时间最少的一条，避免多条并列时反而不知先处理谁。
// 选谁由 utils/overviewDigest.pickUrgentApproval 决定。
defineProps({
  urgent: { type: Object, default: null },
})

const emit = defineEmits(['open', 'navigate'])
</script>
