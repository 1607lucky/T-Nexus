<!-- eslint-disable vue/no-mutating-props -->
<template>
  <div class="pi-pane">
    <InspectorField label="阶段名称">
      <el-input v-model="stage.name" size="small" :disabled="readonly" maxlength="40" />
    </InspectorField>

    <InspectorField label="执行方式" row>
      <el-radio-group v-model="stage.mode" size="small" :disabled="readonly">
        <el-radio-button label="parallel">并行</el-radio-button>
        <el-radio-button label="serial">顺序</el-radio-button>
      </el-radio-group>
    </InspectorField>

    <InspectorField
      v-if="stage.mode !== 'serial' && stage.tasks.length > 1"
      label="并发上限"
      row
      :help-width="260"
      help-title="怎么用"
    >
      <template #help>
        <p>限制本阶段同时在跑的任务数（最多 8）。</p>
        <p>填 0 表示不限制：所有任务一起启动。远端主机受不住大量并发时调小它。</p>
      </template>
      <el-input-number v-model="stage.maxParallel" size="small" :min="0" :max="8" :disabled="readonly" controls-position="right" />
    </InspectorField>

    <InspectorField label="失败后继续" row help-title="怎么用">
      <template #help>
        <p>默认关闭：本阶段任一任务失败（且未勾选任务级「失败继续」）就中断整次运行。</p>
        <p>开启后本阶段失败只记录，后续阶段照常执行；整次运行最终仍会标为失败。</p>
      </template>
      <el-switch v-model="stage.ignoreFailure" size="small" :disabled="readonly" />
    </InspectorField>

    <p class="pl-hint">{{ modeHint }}</p>

    <div class="pl-divider" />
    <div class="pl-section-head">
      <span class="pl-label">阶段内任务</span>
    </div>
    <button
      v-for="(t, ti) in stage.tasks"
      :key="t.key"
      type="button"
      class="pl-task-link"
      @click="emit('select', { kind: 'task', si, ti })"
    >
      <span class="pl-task-dot" :class="`t-${t.type}`" />
      <span class="pl-task-link-name">{{ t.name || '未命名任务' }}</span>
      <span class="pl-task-link-type">{{ taskTypeMeta(t.type).short }}</span>
    </button>

    <div v-if="!readonly" class="pl-footer-actions">
      <el-button size="small" type="danger" plain :disabled="stageCount <= 1" @click="emit('remove-stage', si)">
        删除阶段
      </el-button>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { taskTypeMeta } from '../../utils/pipelineModel'
import InspectorField from './InspectorField.vue'

// 阶段级设置：名称 / 并行策略 / 并发上限 / 失败策略 / 阶段内任务跳转。
// 并发与失败语义只需要「一句人话」解释，具体规则仍在后端；
// 这里按模式拼出对应的那句，不再把两种模式的文案塞进三目表达式里。
const props = defineProps({
  stage: { type: Object, required: true },
  si: { type: Number, required: true },
  stageCount: { type: Number, default: 1 },
  readonly: { type: Boolean, default: false },
})

const emit = defineEmits(['select', 'remove-stage'])

/** 按并行 / 顺序模式给出该阶段的执行语义说明 */
const modeHint = computed(() => {
  if (props.stage?.mode === 'serial') {
    return '阶段之间按顺序执行；阶段内任务按列表顺序逐个执行，失败后剩余任务跳过。'
  }
  const count = props.stage?.tasks?.length || 0
  return `阶段之间按顺序执行；阶段内 ${count} 个任务并行运行，任一失败（未勾选「失败继续」）会中断后续阶段。`
})
</script>

<style scoped>
/* 只有这一屏用到的排版：阶段内任务列表。表单原子与帮助气泡在 styles/inspector-form.css */
.pl-task-link {
  display: flex;
  align-items: center;
  gap: 7px;
  width: 100%;
  border: 1px solid var(--app-card-border);
  border-radius: 6px;
  background: var(--app-card-bg);
  padding: 5px 8px;
  cursor: pointer;
  font-size: 11.5px;
  color: var(--app-text);
  text-align: left;
}
.pl-task-link:hover {
  border-color: var(--app-accent-color);
}
.pl-task-dot {
  width: 3px;
  height: 14px;
  border-radius: 2px;
  background: #3b82f6;
  flex-shrink: 0;
}
.pl-task-dot.t-ssh {
  background: #f59e0b;
}
.pl-task-dot.t-upload {
  background: #10b981;
}
.pl-task-dot.t-download {
  background: #06b6d4;
}
.pl-task-dot.t-wait {
  background: #8b5cf6;
}
.pl-task-dot.t-http {
  background: #ec4899;
}
.pl-task-dot.t-s3_upload {
  background: #0ea5e9;
}
.pl-task-dot.t-s3_download {
  background: #14b8a6;
}
.pl-task-link-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-task-link-type {
  font-size: 10px;
  color: var(--app-text-muted);
}
</style>
