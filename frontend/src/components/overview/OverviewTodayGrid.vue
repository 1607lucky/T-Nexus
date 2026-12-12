<template>
  <div class="ov-today-grid" :class="{ 'ov-today-grid--duty': focusDuty }">
    <button type="button" class="ov-today-cell" @click="emit('navigate', 'approvals')">
      <strong>{{ digest.approvalsPending || 0 }}</strong>
      <span>待审批</span>
    </button>
    <button type="button" class="ov-today-cell warn" @click="emit('navigate', 'approvals')">
      <strong>{{ digest.approvalsTimedOut || 0 }}</strong>
      <span>超时已拒</span>
    </button>
    <button type="button" class="ov-today-cell" @click="emit('navigate', 'pipelines')">
      <strong>{{ digest.pipelineSuccess || 0 }}</strong>
      <span>流水线成功</span>
    </button>
    <button type="button" class="ov-today-cell danger" @click="emit('navigate', 'pipelines')">
      <strong>{{ digest.pipelineFailed || 0 }}</strong>
      <span>流水线失败</span>
    </button>
    <!-- 有待审时这两格让位：数字不紧急，跳转入口在页头与列表里已有 -->
    <template v-if="!focusDuty">
      <div class="ov-today-cell">
        <strong>{{ digest.mcpCalls || 0 }}</strong>
        <span>MCP 调用</span>
      </div>
      <button type="button" class="ov-today-cell" @click="emit('navigate', 'audit')">
        <strong>{{ digest.configChanges || 0 }}</strong>
        <span>配置变更</span>
      </button>
    </template>
  </div>
</template>

<script setup>
// 今日动作：先看待办，再扫结果。格子内容全部来自后端今日摘要。
defineProps({
  digest: { type: Object, default: () => ({}) },
  focusDuty: { type: Boolean, default: false },
})

const emit = defineEmits(['navigate'])
</script>
