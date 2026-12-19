<!-- eslint-disable vue/no-mutating-props -->
<template>
  <el-dialog
    :model-value="open"
    title="流水线人工卡点"
    width="480px"
    append-to-body
    :close-on-click-modal="false"
    @update:model-value="emit('update:open', $event)"
  >
    <p class="pl-hint" style="margin-top: 0">
      {{ info?.pipelineName || '流水线' }} · 阶段「{{ info?.stageName || '—' }}」 / 任务「{{ info?.taskName || '—' }}」
    </p>
    <pre class="pl-gate-msg">{{ info?.message || '请人工确认后继续' }}</pre>

    <div v-if="rows.length" class="pl-gate-vars">
      <label v-for="(row, i) in rows" :key="row.key" class="pl-gate-var">
        <span class="pl-gate-var-label">
          {{ row.label || row.key }}
          <em v-if="row.required">必填</em>
        </span>
        <el-input v-model="rows[i].value" size="small" :placeholder="row.key" />
      </label>
    </div>

    <p v-if="info?.remainingSecs != null" class="pl-hint">
      剩余约 {{ Math.max(0, Math.floor(info.remainingSecs / 60)) }} 分 {{ Math.max(0, info.remainingSecs % 60) }} 秒
    </p>

    <template #footer>
      <el-button :loading="resolving" @click="emit('resolve', false)">拒绝</el-button>
      <el-button type="primary" :loading="resolving" @click="emit('resolve', true)">继续运行</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
// 卡点里的变量行是可编辑的实体：直接吃父层的 rows（同一份对象），
// 由父层在提交时统一收集与校验，组件不自己攒一份。
defineProps({
  open: { type: Boolean, default: false },
  info: { type: Object, default: null },
  rows: { type: Array, default: () => [] },
  resolving: { type: Boolean, default: false },
})

const emit = defineEmits(['update:open', 'resolve'])

// 组件名用于 devtools 与错误栈定位，避免只显示匿名组件
</script>

<style scoped>
.pl-hint {
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.pl-gate-msg {
  margin: 8px 0;
  padding: 10px 12px;
  max-height: 180px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 12px;
  line-height: 1.5;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-inset-bg);
}
.pl-gate-vars {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 10px 0 4px;
}
.pl-gate-var {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.pl-gate-var-label {
  font-size: 12px;
  color: var(--app-text-secondary, #666);
}
.pl-gate-var-label em {
  margin-left: 6px;
  font-style: normal;
  font-size: 11px;
  color: var(--el-color-danger);
}
</style>
