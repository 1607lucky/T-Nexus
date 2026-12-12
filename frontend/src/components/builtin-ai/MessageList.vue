<template>
  <div
    ref="scrollEl"
    class="ai-msgs"
    @scroll="onScroll"
    @click="onClick"
  >
    <div v-if="!blocks.length && !running && enabled" class="ai-empty-guide">
      <p class="ai-empty-lead">可以从这些事问起</p>
      <div class="ai-suggests">
        <button
          v-for="q in suggests"
          :key="q"
          type="button"
          class="ai-suggest"
          @click="$emit('use-suggest', q)"
        >{{ q }}</button>
      </div>
    </div>

    <template v-for="block in blocks" :key="block.id">
      <ToolCallGroup
        v-if="block.type === 'tools'"
        :group-id="block.id"
        :items="block.items"
        :open="isGroupOpen(block.id)"
        :is-expanded="isToolExpanded"
        @toggle-group="$emit('toggle-group', $event)"
        @toggle-tool="$emit('toggle-tool', $event)"
        @go-approvals="$emit('go-approvals')"
        @copy="$emit('copy', $event)"
      />
      <ToolCallItem
        v-else-if="block.msg.role === 'tool'"
        :msg="block.msg"
        :expanded="isToolExpanded(block.msg.id)"
        standalone
        @toggle="$emit('toggle-tool', $event)"
        @go-approvals="$emit('go-approvals')"
        @copy="$emit('copy', $event)"
      />
      <MessageItem
        v-else
        :msg="block.msg"
        :running="running"
        :reason-expanded="isReasonExpanded(block.msg.id)"
        :editing="editingId === block.msg.id"
        :edit-draft="editDraft"
        :saving="savingEdit"
        @toggle-reason="$emit('toggle-reason', $event)"
        @copy="$emit('copy', $event)"
        @regenerate="$emit('regenerate', $event)"
        @start-edit="$emit('start-edit', $event)"
        @continue="$emit('continue')"
        @retry="$emit('retry')"
        @cancel-edit="$emit('cancel-edit')"
        @commit-edit="$emit('commit-edit', $event)"
        @update:edit-draft="$emit('update:editDraft', $event)"
      />
    </template>

    <StreamingBubble
      v-if="streamingText || streamingReasoning"
      :text="streamingText"
      :reasoning="streamingReasoning"
      :reason-open="reasonOpen"
      :hint="thinkingHint"
      @toggle-reason="$emit('toggle-stream-reason')"
    />
    <div v-else-if="running" class="ai-msg assistant">
      <div class="ai-think-chip">
        <RunPulse sm />
        <span>{{ thinkingHint }}</span>
      </div>
    </div>

    <button
      v-if="showJumpBottom"
      type="button"
      class="ai-jump-bottom"
      @click="forceBottom"
    >回到底部</button>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import MessageItem from './MessageItem.vue'
import StreamingBubble from './StreamingBubble.vue'
import ToolCallGroup from './ToolCallGroup.vue'
import RunPulse from '../ui/RunPulse.vue'
import ToolCallItem from './ToolCallItem.vue'

// 消息滚动区：只管画列表、把滚动位置反馈出去。
// 「跟随底部」的判定放在页面里（那里还知道是否在生成），组件只提供元素与事件。
defineProps({
  blocks: { type: Array, default: () => [] },
  suggests: { type: Array, default: () => [] },
  enabled: { type: Boolean, default: false },
  running: { type: Boolean, default: false },
  thinkingHint: { type: String, default: '' },
  streamingText: { type: String, default: '' },
  streamingReasoning: { type: String, default: '' },
  reasonOpen: { type: Boolean, default: false },
  showJumpBottom: { type: Boolean, default: false },
  editingId: { type: String, default: '' },
  editDraft: { type: String, default: '' },
  savingEdit: { type: Boolean, default: false },
  isGroupOpen: { type: Function, required: true },
  isToolExpanded: { type: Function, required: true },
  isReasonExpanded: { type: Function, required: true },
})

const emit = defineEmits([
  'scroll-state', 'force-bottom', 'code-copy', 'copy', 'use-suggest', 'toggle-group',
  'toggle-tool', 'go-approvals', 'toggle-reason', 'regenerate', 'start-edit', 'continue',
  'retry', 'cancel-edit', 'commit-edit', 'update:editDraft', 'toggle-stream-reason',
])

const scrollEl = ref(null)

/**
 * 把「离底部的距离」交给页面判断是否继续跟随
 * @returns {void}
 */
function onScroll() {
  const el = scrollEl.value
  if (!el) return
  emit('scroll-state', el.scrollHeight - el.scrollTop - el.clientHeight)
}

/**
 * 代码块复制按钮用事件委托：v-html 里的按钮没法挂 Vue 监听
 * @param {MouseEvent} ev
 * @returns {void}
 */
function onClick(ev) {
  const btn = ev.target?.closest?.('[data-md-copy]')
  if (!btn) return
  emit('code-copy', btn)
}

/**
 * 强制回到底部（用户点了「回到底部」）
 * @returns {void}
 */
function forceBottom() {
  emit('force-bottom')
}

/**
 * 供页面调用：滚到底
 * @returns {void}
 */
function scrollToBottom() {
  const el = scrollEl.value
  if (el) el.scrollTop = el.scrollHeight
}

defineExpose({ scrollToBottom, el: scrollEl })
</script>

<style scoped>
.ai-msgs { flex: 1; overflow: auto; padding: 14px; display: flex; flex-direction: column; gap: 14px; position: relative; }
.ai-empty-guide { margin: 24px auto; max-width: 420px; text-align: center; }
.ai-empty-lead { color: var(--app-text-muted); font-size: 13px; margin: 0 0 12px; }
.ai-suggests { display: flex; flex-direction: column; gap: 8px; }
.ai-suggest {
  text-align: left;
  border: 1px solid var(--app-border);
  border-radius: 8px;
  padding: 10px 12px;
  background: color-mix(in oklch, var(--accent) 5%, transparent);
  color: var(--app-text);
  cursor: pointer;
  font-size: 13px;
  transition:
    border-color var(--dur-fast) var(--ease-out),
    background var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.ai-suggest:hover { border-color: color-mix(in oklch, var(--accent) 40%, var(--app-border)); }
.ai-suggest:active { transform: scale(0.99); }
.ai-msg { max-width: min(720px, 94%); position: relative; }
.ai-msg.assistant { align-self: flex-start; }
.ai-think-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-radius: 999px;
  border: 1px solid var(--app-border);
  background: color-mix(in oklch, var(--app-text-muted) 6%, transparent);
  color: var(--app-text-muted);
  font-size: 12px;
}
.ai-jump-bottom {
  position: sticky;
  bottom: 8px;
  align-self: center;
  z-index: 2;
  border: 1px solid var(--app-border);
  border-radius: 999px;
  padding: 6px 12px;
  background: var(--app-panel-bg, #fff);
  box-shadow: var(--shadow-pop, 0 4px 16px rgba(0, 0, 0, .08));
  cursor: pointer;
  font-size: 12px;
  color: var(--app-text);
}
</style>
