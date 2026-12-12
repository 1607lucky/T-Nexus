<template>
  <div v-if="taskRun" class="pl-run-strip" :class="taskRun.status">
    <el-tag size="small" :type="statusMeta(taskRun.status).type" effect="light">
      {{ statusMeta(taskRun.status).label }}
    </el-tag>
    <span v-if="taskRun.durationMs" class="pl-run-strip-meta">{{ formatDuration(taskRun.durationMs) }}</span>
    <span v-if="taskRun.exitCode" class="pl-run-strip-meta">退出码 {{ taskRun.exitCode }}</span>
    <span class="pl-run-strip-spacer" />
    <el-button link size="small" type="primary" @click="emit('open-output')">查看输出</el-button>
  </div>
  <p v-if="taskRun?.error" class="pl-run-strip-error" :title="taskRun.error">
    {{ friendlyError(taskRun.error) }}
  </p>
</template>

<script setup>
import { formatDuration, statusMeta } from '../../../utils/pipelineModel'
import { friendlyError } from '../../../utils/errorMessage'

// 任务在本轮运行中的状态条：只在「这条流水线跑过、且该任务有结果」时出现，
// 编辑态下什么都不渲染，避免空占一行。
defineProps({
  /** 该任务本次运行的状态快照；无运行结果为 null */
  taskRun: { type: Object, default: null },
})

const emit = defineEmits(['open-output'])
</script>

<style scoped>
.pl-run-strip {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 8px;
  border: 1px solid var(--app-border);
  border-radius: 7px;
  background: var(--app-inset-bg);
}
.pl-run-strip.failed {
  border-color: color-mix(in srgb, var(--danger) 45%, var(--app-border));
}
.pl-run-strip.success {
  border-color: color-mix(in srgb, var(--success) 40%, var(--app-border));
}
.pl-run-strip-meta {
  font-size: 10.5px;
  color: var(--app-text-muted);
}
.pl-run-strip-spacer {
  flex: 1;
}
.pl-run-strip-error {
  margin: -4px 0 0;
  font-size: 11px;
  color: var(--danger);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  user-select: text;
}
</style>
