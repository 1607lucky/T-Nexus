<template>
  <div
    class="ai-tool-group-item"
    :class="{ 'ai-msg tool': standalone }"
    :data-tool-id="msg.id"
  >
    <div class="ai-timeline-rail" aria-hidden="true" />
    <button
      type="button"
      class="ai-tool-chip"
      :class="{ pending: isToolPending(msg), approval: toolNeedsApproval(msg) }"
      @click="$emit('toggle', msg.id)"
    >
      <RunPulse v-if="isToolPending(msg)" sm />
      <span class="ai-tool-chip-label">工具 · {{ msg.tool || '未知' }}</span>
      <span class="ai-tool-chip-hint">{{ hint }}</span>
    </button>
    <div v-if="msg.toolArgs" class="ai-tool-args" :title="msg.toolArgs">{{ args }}</div>
    <div v-if="toolNeedsApproval(msg) || msg.approvalId" class="ai-approval-hint">
      {{ msg.approvalId ? `等待审批 #${shortId(msg.approvalId)}` : '需要人工审批' }}
      <el-button link type="primary" size="small" @click.stop="$emit('go-approvals')">去审批</el-button>
    </div>
    <pre v-if="expanded && !isToolPending(msg)" class="ai-body ai-tool-body">{{ msg.content || '（无输出）' }}</pre>
    <div v-if="expanded && !isToolPending(msg)" class="ai-msg-actions">
      <el-tooltip content="复制结果" placement="top">
        <button type="button" class="ai-act" aria-label="复制结果" @click="$emit('copy', msg.content)">
          <el-icon :size="14"><CopyDocument /></el-icon>
        </button>
      </el-tooltip>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { CopyDocument } from '@element-plus/icons-vue'
import { clipArgs, isToolPending, toolNeedsApproval } from '../../utils/builtinAiMessages'
import RunPulse from '../ui/RunPulse.vue'

// 单条工具调用：chip + 入参摘要 + 审批提示 + 展开后的输出。
// 工具组（同轮多次调用）与单条工具共用这一个组件，样式不再写两遍。
const props = defineProps({
  msg: { type: Object, required: true },
  expanded: { type: Boolean, default: false },
  // 单独一条工具（不在折叠组里）需要自己撑起气泡宽度与左侧竖线
  standalone: { type: Boolean, default: false },
})

defineEmits(['toggle', 'go-approvals', 'copy'])

/**
 * chip 右侧提示：进行中优先，其次看展开态
 * @returns {string}
 */
const hint = computed(() => {
  if (isToolPending(props.msg)) return '进行中'
  return props.expanded ? '收起' : '查看结果'
})

const args = computed(() => clipArgs(props.msg.toolArgs))

/**
 * 审批号只显示前 8 位，完整号在审批页看
 * @param {string} id 审批号
 * @returns {string}
 */
function shortId(id) {
  const s = String(id || '')
  return s.length > 8 ? s.slice(0, 8) : s
}
</script>

<style scoped>
.ai-tool-group-item { display: flex; flex-direction: column; align-items: flex-start; }
.ai-msg { max-width: min(720px, 94%); position: relative; }
.ai-msg.tool { align-self: flex-start; }
.ai-tool-chip {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  max-width: 100%;
  padding: 6px 10px;
  border-radius: 6px;
  border: 1px solid var(--app-border);
  background: color-mix(in oklch, var(--accent) 6%, transparent);
  color: var(--app-text-muted);
  font-size: 12px;
  cursor: pointer;
}
.ai-tool-chip:hover { border-color: color-mix(in oklch, var(--accent) 35%, var(--app-border)); }
.ai-tool-chip.pending {
  border-color: color-mix(in oklch, var(--accent) 40%, var(--app-border));
  background: color-mix(in oklch, var(--accent) 12%, transparent);
  color: var(--accent, #409eff);
}
.ai-tool-chip.approval { border-color: color-mix(in oklch, var(--el-color-warning) 50%, var(--app-border)); }
.ai-tool-chip-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--app-text, inherit);
}
.ai-tool-chip-hint { flex-shrink: 0; opacity: 0.75; }
.ai-tool-args {
  margin: 4px 0 0;
  font-size: 11px;
  color: var(--app-text-muted);
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}
.ai-approval-hint {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--el-color-warning-dark-2, #a15c00);
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.ai-timeline-rail {
  position: absolute;
  left: -10px;
  top: 0;
  bottom: 0;
  width: 2px;
  background: color-mix(in oklch, var(--accent) 28%, transparent);
  border-radius: 1px;
}
.ai-tool-body {
  margin-top: 6px;
  max-height: 280px;
  overflow: auto;
  font-size: 12px;
  opacity: 0.92;
}
.ai-msg-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
  margin-top: 4px;
  opacity: 0.42;
  transition: opacity var(--dur-fast) var(--ease-out);
}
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
</style>
