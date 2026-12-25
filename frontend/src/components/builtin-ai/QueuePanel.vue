<template>
  <div v-if="items.length" class="ai-queue">
    <div class="ai-queue-head">
      <span>待发送队列 · {{ items.length }}</span>
      <div class="ai-queue-head-actions">
        <el-button link type="primary" size="small" :disabled="!!sendingId || dispatching" @click="$emit('send-all')">全部发送</el-button>
        <el-button link type="danger" size="small" @click="$emit('clear')">清空</el-button>
      </div>
    </div>
    <div v-for="(item, idx) in items" :key="item.id" class="ai-queue-item">
      <span class="ai-queue-idx">{{ idx + 1 }}</span>
      <el-input
        v-if="editId === item.id"
        :model-value="editText"
        size="small"
        class="ai-queue-edit"
        @update:model-value="$emit('update:editText', $event)"
        @keydown.enter="(e) => { if (e.isComposing || e.keyCode === 229) return; e.preventDefault(); $emit('commit-edit', item.id) }"
        @blur="$emit('commit-edit', item.id)"
      />
      <span
        v-else
        class="ai-queue-text"
        :title="item.text"
        @dblclick="$emit('start-edit', item)"
      >{{ item.text }}</span>
      <el-tooltip content="上移" placement="top">
        <el-button class="ai-queue-icon-btn" text size="small" :disabled="idx === 0" @click="$emit('move', idx, -1)">↑</el-button>
      </el-tooltip>
      <el-tooltip content="下移" placement="top">
        <el-button class="ai-queue-icon-btn" text size="small" :disabled="idx === items.length - 1" @click="$emit('move', idx, 1)">↓</el-button>
      </el-tooltip>
      <el-tooltip content="马上发送" placement="top">
        <el-button
          class="ai-queue-icon-btn"
          text
          type="primary"
          size="small"
          :disabled="!enabled || !!sendingId"
          :loading="sendingId === item.id"
          @click="$emit('send-one', item.id)"
        >
          <el-icon :size="16"><VideoPlay /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="移除" placement="top">
        <el-button class="ai-queue-icon-btn" text size="small" @click="$emit('remove', item.id)">
          <el-icon :size="16"><Close /></el-icon>
        </el-button>
      </el-tooltip>
    </div>
  </div>
</template>

<script setup>
import { Close, VideoPlay } from '@element-plus/icons-vue'

// 待发队列：生成中续写的消息排队，本轮结束后自动发下一条。
// 队列数据由页面的 useBuiltinAIQueue 持有并落 localStorage，这里只画与转发。
defineProps({
  items: { type: Array, default: () => [] },
  enabled: { type: Boolean, default: false },
  dispatching: { type: Boolean, default: false },
  sendingId: { type: String, default: '' },
  editId: { type: String, default: '' },
  editText: { type: String, default: '' },
})

defineEmits([
  'send-all', 'clear', 'commit-edit', 'start-edit', 'move', 'send-one', 'remove',
  'update:editText',
])
</script>

<style scoped>
.ai-queue {
  border-top: 1px solid var(--app-border);
  padding: 8px 12px;
  background: color-mix(in oklch, var(--accent) 5%, transparent);
  max-height: 140px;
  overflow: auto;
}
.ai-queue-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: var(--app-text-muted);
  margin-bottom: 6px;
}
.ai-queue-head-actions { display: inline-flex; align-items: center; gap: 4px; }
.ai-queue-item { display: flex; align-items: center; gap: 8px; padding: 4px 0; font-size: 12px; }
.ai-queue-idx {
  flex-shrink: 0;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in oklch, var(--accent) 14%, transparent);
  color: var(--accent, #409eff);
  font-size: 11px;
}
.ai-queue-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ai-queue-edit { flex: 1; min-width: 0; }
.ai-queue-icon-btn {
  padding: 4px !important;
  min-height: auto;
  height: auto;
}
</style>
