<template>
  <div
    class="ai-msg"
    :class="[msg.role, { error: isErrorMsg(msg), paused: isPausedMsg(msg), interrupted: !!msg.interrupted }]"
  >
    <div class="ai-msg-meta">
      <span v-if="msg.interrupted" class="ai-interrupted-badge">已中断</span>
      <span v-if="msg.at" class="ai-msg-time">{{ clock }}</span>
    </div>
    <button
      v-if="msg.role === 'assistant' && msg.reasoning"
      type="button"
      class="ai-reason-chip"
      @click="$emit('toggle-reason', msg.id)"
    >
      <span class="ai-reason-chip-label">思考</span>
      <span class="ai-reason-chip-hint">{{ reasonExpanded ? '收起' : '展开' }}</span>
    </button>
    <pre
      v-if="msg.role === 'assistant' && msg.reasoning && reasonExpanded"
      class="ai-body ai-reason-body"
    >{{ msg.reasoning }}</pre>

    <div v-if="editing" class="ai-edit-box">
      <el-input :model-value="editDraft" type="textarea" :autosize="{ minRows: 2, maxRows: 10 }" @update:model-value="$emit('update:editDraft', $event)" />
      <div class="ai-msg-actions on">
        <el-button size="small" @click="$emit('cancel-edit')">取消</el-button>
        <el-button size="small" type="primary" :loading="saving" @click="$emit('commit-edit', msg)">保存并发送</el-button>
      </div>
    </div>
    <template v-else>
      <MarkdownBody
        v-if="isMarkdownRole(msg.role)"
        class="ai-body ai-md"
        :text="msg.content"
      />
      <pre v-else class="ai-body">{{ msg.content }}</pre>
    </template>

    <div v-if="!editing" class="ai-msg-actions">
      <el-tooltip content="复制" placement="top">
        <button type="button" class="ai-act" aria-label="复制" @click="$emit('copy', msg.content)">
          <el-icon :size="14"><CopyDocument /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip v-if="msg.role === 'assistant' && msg.reasoning" content="复制思考" placement="top">
        <button type="button" class="ai-act" aria-label="复制思考" @click="$emit('copy', msg.reasoning)">
          <el-icon :size="14"><Notebook /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip v-if="msg.role === 'assistant' && !running" content="重新生成" placement="top">
        <button type="button" class="ai-act" aria-label="重新生成" @click="$emit('regenerate', msg)">
          <el-icon :size="14"><RefreshRight /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip v-if="msg.role === 'user' && !running" content="编辑重发" placement="top">
        <button type="button" class="ai-act" aria-label="编辑重发" @click="$emit('start-edit', msg)">
          <el-icon :size="14"><EditPen /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip v-if="isPausedMsg(msg) && !running" content="继续（保留上下文）" placement="top">
        <button type="button" class="ai-act" aria-label="继续" @click="$emit('continue')">
          <el-icon :size="14"><VideoPlay /></el-icon>
        </button>
      </el-tooltip>
      <el-tooltip v-if="(isErrorMsg(msg) || isPausedMsg(msg)) && !running" content="重试（从头再来）" placement="top">
        <button type="button" class="ai-act" aria-label="重试" @click="$emit('retry')">
          <el-icon :size="14"><Refresh /></el-icon>
        </button>
      </el-tooltip>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { CopyDocument, EditPen, Notebook, Refresh, RefreshRight, VideoPlay } from '@element-plus/icons-vue'
import MarkdownBody from '../ui/MarkdownBody.vue'
import { isErrorMsg, isMarkdownRole, isPausedMsg } from '../../utils/builtinAiMessages'
import { formatClock } from '../../utils/formatTime'

// 单条对话消息：思考折叠、正文、操作条。
// 只有需要在气泡外滚动的逻辑（复制代码块）留在页面里做事件委托。
const props = defineProps({
  msg: { type: Object, required: true },
  running: { type: Boolean, default: false },
  reasonExpanded: { type: Boolean, default: false },
  editing: { type: Boolean, default: false },
  editDraft: { type: String, default: '' },
  saving: { type: Boolean, default: false },
})

defineEmits([
  'toggle-reason', 'copy', 'regenerate', 'start-edit', 'continue', 'retry',
  'cancel-edit', 'commit-edit', 'update:editDraft',
])

const clock = computed(() => formatClock(props.msg?.at))
</script>

<style scoped>
.ai-msg { max-width: min(720px, 94%); position: relative; }
.ai-msg.user { align-self: flex-end; }
.ai-msg.assistant, .ai-msg.tool, .ai-msg.system { align-self: flex-start; }
.ai-msg.user .ai-body {
  background: color-mix(in oklch, var(--accent) 18%, transparent);
  border-color: color-mix(in oklch, var(--accent) 36%, transparent);
  box-shadow: 0 1px 0 color-mix(in oklch, var(--accent) 12%, transparent);
}
.ai-msg.assistant .ai-body.ai-md,
.ai-msg.assistant > .ai-body:not(.ai-thinking):not(.ai-reason-body):not(.ai-think-chip) {
  background: color-mix(in oklch, var(--app-text-muted) 7%, var(--app-panel-bg, transparent));
  border-color: color-mix(in oklch, var(--app-text-muted) 22%, var(--app-border));
}
.ai-msg.interrupted .ai-body { border-style: dashed; opacity: 0.92; }
.ai-msg.error .ai-body {
  border-color: color-mix(in oklch, var(--el-color-danger) 45%, var(--app-border));
  color: var(--el-color-danger);
}
.ai-msg.paused .ai-body {
  border-color: color-mix(in oklch, var(--el-color-warning) 45%, var(--app-border));
  color: var(--el-color-warning);
}
.ai-msg-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
  min-height: 16px;
}
.ai-msg.user .ai-msg-meta { justify-content: flex-end; }
.ai-msg-time {
  font-size: 11px;
  color: var(--app-text-muted);
  opacity: 0.8;
}
.ai-interrupted-badge {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 999px;
  border: 1px solid color-mix(in oklch, var(--el-color-warning) 45%, var(--app-border));
  color: var(--el-color-warning-dark-2, #a15c00);
  background: color-mix(in oklch, var(--el-color-warning) 12%, transparent);
}
.ai-body {
  margin: 0;
  display: block;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: inherit;
  font-size: 13px;
  line-height: 1.55;
  padding: 10px 12px;
  border-radius: 8px;
  background: var(--surface-2, color-mix(in oklch, var(--accent) 6%, transparent));
  border: 1px solid var(--app-border);
}
.ai-body.ai-md { white-space: normal; }
.ai-msg-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
  margin-top: 4px;
  opacity: 0.42;
  transition: opacity var(--dur-fast) var(--ease-out);
}
.ai-msg-actions.on,
.ai-msg:hover .ai-msg-actions,
.ai-msg:focus-within .ai-msg-actions { opacity: 1; }
.ai-msg.user .ai-msg-actions { justify-content: flex-end; }
.ai-act {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--app-text-muted);
  cursor: pointer;
  padding: 0;
}
.ai-act:hover {
  color: var(--accent);
  background: color-mix(in oklch, var(--accent) 10%, transparent);
}
.ai-edit-box { display: flex; flex-direction: column; gap: 8px; min-width: 280px; }
.ai-reason-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin: 0 0 6px;
  padding: 3px 8px;
  border: 1px solid var(--app-border);
  border-radius: 999px;
  background: color-mix(in oklch, var(--app-text-muted) 8%, transparent);
  color: var(--app-text-muted);
  font-size: 11.5px;
  cursor: pointer;
}
.ai-reason-chip-label { font-weight: 600; }
.ai-reason-chip-hint { opacity: 0.7; }
.ai-reason-body {
  margin: 0 0 8px;
  max-height: 220px;
  overflow: auto;
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
  color: var(--app-text-muted);
  background: color-mix(in oklch, var(--app-text-muted) 6%, transparent);
}
</style>
