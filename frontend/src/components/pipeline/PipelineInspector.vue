<template>
  <aside class="pl-inspector">
    <header class="pl-inspector-head">
      <div class="pl-inspector-title">
        <el-icon :size="13">
          <Setting v-if="kind === 'pipeline'" />
          <Files v-else-if="kind === 'stage'" />
          <Monitor v-else-if="task && task.type === 'shell'" />
          <Cloudy v-else-if="isS3Task(task?.type)" />
          <Link v-else />
        </el-icon>
        <span>{{ headTitle }}</span>
      </div>
      <button type="button" class="pl-icon-btn" title="收起" @click="emit('close')">
        <el-icon :size="13"><Close /></el-icon>
      </button>
    </header>

    <div class="pl-inspector-body">
      <PipelineInspectorPipelinePane v-if="kind === 'pipeline'" :model="model" :readonly="readonly" />
      <PipelineInspectorStagePane
        v-else-if="kind === 'stage' && stage"
        :stage="stage"
        :si="selected.si"
        :stage-count="model.stages.length"
        :readonly="readonly"
        @select="(node) => emit('select', node)"
        @remove-stage="(si) => emit('remove-stage', si)"
      />
      <PipelineInspectorTaskPane
        v-else-if="kind === 'task' && task"
        :task="task"
        :task-run="taskRun"
        :si="selected.si"
        :ti="selected.ti"
        :model="model"
        :servers="servers"
        :databases="databases"
        :s3-storages="s3Storages"
        :readonly="readonly"
        @open-output="(at) => emit('open-output', at)"
        @copy-task="(si, ti) => emit('copy-task', si, ti)"
        @remove-task="(si, ti) => emit('remove-task', si, ti)"
        @type-change="onTypeChange"
      />
      <p v-else class="pl-empty">节点不存在，可能已被删除</p>
    </div>
  </aside>
</template>

<script setup>
import { computed } from 'vue'
import { Close, Cloudy, Files, Link, Monitor, Setting } from '@element-plus/icons-vue'
import { TASK_TYPES, isS3Task, taskTypeMeta } from '../../utils/pipelineModel'
import PipelineInspectorPipelinePane from './PipelineInspectorPipelinePane.vue'
import PipelineInspectorStagePane from './PipelineInspectorStagePane.vue'
import PipelineInspectorTaskPane from './PipelineInspectorTaskPane.vue'

// 右侧配置面板的壳：只负责「选中什么就渲染哪一屏」＋接线。
// 三个分区各自成组件后，改任务表单不必再读流水线设置的那 100 行。
const props = defineProps({
  model: { type: Object, required: true },
  selected: { type: Object, default: null },
  run: { type: Object, default: null },
  servers: { type: Array, default: () => [] },
  databases: { type: Array, default: () => [] },
  s3Storages: { type: Array, default: () => [] },
  readonly: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'select', 'remove-stage', 'remove-task', 'copy-task', 'open-output'])

const kind = computed(() => props.selected?.kind || 'pipeline')

const stage = computed(() => {
  if (kind.value !== 'stage' && kind.value !== 'task') return null
  return props.model.stages?.[props.selected?.si] || null
})

const task = computed(() => {
  if (kind.value !== 'task') return null
  return stage.value?.tasks?.[props.selected?.ti] || null
})

/** 该任务在本次运行里的状态（有运行才显示顶部状态条） */
const taskRun = computed(() => {
  if (kind.value !== 'task') return null
  return props.run?.stages?.[props.selected.si]?.tasks?.[props.selected.ti] || null
})

const headTitle = computed(() => {
  if (kind.value === 'pipeline') return '流水线设置'
  if (kind.value === 'stage') return `阶段 ${Number(props.selected.si) + 1}`
  return '任务配置'
})

/**
 * 切换任务类型：清掉不适用的字段，避免旧配置在审批预览里造成误解。
 * 放在壳层是因为它同时要碰 task 的多个字段与默认名，分区组件只管渲染。
 * @param {string} type 新类型
 */
function onTypeChange(type) {
  const t = task.value
  if (!t) return
  // 远程脚本 / 上传 / 下载之间切换大多是同一个目标，保留已选服务器
  if (!isServerTaskType(type)) t.server = ''
  if (!isS3Task(type)) t.s3 = ''
  if (!isCommandTaskType(type)) {
    t.script = ''
    t.workdir = ''
    t.outputVar = ''
  }
  if (type !== 'approve') t.promptVars = []
  else if (!Array.isArray(t.promptVars)) t.promptVars = []
  if (!isS3Task(type) && type !== 'upload' && type !== 'download') {
    t.localPath = ''
    t.remotePath = ''
  }
  if (type === 'wait' && !Number(t.waitSecs)) t.waitSecs = 10
  if (type === 'http') {
    if (!t.method) t.method = 'GET'
    if (!Number(t.expectStatus)) t.expectStatus = 200
    if (!Number(t.intervalSecs)) t.intervalSecs = 3
  }
  // 名字还是上一类任务的默认名（说明用户没自己起名）时跟着类型换
  if (!t.name || TASK_TYPES.some((x) => x.defaultName === t.name)) {
    t.name = taskTypeMeta(type).defaultName
  }
}

/** 需要用服务器别名的类型 */
function isServerTaskType(type) {
  return type === 'ssh' || type === 'upload' || type === 'download'
}

/** 执行脚本的类型 */
function isCommandTaskType(type) {
  return type === 'shell' || type === 'ssh'
}
</script>

<style scoped>
.pl-inspector {
  width: 372px;
  flex-shrink: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border-left: 1px solid var(--app-border);
  background: var(--app-panel-bg);
}
.pl-inspector-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 9px 12px;
  border-bottom: 1px solid var(--app-border);
  flex-shrink: 0;
}
.pl-inspector-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  font-weight: 600;
}
.pl-inspector-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 12px;
}
.pl-empty {
  margin: 0;
  font-size: 12px;
  color: var(--app-text-muted);
}
.pl-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  padding: 0;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--app-text-muted);
  cursor: pointer;
}
.pl-icon-btn:hover {
  background: var(--app-hover-bg, rgba(127, 127, 127, 0.12));
  color: var(--app-text);
}
</style>
