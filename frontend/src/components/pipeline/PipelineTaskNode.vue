<template>
  <article
    class="pl-node"
    :class="[
      `t-${task.type}`,
      {
        selected,
        'is-dragging': dragging,
        'is-drop-target': dropTarget,
        failed: status === 'failed',
        running: status === 'running',
        success: status === 'success',
        [`mark-${mark.kind}`]: !!mark.kind,
      },
    ]"
    :title="mark.note || ''"
    :draggable="!readonly"
    @dragstart="emit('drag-start', $event)"
    @dragend="emit('drag-end')"
    @dragover.prevent="emit('drag-over', $event)"
    @dragleave="emit('drag-leave', $event)"
    @drop.prevent="emit('drop', $event)"
    @click.stop="emit('select')"
  >
    <span class="pl-node-bar" />
    <div class="pl-node-main">
      <div class="pl-node-row">
        <el-icon class="pl-node-type" :size="13">
          <component :is="taskTypeIcon(task.type)" />
        </el-icon>
        <span class="pl-node-name" :title="task.name">{{ task.name || '未命名任务' }}</span>
        <el-icon v-if="status === 'running'" class="pl-spin pl-node-state">
          <Loading />
        </el-icon>
        <span v-else-if="status" class="pl-node-state-dot" :class="status" />
      </div>
      <p
        class="pl-node-script"
        :class="{ 'is-changed': scriptChanged }"
        :title="subtitle"
      >{{ subtitle }}</p>
      <div v-if="changedFields.length" class="pl-node-meta pl-node-diff">
        <span
          v-for="f in changedFields"
          :key="f.key"
          class="pl-node-chip changed"
          :title="`${changedFieldLabel(f)}：${f.old} → ${f.new}`"
        >{{ changedFieldLabel(f) }}</span>
      </div>
      <div v-if="metaChips.length" class="pl-node-meta">
        <span v-for="m in metaChips" :key="m" class="pl-node-chip">{{ m }}</span>
      </div>
    </div>
    <button
      v-if="!readonly"
      type="button"
      class="pl-icon-btn pl-node-del"
      title="删除任务"
      @click.stop="emit('remove')"
    >
      <el-icon :size="12"><Close /></el-icon>
    </button>
  </article>
</template>

<script setup>
import { computed } from 'vue'
import {
  CircleCheck,
  Close,
  Cloudy,
  Download,
  Link,
  Loading,
  Monitor,
  Timer,
  Upload,
} from '@element-plus/icons-vue'
import { changedFieldLabel } from '../../utils/pipelineModel'
import { taskMetaChips, taskSubtitle } from '../../utils/pipelineCanvas'

// 单个任务节点：左色条 + 名称行 + 副标题 + chip。
// 类型图标只决定「看起来像什么」，副标题与 chip 由纯函数算好后传进来即可，
// 但改名/改脚本时要即时重算，所以这里直接调纯函数（无副作用，可安全 memo）。
const props = defineProps({
  task: { type: Object, required: true },
  taskRun: { type: Object, default: null },
  selected: { type: Boolean, default: false },
  readonly: { type: Boolean, default: false },
  dragging: { type: Boolean, default: false },
  dropTarget: { type: Boolean, default: false },
  /** 审批预览的变更标记（含 kind / note / fields） */
  mark: { type: Object, default: () => ({}) },
})

const emit = defineEmits(['select', 'remove', 'drag-start', 'drag-end', 'drag-over', 'drag-leave', 'drop'])

/** 节点图标：与任务类型一一对应，未知类型回落本机脚本 */
const TASK_ICONS = {
  shell: Monitor,
  ssh: Link,
  upload: Upload,
  download: Download,
  wait: Timer,
  http: CircleCheck,
  s3_upload: Cloudy,
  s3_download: Cloudy,
}

/**
 * 按任务类型取图标组件
 * @param {string} type 任务类型
 * @returns {object} 图标组件
 */
function taskTypeIcon(type) {
  return TASK_ICONS[type] || Monitor
}

const status = computed(() => props.taskRun?.status || '')
const subtitle = computed(() => taskSubtitle(props.task))
const metaChips = computed(() => taskMetaChips(props.task, props.taskRun))
const changedFields = computed(() => props.mark?.fields || [])
const scriptChanged = computed(() => changedFields.value.some((f) => f.key === 'script'))
</script>
