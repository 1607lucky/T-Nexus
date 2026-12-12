<template>
  <div v-if="running" class="ai-run-bar">
    <div class="ai-run-bar-main">
      <RunPulse />
      <div class="ai-run-bar-copy">
        <strong>{{ statusLabel }}</strong>
        <span>已用时 {{ elapsedLabel }}</span>
      </div>
    </div>
    <el-button size="small" plain :disabled="!canQueue" @click="$emit('enqueue')">加入队列</el-button>
    <el-button type="danger" size="small" plain @click="$emit('stop')">停止</el-button>
  </div>
  <div v-else-if="showContinue" class="ai-run-bar ai-continue-bar">
    <div class="ai-run-bar-main">
      <div class="ai-run-bar-copy">
        <strong>工具轮次已用尽，可继续或重试</strong>
        <span>继续会保留已有工具结果；重试会丢掉本轮并从头发送</span>
      </div>
    </div>
    <el-button type="primary" size="small" @click="$emit('continue')">继续</el-button>
    <el-button size="small" plain @click="$emit('retry')">重试</el-button>
  </div>
</template>

<script setup>
import RunPulse from '../ui/RunPulse.vue'

// 运行条 / 暂停条：底部状态与两个动作，文案集中在这里。
defineProps({
  running: { type: Boolean, default: false },
  showContinue: { type: Boolean, default: false },
  statusLabel: { type: String, default: '' },
  elapsedLabel: { type: String, default: '' },
  canQueue: { type: Boolean, default: false },
})

defineEmits(['enqueue', 'stop', 'continue', 'retry'])
</script>

<style scoped>
.ai-run-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-top: 1px solid color-mix(in oklch, var(--accent) 28%, var(--app-border));
  background: color-mix(in oklch, var(--accent) 8%, transparent);
}
.ai-continue-bar {
  border-top-color: color-mix(in oklch, var(--el-color-warning) 35%, var(--app-border));
  background: color-mix(in oklch, var(--el-color-warning) 10%, transparent);
  flex-wrap: wrap;
}
.ai-run-bar-main { display: flex; align-items: center; gap: 10px; min-width: 0; }
.ai-run-bar-copy {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  font-size: 12px;
  color: var(--app-text-muted);
}
.ai-run-bar-copy strong {
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text, inherit);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
