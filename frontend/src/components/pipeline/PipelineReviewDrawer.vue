<template>
  <el-drawer
    :model-value="open"
    title="失败复盘"
    size="420px"
    destroy-on-close
    @update:model-value="emit('update:open', $event)"
  >
    <div v-if="loading" class="pl-review-loading">加载中…</div>
    <div v-else-if="run" class="pl-review">
      <p class="pl-review-headline">
        <el-tag size="small" :type="statusMeta(run.status).type">{{ statusMeta(run.status).label }}</el-tag>
        <span>{{ run.pipelineName || run.pipelineId }}</span>
      </p>
      <p v-if="run.error" class="pl-review-err">{{ friendlyError(run.error) }}</p>
      <dl class="pl-review-dl">
        <div><dt>运行</dt><dd class="pl-mono">#{{ String(run.id || '').slice(-8) }}</dd></div>
        <div><dt>来源</dt><dd>{{ triggerLabel(run.trigger) }}</dd></div>
        <div><dt>开始</dt><dd>{{ fmtTime(run.startedAt) }}</dd></div>
        <div><dt>结束</dt><dd>{{ fmtTime(run.finishedAt) }}</dd></div>
      </dl>
      <h4 class="pl-review-h">失败任务</h4>
      <ul v-if="failedTasks.length" class="pl-review-tasks">
        <li v-for="(t, i) in failedTasks" :key="i">
          <strong>{{ t.stage }} / {{ t.name }}</strong>
          <span v-if="t.exitCode != null">退出码 {{ t.exitCode }}</span>
          <pre v-if="t.tail">{{ t.tail }}</pre>
        </li>
      </ul>
      <p v-else class="pl-muted">未解析到具体任务输出，可打开定义对照错误信息。</p>
      <div class="pl-review-actions">
        <el-button size="small" @click="emit('open-definition')">打开定义</el-button>
        <el-button size="small" type="primary" :loading="rerunning" @click="emit('rerun')">再跑一次</el-button>
      </div>
    </div>
  </el-drawer>
</template>

<script setup>
import { computed } from 'vue'
import { statusMeta } from '../../utils/pipelineModel'
import { collectFailedTasks, triggerLabel } from '../../utils/pipelineRuns'
import { friendlyError } from '../../utils/errorMessage'

const props = defineProps({
  open: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  rerunning: { type: Boolean, default: false },
  run: { type: Object, default: null },
  fmtTime: { type: Function, required: true },
})

const emit = defineEmits(['update:open', 'open-definition', 'rerun'])

const failedTasks = computed(() => collectFailedTasks(props.run))

// 组件名用于 devtools 与错误栈定位，避免只显示匿名组件
</script>

<style scoped>
.pl-mono {
  font-family: var(--app-font-mono, ui-monospace, monospace);
}
.pl-muted {
  color: var(--app-text-muted);
}
.pl-review-loading {
  padding: 24px;
  color: var(--muted);
}
.pl-review-headline {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 0 10px;
  font-size: 14px;
  font-weight: 600;
}
.pl-review-err {
  margin: 0 0 12px;
  padding: 8px 10px;
  border-radius: 8px;
  background: color-mix(in oklch, var(--danger) 10%, transparent);
  color: var(--danger);
  font-size: 12px;
  line-height: 1.45;
}
.pl-review-dl {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px 12px;
  margin: 0 0 16px;
}
.pl-review-dl div {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.pl-review-dl dt {
  font-size: 11px;
  color: var(--muted);
}
.pl-review-dl dd {
  margin: 0;
  font-size: 12px;
}
.pl-review-h {
  margin: 0 0 8px;
  font-size: 12px;
  font-weight: 650;
  color: var(--muted);
}
.pl-review-tasks {
  list-style: none;
  margin: 0 0 16px;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.pl-review-tasks li {
  padding: 10px;
  border-radius: 8px;
  border: 1px solid var(--hairline, var(--app-border));
}
.pl-review-tasks strong {
  display: block;
  font-size: 12px;
  margin-bottom: 4px;
}
.pl-review-tasks span {
  font-size: 11px;
  color: var(--muted);
}
.pl-review-tasks pre {
  margin: 8px 0 0;
  max-height: 160px;
  overflow: auto;
  font-size: 11px;
  white-space: pre-wrap;
  word-break: break-word;
}
.pl-review-actions {
  display: flex;
  gap: 8px;
}
</style>
