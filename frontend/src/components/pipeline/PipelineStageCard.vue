<template>
  <section
    class="pl-stage"
    :class="{
      selected,
      'is-dragging': dragging,
      'is-drop-target': dropTarget,
      failed: status === 'failed',
      running: status === 'running',
      success: status === 'success',
      [`mark-${mark.kind}`]: !!mark.kind,
    }"
    :title="mark.note || ''"
    @dragover.prevent="emit('drag-over', $event)"
    @drop.prevent="emit('drop', $event)"
    @click.stop="emit('select')"
  >
    <header
      class="pl-stage-head"
      :draggable="!readonly"
      @dragstart="emit('drag-start', $event)"
      @dragend="emit('drag-end')"
    >
      <span v-if="!readonly" class="pl-grip" title="拖动调整阶段顺序">
        <el-icon :size="13"><Rank /></el-icon>
      </span>
      <span class="pl-stage-index">{{ index + 1 }}</span>
      <span class="pl-stage-name" :class="{ 'is-changed': mark.kind === 'modified' }" :title="stage.name">{{ stage.name || '未命名阶段' }}</span>
      <span class="pl-stage-count" :title="`${stage.tasks.length} 个任务`">{{ stage.tasks.length }}</span>
      <span v-if="stage.mode === 'serial'" class="pl-stage-flag" title="阶段内任务按列表顺序逐个执行">顺序</span>
      <span v-else-if="Number(stage.maxParallel) > 0" class="pl-stage-flag" :title="`最多 ${stage.maxParallel} 个任务同时并发`">并发 {{ stage.maxParallel }}</span>
      <span v-if="stage.ignoreFailure" class="pl-stage-flag is-warn" title="本阶段失败后继续后续阶段">容错</span>
      <el-icon v-if="status === 'running'" class="pl-spin pl-stage-state"><Loading /></el-icon>
      <el-tag v-else-if="status" size="small" :type="statusMeta(status).type" effect="light" class="pl-stage-state">
        {{ statusMeta(status).label }}
      </el-tag>
      <el-dropdown v-if="!readonly" trigger="click" placement="bottom-end" @command="(c) => emit('command', c)">
        <button type="button" class="pl-icon-btn" title="阶段操作" @click.stop>
          <el-icon :size="13"><MoreFilled /></el-icon>
        </button>
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item command="up" :disabled="index === 0">上移阶段</el-dropdown-item>
            <el-dropdown-item command="down" :disabled="isLast">下移阶段</el-dropdown-item>
            <el-dropdown-item command="rename">重命名</el-dropdown-item>
            <el-dropdown-item command="duplicate">复制阶段</el-dropdown-item>
            <el-dropdown-item command="remove" divided :disabled="stageCount <= 1" style="color: var(--danger)">
              删除阶段
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </header>

    <div class="pl-stage-body">
      <template v-for="(task, ti) in stage.tasks" :key="task.key">
        <div v-if="ti > 0" class="pl-task-gap">
          <span class="pl-task-line" />
          <button
            v-if="!readonly"
            type="button"
            class="pl-task-add-inline"
            title="在此插入任务"
            @click.stop="emit('insert-task', ti)"
          >
            <el-icon :size="10"><Plus /></el-icon>
          </button>
        </div>

        <PipelineTaskNode
          :task="task"
          :task-run="taskRuns?.[ti] || null"
          :selected="selectedTask === ti"
          :readonly="readonly"
          :dragging="dragAt?.kind === 'task' && dragAt?.si === index && dragAt?.ti === ti"
          :drop-target="dropAt?.kind === 'task' && dropAt?.si === index && dropAt?.ti === ti && !isSelfDrag(ti)"
          :mark="taskMark(ti)"
          @select="emit('select-task', ti)"
          @remove="emit('remove-task', ti)"
          @drag-start="(e) => emit('task-drag-start', ti, e)"
          @drag-end="emit('drag-end')"
          @drag-over="(e) => emit('task-drag-over', ti, e)"
          @drag-leave="(e) => emit('task-drag-leave', ti, e)"
          @drop="(e) => emit('task-drop', ti, e)"
        />
      </template>

      <button v-if="!readonly" type="button" class="pl-add-task" @click.stop="emit('add-task')">
        <el-icon :size="12"><Plus /></el-icon>
        <span>添加任务</span>
      </button>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import { Loading, MoreFilled, Plus, Rank } from '@element-plus/icons-vue'
import { statusMeta } from '../../utils/pipelineModel'
import { stageMarkOf, taskMarkOf } from '../../utils/pipelineCanvas'
import PipelineTaskNode from './PipelineTaskNode.vue'

// 阶段卡：表头（序号/名称/计数/模式标记/运行状态/操作）+ 任务节点列表。
// 拖拽状态由画布通过 dragAt / dropAt 下传，组件本身不持有拖拽状态机。
const props = defineProps({
  stage: { type: Object, required: true },
  index: { type: Number, required: true },
  stageCount: { type: Number, default: 1 },
  isLast: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  /** 本阶段选中的任务下标（无则 -1） */
  selectedTask: { type: Number, default: -1 },
  readonly: { type: Boolean, default: false },
  /** 本阶段运行状态串 */
  status: { type: String, default: '' },
  /** 各任务的运行结果（与 stage.tasks 同序） */
  taskRuns: { type: Array, default: () => [] },
  /** 变更标记全集（组件内部按阶段/任务取用） */
  marks: { type: Array, default: () => [] },
  /** 当前拖拽起点 { kind, si, ti } */
  dragAt: { type: Object, default: null },
  /** 当前悬停目标 { kind, si, ti } */
  dropAt: { type: Object, default: null },
})

const emit = defineEmits([
  'select',
  'command',
  'add-task',
  'insert-task',
  'remove-task',
  'select-task',
  'drag-start',
  'drag-end',
  'drag-over',
  'drop',
  'task-drag-start',
  'task-drag-over',
  'task-drag-leave',
  'task-drop',
])

const mark = computed(() => stageMarkOf(props.marks, props.index))

/**
 * 某个任务的变更标记（任务自己的优先，其次继承阶段整体新增/删除）
 * @param {number} ti 任务下标
 * @returns {object} 标记
 */
function taskMark(ti) {
  return taskMarkOf(props.marks, props.index, ti)
}

/**
 * 拖拽起点是否就是这个任务：拖到自己身上不该显示「可放下」高亮
 * @param {number} ti 任务下标
 * @returns {boolean} 是否为自身
 */
function isSelfDrag(ti) {
  return props.dragAt?.kind === 'task' && props.dragAt?.si === props.index && props.dragAt?.ti === ti
}
</script>
