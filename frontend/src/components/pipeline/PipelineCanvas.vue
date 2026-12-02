<template>
  <div class="pl-canvas" :class="{ readonly }">
    <div
      class="pl-canvas-scroll"
      @click.self="$emit('select', { kind: 'pipeline' })"
    >
      <div class="pl-flow" @click.self="$emit('select', { kind: 'pipeline' })">
        <template v-for="(stage, si) in stages" :key="stage.key">
          <div v-if="si > 0" class="pl-connector">
            <span class="pl-line" />
            <button
              v-if="!readonly"
              type="button"
              class="pl-connector-add"
              title="在此插入阶段"
              @click="$emit('add-stage', si)"
            >
              <el-icon :size="11"><Plus /></el-icon>
            </button>
            <span v-else class="pl-line" />
          </div>

          <section
            class="pl-stage"
            :class="{
              selected: isStageSelected(si),
              'is-dragging': drag.kind === 'stage' && drag.si === si,
              'is-drop-target': drop.kind === 'stage' && drop.si === si && drag.si !== si,
              failed: stageStatus(si) === 'failed',
              running: stageStatus(si) === 'running',
              success: stageStatus(si) === 'success',
              [`mark-${stageMark(si).kind}`]: !!stageMark(si).kind,
            }"
            :title="stageMark(si).note || ''"
            @dragover.prevent="onStageDragOver(si, $event)"
            @drop.prevent="onStageDrop(si, $event)"
            @click.stop="$emit('select', { kind: 'stage', si })"
          >
            <header
              class="pl-stage-head"
              :draggable="!readonly"
              @dragstart="onStageDragStart(si, $event)"
              @dragend="clearDrag"
            >
              <span v-if="!readonly" class="pl-grip" title="拖动调整阶段顺序">
                <el-icon :size="13"><Rank /></el-icon>
              </span>
              <span class="pl-stage-index">{{ si + 1 }}</span>
              <span class="pl-stage-name" :class="{ 'is-changed': stageMark(si).kind === 'modified' }" :title="stage.name">{{ stage.name || '未命名阶段' }}</span>
              <span class="pl-stage-count" :title="`${stage.tasks.length} 个任务`">{{ stage.tasks.length }}</span>
              <span v-if="stage.mode === 'serial'" class="pl-stage-flag" title="阶段内任务按列表顺序逐个执行">顺序</span>
              <span v-else-if="Number(stage.maxParallel) > 0" class="pl-stage-flag" :title="`最多 ${stage.maxParallel} 个任务同时并发`">并发 {{ stage.maxParallel }}</span>
              <span v-if="stage.ignoreFailure" class="pl-stage-flag is-warn" title="本阶段失败后继续后续阶段">容错</span>
              <el-icon v-if="stageStatus(si) === 'running'" class="pl-spin pl-stage-state"><Loading /></el-icon>
              <el-tag
                v-else-if="stageStatus(si)"
                size="small"
                :type="statusMeta(stageStatus(si)).type"
                effect="light"
                class="pl-stage-state"
              >
                {{ statusMeta(stageStatus(si)).label }}
              </el-tag>
              <el-dropdown
                v-if="!readonly"
                trigger="click"
                placement="bottom-end"
                @command="(c) => onStageCommand(c, si)"
              >
                <button type="button" class="pl-icon-btn" title="阶段操作" @click.stop>
                  <el-icon :size="13"><MoreFilled /></el-icon>
                </button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="up" :disabled="si === 0">上移阶段</el-dropdown-item>
                    <el-dropdown-item command="down" :disabled="si === stages.length - 1">下移阶段</el-dropdown-item>
                    <el-dropdown-item command="rename">重命名</el-dropdown-item>
                    <el-dropdown-item command="duplicate">复制阶段</el-dropdown-item>
                    <el-dropdown-item command="remove" divided :disabled="stages.length <= 1" style="color: var(--danger)">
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
                    @click.stop="$emit('add-task', si, ti)"
                  >
                    <el-icon :size="10"><Plus /></el-icon>
                  </button>
                </div>

                <article
                  class="pl-node"
                  :class="[
                    `t-${task.type}`,
                    {
                      selected: isTaskSelected(si, ti),
                      'is-dragging': drag.kind === 'task' && drag.si === si && drag.ti === ti,
                      'is-drop-target':
                        drop.kind === 'task' && drop.si === si && drop.ti === ti &&
                        !(drag.si === si && drag.ti === ti),
                      failed: taskStatus(si, ti) === 'failed',
                      running: taskStatus(si, ti) === 'running',
                      success: taskStatus(si, ti) === 'success',
                      [`mark-${taskMark(si, ti).kind}`]: !!taskMark(si, ti).kind,
                    },
                  ]"
                  :title="taskMark(si, ti).note || ''"
                  :draggable="!readonly"
                  @dragstart="onTaskDragStart(si, ti, $event)"
                  @dragend="clearDrag"
                  @dragover.prevent="onTaskDragOver(si, ti, $event)"
                  @dragleave="onTaskDragLeave(si, ti, $event)"
                  @drop.prevent="onTaskDrop(si, ti, $event)"
                  @click.stop="$emit('select', { kind: 'task', si, ti })"
                >
                  <span class="pl-node-bar" />
                  <div class="pl-node-main">
                    <div class="pl-node-row">
                      <el-icon class="pl-node-type" :size="13">
                        <component :is="taskTypeIcon(task.type)" />
                      </el-icon>
                      <span class="pl-node-name" :title="task.name">{{ task.name || '未命名任务' }}</span>
                      <el-icon
                        v-if="taskStatus(si, ti) === 'running'"
                        class="pl-spin pl-node-state"
                      >
                        <Loading />
                      </el-icon>
                      <span
                        v-else-if="taskStatus(si, ti)"
                        class="pl-node-state-dot"
                        :class="taskStatus(si, ti)"
                      />
                    </div>
                    <p
                      class="pl-node-script"
                      :class="{ 'is-changed': scriptChanged(si, ti) }"
                      :title="taskSubtitle(task)"
                    >{{ taskSubtitle(task) }}</p>
                    <div v-if="changedFields(si, ti).length" class="pl-node-meta pl-node-diff">
                      <span
                        v-for="f in changedFields(si, ti)"
                        :key="f.key"
                        class="pl-node-chip changed"
                        :title="`${changedFieldLabel(f)}：${f.old} → ${f.new}`"
                      >{{ changedFieldLabel(f) }}</span>
                    </div>
                    <div v-if="taskMeta(task, si, ti).length" class="pl-node-meta">
                      <span v-for="m in taskMeta(task, si, ti)" :key="m" class="pl-node-chip">{{ m }}</span>
                    </div>
                  </div>
                  <button
                    v-if="!readonly"
                    type="button"
                    class="pl-icon-btn pl-node-del"
                    title="删除任务"
                    @click.stop="$emit('remove-task', si, ti)"
                  >
                    <el-icon :size="12"><Close /></el-icon>
                  </button>
                </article>
              </template>

              <button v-if="!readonly" type="button" class="pl-add-task" @click.stop="$emit('add-task', si)">
                <el-icon :size="12"><Plus /></el-icon>
                <span>添加任务</span>
              </button>
            </div>
          </section>
        </template>

        <button
          v-if="!readonly"
          type="button"
          class="pl-tail-add"
          title="追加阶段"
          @click="$emit('add-stage', stages.length)"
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
import { reactive } from 'vue'
import {
  CircleCheck,
  Close,
  Cloudy,
  Download,
  Link,
  Loading,
  Monitor,
  MoreFilled,
  Plus,
  Rank,
  Timer,
  Upload,
} from '@element-plus/icons-vue'
import { changedFieldLabel, formatDuration, statusMeta, taskTypeMeta } from '../../utils/pipelineModel'

// 节点图标：与任务类型一一对应，未知类型回落本机脚本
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

function taskTypeIcon(type) {
  return TASK_ICONS[type] || Monitor
}

const props = defineProps({
  stages: { type: Array, default: () => [] },
  selected: { type: Object, default: null },
  run: { type: Object, default: null },
  readonly: { type: Boolean, default: false },
  // 审批预览用变更标记：{ stage, task, kind, note }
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

const drag = reactive({ kind: '', si: null, ti: null })
const drop = reactive({ kind: '', si: null, ti: null })

function isStageSelected(si) {
  return props.selected?.kind === 'stage' && props.selected.si === si
}

function isTaskSelected(si, ti) {
  return props.selected?.kind === 'task' && props.selected.si === si && props.selected.ti === ti
}

function taskRun(si, ti) {
  return props.run?.stages?.[si]?.tasks?.[ti] || null
}

// 阶段级标记（task === -1），没有则返回空对象
function stageMark(si) {
  return props.marks.find((m) => m.stage === si && m.task === -1) || {}
}

// 任务级标记；阶段整体新增/删除会对该阶段内所有任务生效
function taskMark(si, ti) {
  const own = props.marks.find((m) => m.stage === si && m.task === ti)
  if (own) return own
  const sm = stageMark(si)
  if (sm.kind === 'added' || sm.kind === 'removed') return sm
  return {}
}

// 该任务本次改动的字段明细（仅审批预览的 modified 标记带 fields）
function changedFields(si, ti) {
  const mark = props.marks.find((m) => m.stage === si && m.task === ti)
  return mark?.fields || []
}

// 脚本行是否属于本次改动，直接给副标题加高亮
function scriptChanged(si, ti) {
  return changedFields(si, ti).some((f) => f.key === 'script')
}

function stageStatus(si) {
  return props.run?.stages?.[si]?.status || ''
}

function taskStatus(si, ti) {
  return taskRun(si, ti)?.status || ''
}

function scriptPreview(script) {
  const text = String(script || '').trim()
  if (!text) return '尚未填写脚本'
  const first = text.split(/\r?\n/).find((l) => l.trim()) || text
  return first.trim()
}

// 节点副标题：不同类型展示各自最有信息量的一行
function taskSubtitle(task) {
  switch (task.type) {
    case 'upload':
      return `${task.localPath || '未填本机路径'} → ${task.remotePath || '未填远端路径'}`
    case 'download':
      return `${task.remotePath || '未填远端路径'} → ${task.localPath || '未填本机路径'}`
    case 's3_upload':
      return `${task.localPath || '未填本机路径'} → S3 ${task.remotePath || '桶根'}`
    case 's3_download':
      return `S3 ${task.remotePath || '未填对象键'} → ${task.localPath || '未填本机路径'}`
    case 'wait':
      return `等待 ${Number(task.waitSecs) || 0} 秒`
    case 'approve':
      return task.message || '请人工确认后继续'
    case 'http':
      return `${task.method || 'GET'} ${task.url || '未填地址'} · 期望 ${Number(task.expectStatus) || 200}`
    default:
      return scriptPreview(task.script)
  }
}

function taskMeta(task, si, ti) {
  const out = []
  if (task.type === 'ssh' || task.type === 'upload' || task.type === 'download') {
    out.push(task.server || '未选服务器')
  }
  if (task.type === 's3_upload' || task.type === 's3_download') {
    out.push(task.s3 ? `S3 ${task.s3}` : '未选 S3')
  }
  if (Number(task.retry) > 0) out.push(`重试 ${task.retry}`)
  if (task.continueOnFail) out.push('失败继续')
  if (task.type === 'shell' || task.type === 'ssh') {
    if (task.workdir) out.push(task.workdir)
  }
  if (task.type === 'http' && Number(task.intervalSecs) > 0) out.push(`间隔 ${task.intervalSecs}s`)
  if (task.type === 'wait' && !Number(task.waitSecs)) out.push(taskTypeMeta(task.type).label)
  const tr = taskRun(si, ti)
  if (tr?.durationMs) out.push(formatDuration(tr.durationMs))
  return out
}

function onStageCommand(command, si) {
  if (command === 'up') emit('shift-stage', si, -1)
  else if (command === 'down') emit('shift-stage', si, 1)
  else if (command === 'remove') emit('remove-stage', si)
  else if (command === 'rename') emit('rename-stage', si)
  else if (command === 'duplicate') emit('copy-stage', si)
}

function resetDrag() {
  drag.kind = ''
  drag.si = null
  drag.ti = null
  drop.kind = ''
  drop.si = null
  drop.ti = null
}

function clearDrag() {
  resetDrag()
}

function noDragTarget(event) {
  const el = event?.target
  if (!el?.closest) return false
  return !!el.closest('button, .el-button, .el-dropdown, input, textarea')
}

function onStageDragStart(si, event) {
  if (props.readonly || noDragTarget(event)) {
    event.preventDefault()
    return
  }
  drag.kind = 'stage'
  drag.si = si
  try {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', `stage:${si}`)
  } catch {
    /* ignore */
  }
}

function onStageDragOver(si, event) {
  if (drag.kind !== 'stage') return
  event.dataTransfer.dropEffect = 'move'
  drop.kind = 'stage'
  drop.si = si
}

function onStageDrop(si, event) {
  if (drag.kind === 'task') {
    const from = { si: drag.si, ti: drag.ti }
    const len = props.stages[si]?.tasks?.length || 0
    resetDrag()
    if (from.si == null || from.ti == null) return
    if (from.si === si && from.ti === len - 1) return
    emit('move-task', from.si, from.ti, si, len)
    return
  }
  if (drag.kind !== 'stage') return
  const from = drag.si
  resetDrag()
  if (from == null || from === si) return
  emit('move-stage', from, si)
}

function onTaskDragStart(si, ti, event) {
  if (props.readonly || noDragTarget(event)) {
    event.preventDefault()
    return
  }
  drag.kind = 'task'
  drag.si = si
  drag.ti = ti
  try {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', `task:${si}:${ti}`)
  } catch {
    /* ignore */
  }
}

function onTaskDragOver(si, ti, event) {
  if (drag.kind !== 'task') return
  event.stopPropagation()
  event.dataTransfer.dropEffect = 'move'
  drop.kind = 'task'
  drop.si = si
  drop.ti = ti
}

function onTaskDragLeave(si, ti, event) {
  if (drag.kind !== 'task') return
  const related = event.relatedTarget
  if (related && event.currentTarget?.contains?.(related)) return
  if (drop.kind === 'task' && drop.si === si && drop.ti === ti) {
    drop.kind = ''
    drop.si = null
    drop.ti = null
  }
}

function onTaskDrop(si, ti, event) {
  if (drag.kind !== 'task') return
  event.stopPropagation()
  const from = { si: drag.si, ti: drag.ti }
  const fromKind = drag.kind
  resetDrag()
  if (fromKind !== 'task' || from.si == null || from.ti == null) return
  if (from.si === si && from.ti === ti) return
  emit('move-task', from.si, from.ti, si, ti)
}
</script>

<style scoped>
.pl-canvas {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  background: var(--app-bg);
}
.pl-canvas-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 26px 28px 40px;
  background-image: radial-gradient(
    circle at 1px 1px,
    color-mix(in srgb, var(--app-border) 80%, transparent) 1px,
    transparent 0
  );
  background-size: 18px 18px;
}
.pl-flow {
  display: flex;
  align-items: flex-start;
  min-width: max-content;
  gap: 0;
}
.pl-connector {
  display: flex;
  align-items: center;
  width: 62px;
  flex-shrink: 0;
  padding-top: 34px;
  gap: 0;
}
.pl-line {
  flex: 1;
  height: 1px;
  background: var(--app-border);
}
.pl-connector-add {
  width: 20px;
  height: 20px;
  flex-shrink: 0;
  border-radius: 50%;
  border: 1px solid var(--app-border);
  background: var(--app-panel-bg);
  color: var(--app-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  padding: 0;
  opacity: 0.55;
  transition:
    opacity var(--dur-fast) var(--ease-out),
    border-color var(--dur-fast) var(--ease-out),
    color var(--dur-fast) var(--ease-out),
    background var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.pl-connector-add:hover {
  opacity: 1;
  border-color: var(--app-accent-color);
  color: var(--app-accent-color);
  background: var(--app-accent-bg);
}
.pl-connector-add:active { transform: scale(0.92); }
.pl-stage {
  width: 262px;
  flex-shrink: 0;
  border-radius: 10px;
  border: 1px solid var(--app-border);
  background: var(--app-panel-bg);
  box-shadow: 0 1px 3px rgba(15, 23, 42, 0.06);
  transition:
    border-color var(--dur-fast) var(--ease-out),
    box-shadow var(--dur-fast) var(--ease-out),
    opacity var(--dur-fast) var(--ease-out);
  overflow: hidden;
}
.pl-stage.selected {
  border-color: var(--app-accent-color);
  box-shadow: 0 0 0 1px var(--app-accent-color), 0 4px 14px rgba(15, 23, 42, 0.08);
}
.pl-stage.is-drop-target {
  box-shadow: -3px 0 0 0 var(--app-accent-color);
}
.pl-stage.is-dragging {
  opacity: 0.4;
}
.pl-stage.running {
  border-color: color-mix(in srgb, var(--app-accent-color) 65%, var(--app-border));
}
.pl-stage.success {
  border-color: color-mix(in srgb, var(--success) 55%, var(--app-border));
}
.pl-stage.failed {
  border-color: color-mix(in srgb, var(--danger) 55%, var(--app-border));
}
.pl-stage-head {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 9px 10px;
  background: var(--app-inset-bg);
  border-bottom: 1px solid var(--app-border);
  cursor: pointer;
  user-select: none;
}
.pl-stage-head:hover {
  background: color-mix(in srgb, var(--app-accent-color) 8%, var(--app-inset-bg));
}
.pl-grip {
  color: var(--app-text-muted);
  cursor: grab;
  display: inline-flex;
  flex-shrink: 0;
}
.pl-stage-index {
  width: 17px;
  height: 17px;
  border-radius: 4px;
  background: color-mix(in srgb, var(--app-accent-color) 16%, transparent);
  color: var(--app-accent-color);
  font-size: 10.5px;
  font-weight: 700;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.pl-stage-name {
  flex: 1;
  min-width: 0;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--app-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-stage-count {
  font-size: 10.5px;
  color: var(--app-text-muted);
  background: var(--app-card-bg);
  border: 1px solid var(--app-border);
  border-radius: 8px;
  padding: 0 5px;
  line-height: 15px;
  flex-shrink: 0;
}
.pl-stage-flag {
  font-size: 10.5px;
  color: var(--app-text-muted);
  border: 1px dashed var(--app-border);
  border-radius: 8px;
  padding: 0 5px;
  line-height: 15px;
  flex-shrink: 0;
}
.pl-stage-flag.is-warn {
  color: var(--warning);
  border-color: #f59e0b;
}
.pl-stage-state {
  flex-shrink: 0;
}
.pl-icon-btn {
  width: 20px;
  height: 20px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--app-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
}
.pl-icon-btn:hover {
  color: var(--app-accent-color);
  background: color-mix(in srgb, var(--app-accent-color) 12%, transparent);
}
.pl-stage-body {
  padding: 8px;
  display: flex;
  flex-direction: column;
}
.pl-node {
  position: relative;
  display: flex;
  align-items: stretch;
  gap: 0;
  border: 1px solid var(--app-card-border);
  border-radius: 7px;
  background: var(--app-card-bg);
  cursor: pointer;
  transition:
    border-color var(--dur-fast) var(--ease-out),
    box-shadow var(--dur-fast) var(--ease-out),
    opacity var(--dur-fast) var(--ease-out);
  overflow: hidden;
}
.pl-node:hover {
  border-color: color-mix(in srgb, var(--app-accent-color) 55%, var(--app-card-border));
}
.pl-node.selected {
  border-color: var(--app-accent-color);
  box-shadow: 0 0 0 1px var(--app-accent-color);
}
.pl-node.is-dragging {
  opacity: 0.4;
}
.pl-node.is-drop-target {
  box-shadow: 0 -2px 0 0 var(--app-accent-color);
}
.pl-node.failed {
  border-color: color-mix(in srgb, var(--danger) 60%, var(--app-card-border));
}
.pl-node-bar {
  width: 3px;
  flex-shrink: 0;
  background: #64748b;
}
.pl-node.t-shell .pl-node-bar {
  background: #3b82f6;
}
.pl-node.t-ssh .pl-node-bar {
  background: #f59e0b;
}
.pl-node.t-upload .pl-node-bar {
  background: #10b981;
}
.pl-node.t-download .pl-node-bar {
  background: #06b6d4;
}
.pl-node.t-wait .pl-node-bar {
  background: #8b5cf6;
}
.pl-node.t-http .pl-node-bar {
  background: #ec4899;
}
.pl-node.t-s3_upload .pl-node-bar {
  background: #0ea5e9;
}
.pl-node.t-s3_download .pl-node-bar {
  background: #14b8a6;
}
.pl-node.failed .pl-node-bar {
  background: var(--danger);
}
.pl-node.success .pl-node-bar {
  background: var(--success);
}
.pl-node.running .pl-node-bar {
  background: var(--app-accent-color);
  animation: pl-pulse 1.2s ease-in-out infinite;
}
@keyframes pl-pulse {
  0%, 100% { opacity: 1; }
  50% { opacity: 0.35; }
}
.pl-node-main {
  flex: 1;
  min-width: 0;
  padding: 7px 8px 8px;
}
.pl-node-row {
  display: flex;
  align-items: center;
  gap: 5px;
}
.pl-node-type {
  color: var(--app-text-muted);
  flex-shrink: 0;
}
.pl-node-name {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--app-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-node-script {
  margin: 3px 0 0;
  font-family: var(--app-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
  font-size: 10.5px;
  line-height: 1.45;
  color: var(--app-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-node-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 5px;
}
.pl-node-chip {
  font-size: 10px;
  line-height: 15px;
  padding: 0 5px;
  border-radius: 4px;
  background: var(--app-inset-bg);
  color: var(--app-text-secondary);
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-node-state {
  color: var(--app-accent-color);
  flex-shrink: 0;
}
.pl-node-state-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--app-text-muted);
}
.pl-node-state-dot.success {
  background: var(--success);
}
.pl-node-state-dot.failed {
  background: var(--danger);
}
.pl-node-state-dot.cancelled {
  background: #f59e0b;
}
.pl-node-del {
  opacity: 0;
  margin: 4px 4px 0 0;
  align-self: flex-start;
}
.pl-node:hover .pl-node-del {
  opacity: 1;
}
.pl-task-gap {
  display: flex;
  align-items: center;
  height: 16px;
  padding-left: 12px;
}
.pl-task-line {
  flex: 1;
  height: 1px;
  background: color-mix(in srgb, var(--app-border) 70%, transparent);
}
.pl-task-add-inline {
  width: 15px;
  height: 15px;
  padding: 0;
  border-radius: 50%;
  border: 1px solid var(--app-border);
  background: var(--app-panel-bg);
  color: var(--app-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
  opacity: 0;
  transition: opacity var(--dur-fast) var(--ease-out);
}
.pl-stage:hover .pl-task-add-inline {
  opacity: 0.7;
}
.pl-task-add-inline:hover {
  opacity: 1;
  border-color: var(--app-accent-color);
  color: var(--app-accent-color);
}
.pl-add-task {
  margin-top: 8px;
  width: 100%;
  height: 27px;
  border: 1px dashed var(--app-border);
  border-radius: 6px;
  background: transparent;
  color: var(--app-text-muted);
  font-size: 11.5px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  cursor: pointer;
}
.pl-add-task:hover {
  border-color: var(--app-accent-color);
  color: var(--app-accent-color);
}
.pl-tail-add {
  margin-left: 14px;
  margin-top: 34px;
  width: 62px;
  height: 62px;
  flex-shrink: 0;
  border: 1px dashed var(--app-border);
  border-radius: 10px;
  background: transparent;
  color: var(--app-text-muted);
  display: inline-flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 2px;
  font-size: 11px;
  cursor: pointer;
}
.pl-tail-add:hover {
  border-color: var(--app-accent-color);
  color: var(--app-accent-color);
  background: var(--app-accent-bg);
}
.pl-canvas-empty {
  color: var(--app-text-muted);
  font-size: 12.5px;
  padding: 48px 20px;
}
.pl-spin {
  animation: pl-rotate 1s linear infinite;
}
@keyframes pl-rotate {
  to { transform: rotate(360deg); }
}
.pl-canvas.readonly .pl-node {
  cursor: pointer;
}
/* 审批预览变更标记 */
.pl-stage.mark-added {
  border-color: color-mix(in srgb, var(--success) 62%, var(--app-border));
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--success) 45%, transparent);
}
.pl-stage.mark-removed {
  border-color: color-mix(in srgb, var(--danger) 60%, var(--app-border));
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--danger) 40%, transparent);
  opacity: 0.85;
}
.pl-stage.mark-modified {
  border-color: color-mix(in srgb, #f59e0b 60%, var(--app-border));
  box-shadow: 0 0 0 1px color-mix(in srgb, #f59e0b 38%, transparent);
}
.pl-node.mark-added {
  border-color: color-mix(in srgb, var(--success) 62%, var(--app-border));
  background: color-mix(in srgb, var(--success) 8%, var(--app-card-bg));
}
.pl-node.mark-removed {
  border-style: dashed;
  border-color: color-mix(in srgb, var(--danger) 60%, var(--app-border));
  background: color-mix(in srgb, var(--danger) 6%, var(--app-card-bg));
  opacity: 0.82;
}
.pl-node.mark-removed .pl-node-name {
  text-decoration: line-through;
}
.pl-node.mark-modified {
  border-color: color-mix(in srgb, #f59e0b 60%, var(--app-border));
  background: color-mix(in srgb, #f59e0b 8%, var(--app-card-bg));
}
/* 变更字段高亮：节点里直接标出改了哪几项，脚本行单独着色 */
.pl-stage-name.is-changed {
  color: var(--warning);
}
.pl-node-script.is-changed {
  color: var(--warning);
  font-weight: 600;
}
.pl-node.mark-modified .pl-node-diff .pl-node-chip.changed {
  color: var(--warning);
  font-weight: 600;
  background: color-mix(in srgb, #f59e0b 20%, transparent);
  border: 1px solid color-mix(in srgb, #f59e0b 46%, transparent);
}
</style>
