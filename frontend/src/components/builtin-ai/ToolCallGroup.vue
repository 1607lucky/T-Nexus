<template>
  <div class="ai-msg tool ai-tool-group-block">
    <div class="ai-timeline-rail" aria-hidden="true" />
    <button
      type="button"
      class="ai-tool-group-chip"
      @click="$emit('toggle-group', groupId)"
    >
      <span class="ai-tool-chip-label">本轮调用了 {{ items.length }} 个工具</span>
      <span class="ai-tool-chip-hint">{{ open ? '收起' : '展开' }}</span>
    </button>
    <div v-if="open" class="ai-tool-group">
      <ToolCallItem
        v-for="tm in items"
        :key="tm.id"
        :msg="tm"
        :expanded="isExpanded(tm.id)"
        @toggle="$emit('toggle-tool', $event)"
        @go-approvals="$emit('go-approvals')"
        @copy="$emit('copy', $event)"
      />
    </div>
  </div>
</template>

<script setup>
import ToolCallItem from './ToolCallItem.vue'

// 同轮多次工具调用的折叠组。单条工具不走这里（直接由页面渲染 ToolCallItem），
// 这样「一条」和「一组」的样式来源仍是同一个组件。
defineProps({
  groupId: { type: String, required: true },
  items: { type: Array, default: () => [] },
  open: { type: Boolean, default: false },
  isExpanded: { type: Function, required: true },
})

defineEmits(['toggle-group', 'toggle-tool', 'go-approvals', 'copy'])
</script>

<style scoped>
.ai-msg { max-width: min(720px, 94%); position: relative; }
.ai-msg.tool { align-self: flex-start; }
.ai-timeline-rail {
  position: absolute;
  left: -10px;
  top: 0;
  bottom: 0;
  width: 2px;
  background: color-mix(in oklch, var(--accent) 28%, transparent);
  border-radius: 1px;
}
.ai-tool-group-chip {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  max-width: 100%;
  padding: 6px 10px;
  border-radius: 6px;
  border: 1px dashed color-mix(in oklch, var(--accent) 35%, var(--app-border));
  background: color-mix(in oklch, var(--accent) 5%, transparent);
  color: var(--app-text-muted);
  font-size: 12px;
  cursor: pointer;
}
.ai-tool-chip-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--app-text, inherit);
}
.ai-tool-chip-hint { flex-shrink: 0; opacity: 0.75; }
.ai-tool-group { display: flex; flex-direction: column; gap: 8px; margin-top: 8px; padding-left: 6px; }
</style>
