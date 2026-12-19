<template>
  <div class="ai-composer">
    <div class="ai-composer-inner">
      <el-input
        :model-value="draft"
        type="textarea"
        :autosize="{ minRows: 2, maxRows: 8 }"
        :placeholder="placeholder"
        :disabled="!enabled"
        @update:model-value="$emit('update:draft', $event)"
        @keydown="$emit('keydown', $event)"
      />
      <div class="ai-composer-actions">
        <el-button v-if="running" size="small" :disabled="!canQueue" @click="$emit('enqueue')">加入队列</el-button>
        <el-button
          v-else
          type="primary"
          size="small"
          :disabled="!canSend"
          :loading="dispatching"
          @click="$emit('send')"
        >发送</el-button>
      </div>
    </div>
  </div>
</template>

<script setup>
// 输入区：只负责输入与两个按钮，快捷键在页面里按「是否在跑」分流。
defineProps({
  draft: { type: String, default: '' },
  placeholder: { type: String, default: '' },
  enabled: { type: Boolean, default: false },
  running: { type: Boolean, default: false },
  canSend: { type: Boolean, default: false },
  canQueue: { type: Boolean, default: false },
  dispatching: { type: Boolean, default: false },
})

defineEmits(['update:draft', 'keydown', 'send', 'enqueue'])
</script>

<style scoped>
.ai-composer { border-top: 1px solid var(--app-border); padding: 10px 14px; }
.ai-composer-inner { width: 100%; }
.ai-composer-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 8px; flex-wrap: wrap; }
</style>
