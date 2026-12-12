<template>
  <div class="ai-msg assistant">
    <button
      v-if="reasoning"
      type="button"
      class="ai-reason-chip live"
      @click="$emit('toggle-reason')"
    >
      <RunPulse sm />
      <span class="ai-reason-chip-label">思考</span>
      <span class="ai-reason-chip-hint">{{ reasonOpen ? '收起' : '展开' }}</span>
    </button>
    <pre
      v-if="reasoning && reasonOpen"
      class="ai-body ai-reason-body live"
    >{{ reasoning }}</pre>
    <div v-if="text" class="ai-body ai-md ai-streaming">
      <MarkdownBody :text="text" live />
      <span class="ai-caret" aria-hidden="true" />
    </div>
    <div v-else-if="reasoning" class="ai-think-chip">
      <RunPulse sm />
      <span>{{ hint }}</span>
    </div>
  </div>
</template>

<script setup>
import MarkdownBody from '../ui/MarkdownBody.vue'
import RunPulse from '../ui/RunPulse.vue'

// 正在流式追加的那条气泡。正文按节拍合并后由页面推进来（text/reasoning 已是整段），
// 这里只管画，不碰定时器——节拍逻辑在页面里，避免组件卸载后还在写定时器。
defineProps({
  text: { type: String, default: '' },
  reasoning: { type: String, default: '' },
  reasonOpen: { type: Boolean, default: false },
  // 只有思考、还没有正文时显示的提示（20 秒后会变成「仍在处理，请稍候」）
  hint: { type: String, default: '正在思考' },
})

defineEmits(['toggle-reason'])
</script>

<style scoped>
.ai-msg { max-width: min(720px, 94%); position: relative; }
.ai-msg.assistant { align-self: flex-start; }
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
.ai-body.ai-md {
  white-space: normal;
  background: color-mix(in oklch, var(--app-text-muted) 7%, var(--app-panel-bg, transparent));
  border-color: color-mix(in oklch, var(--app-text-muted) 22%, var(--app-border));
}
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
.ai-reason-chip.live {
  border-color: color-mix(in oklch, var(--accent) 35%, var(--app-border));
  color: var(--app-text);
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
.ai-reason-body.live { border-color: color-mix(in oklch, var(--accent) 22%, var(--app-border)); }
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
.ai-streaming { position: relative; }
.ai-caret {
  display: inline-block;
  width: 2px;
  height: 1em;
  margin-left: 2px;
  vertical-align: -0.12em;
  background: var(--accent, #409eff);
  animation: ai-caret 1s steps(1, end) infinite;
}
@keyframes ai-caret {
  0%, 45% { opacity: 1; }
  50%, 100% { opacity: 0; }
}
</style>
