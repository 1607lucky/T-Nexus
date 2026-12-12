<template>
  <div class="pl-runbar" :class="run.status">
    <el-tag size="small" :type="statusMeta(run.status).type" effect="dark">
      {{ statusMeta(run.status).label }}
    </el-tag>
    <span class="pl-runbar-id">#{{ run.id.slice(-8) }}</span>
    <span class="pl-runbar-text">
      <template v-if="run.status === 'waiting'">
        等待人工确认 · {{ gate?.taskName || run.currentStage || '卡点' }}
      </template>
      <template v-else-if="run.status === 'running'">
        正在执行 {{ run.currentStage || '…' }} · {{ progress.done }}/{{ progress.total }}
        <template v-if="uploadPercent"> · 上传 {{ uploadPercent }}%</template>
      </template>
      <template v-else-if="run.error">
        <span :title="run.error">{{ friendlyError(run.error) }}</span>
      </template>
      <template v-else>运行完成 · {{ fmtTime(run.startedAt) }}</template>
    </span>
    <span v-if="run.overriddenVars?.length" class="pl-runbar-vars">
      本次覆盖 {{ run.overriddenVars.join('、') }}
    </span>
    <span class="pl-runbar-spacer" />
    <template v-if="run.status === 'waiting'">
      <el-button size="small" type="danger" plain :loading="resolving" @click="emit('resolve', false)">拒绝</el-button>
      <el-button size="small" type="primary" :loading="resolving" @click="emit('resolve', true)">继续</el-button>
    </template>
    <el-button link size="small" @click="emit('collapse')">收起</el-button>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { runProgress, statusMeta } from '../../utils/pipelineModel'
import { liveUploadPercent } from '../../utils/pipelineRuns'
import { friendlyError } from '../../utils/errorMessage'

const props = defineProps({
  run: { type: Object, required: true },
  gate: { type: Object, default: null },
  resolving: { type: Boolean, default: false },
  fmtTime: { type: Function, required: true },
})

const emit = defineEmits(['resolve', 'collapse'])

const progress = computed(() => runProgress(props.run))
const uploadPercent = computed(() => liveUploadPercent(props.run))

// 组件名用于 devtools 与错误栈定位，避免只显示匿名组件
</script>

<style scoped>
.pl-runbar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 5px 14px;
  border-bottom: 1px solid var(--app-border);
  background: var(--app-inset-bg);
  font-size: 12px;
  flex-shrink: 0;
}
.pl-runbar.failed {
  background: color-mix(in oklch, var(--danger) 10%, var(--surface));
}
.pl-runbar.success {
  background: color-mix(in oklch, var(--accent) 10%, var(--surface));
}
.pl-runbar-id {
  font-family: var(--app-font-mono, ui-monospace, monospace);
  font-size: 11px;
  color: var(--app-text-muted);
}
.pl-runbar-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-runbar-vars {
  flex-shrink: 0;
  font-size: 10.5px;
  padding: 1px 7px;
  border-radius: 9px;
  color: var(--warning);
  background: color-mix(in oklch, var(--warning) 14%, transparent);
  border: 1px solid color-mix(in oklch, var(--warning) 36%, transparent);
  max-width: 40%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-runbar-spacer {
  flex: 1;
}
</style>
