<template>
  <div class="pl-canvas" :class="{ readonly }">
    <div class="pl-canvas-scroll" @click.self="emit('select', { kind: 'pipeline' })">
      <div class="pl-flow" @click.self="emit('select', { kind: 'pipeline' })">
        <template v-for="(stage, si) in stages" :key="stage.key">
          <div v-if="si > 0" class="pl-connector">
            <span class="pl-line" />
            <button
              v-if="!readonly"
              type="button"
              class="pl-connector-add"
              title="在此插入阶段"
              @click="emit('add-stage', si)"
            >
              <el-icon :size="11"><Plus /></el-icon>
            </button>
            <span v-else class="pl-line" />
          </div>

          <PipelineStageCard
            :stage="stage"
            :index="si"
            :stage-count="stages.length"
            :is-last="si === stages.length - 1"
            :selected="selected?.kind === 'stage' && selected?.si === si"
            :selected-task="selected?.kind === 'task' && selected?.si === si ? selected.ti : -1"
            :readonly="readonly"
            :status="stageStatus(run, si)"
            :task-runs="run?.stages?.[si]?.tasks || []"
            :marks="marks"
            :drag-at="{ kind: drag.kind, si: drag.si, ti: drag.ti }"
            :drop-at="{ kind: drop.kind, si: drop.si, ti: drop.ti }"
            @select="emit('select', { kind: 'stage', si })"
            @command="(c) => onStageCommand(c, si)"
            @add-task="emit('add-task', si)"
            @insert-task="(ti) => emit('add-task', si, ti)"
            @remove-task="(ti) => emit('remove-task', si, ti)"
            @select-task="(ti) => emit('select', { kind: 'task', si, ti })"
            @drag-start="(e) => onStageDragStart(si, e)"
            @drag-end="reset"
            @drag-over="(e) => onStageDragOver(si, e)"
            @drop="onStageDrop(si)"
            @task-drag-start="(ti, e) => onTaskDragStart(si, ti, e)"
            @task-drag-over="(ti, e) => onTaskDragOver(si, ti, e)"
            @task-drag-leave="(ti, e) => onTaskDragLeave(si, ti, e)"
            @task-drop="(ti, e) => onTaskDrop(si, ti, e)"
          />
        </template>

        <button
          v-if="!readonly"
          type="button"
          class="pl-tail-add"
          title="追加阶段"
          @click="emit('add-stage', stages.length)"
        >
          <el-icon :size="16"><Plus /></el-icon>
          <span>阶段</span>
        </button>
        <p v-if="!stages.length" class="pl-canvas-empty">点击「+ 阶段」开始编排流水线</p>
      </div>
    </div>
  </div>
</template>

<script setup>
import { Plus } from '@element-plus/icons-vue'
import PipelineStageCard from './PipelineStageCard.vue'
import { useCanvasDrag } from '../../composables/useCanvasDrag'
import { stageStatus } from '../../utils/pipelineCanvas'

// 画布外壳：横向流程 + 连接器 + 追加阶段入口。
// 阶段卡与任务节点各自成组件后，这里只剩「把事件接起来」：
// 拖拽状态机在 useCanvasDrag，节点文案在 utils/pipelineCanvas。
const props = defineProps({
  stages: { type: Array, default: () => [] },
  selected: { type: Object, default: null },
  run: { type: Object, default: null },
  readonly: { type: Boolean, default: false },
  /** 审批预览用变更标记：{ stage, task, kind, note, fields } */
  marks: { type: Array, default: () => [] },
})

const emit = defineEmits([
  'select',
  'add-stage',
  'move-stage',
  'shift-stage',
  'remove-stage',
  'rename-stage',
  'copy-stage',
  'add-task',
  'remove-task',
  'move-task',
])

const {
  drag,
  drop,
  reset,
  onStageDragStart,
  onStageDragOver,
  onStageDrop,
  onTaskDragStart,
  onTaskDragOver,
  onTaskDragLeave,
  onTaskDrop,
} = useCanvasDrag({
  isReadonly: () => props.readonly,
  stages: () => props.stages,
  onMoveStage: (from, to) => emit('move-stage', from.si, to.si),
  onMoveTask: (from, to) => emit('move-task', from.si, from.ti, to.si, to.ti),
})

/**
 * 阶段下拉菜单命令 → 对应事件
 * @param {string} command 菜单项
 * @param {number} si 阶段下标
 */
function onStageCommand(command, si) {
  if (command === 'up') emit('shift-stage', si, -1)
  else if (command === 'down') emit('shift-stage', si, 1)
  else if (command === 'remove') emit('remove-stage', si)
  else if (command === 'rename') emit('rename-stage', si)
  else if (command === 'duplicate') emit('copy-stage', si)
}
</script>
