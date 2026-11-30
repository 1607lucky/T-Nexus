<template>
  <section class="pl-console" :style="{ height: height + 'px' }">
    <div class="pl-console-resizer" title="拖动调整高度" @mousedown="startResize" />
    <header class="pl-console-head">
      <div class="pl-console-title">
        <el-icon :size="13"><Monitor /></el-icon>
        <span>执行输出</span>
        <span v-if="run" class="pl-console-run">#{{ run.id.slice(-8) }}</span>
        <el-tag v-if="run" size="small" :type="statusMeta(run.status).type" effect="light">
          {{ statusMeta(run.status).label }}
        </el-tag>
      </div>
      <div class="pl-console-actions">
        <span v-if="uploadProgress" class="pl-console-progress" :title="uploadProgress.text">
          <el-progress :percentage="uploadProgress.pct" :stroke-width="4" :show-text="false" />
          <span class="pl-console-progress-text">{{ uploadProgress.pct }}%</span>
        </span>
        <el-button
          link
          size="small"
          :type="follow ? 'primary' : 'default'"
          :title="follow ? '自动滚动到最新输出' : '已暂停自动滚动，点击恢复'"
          @click="toggleFollow"
        >
          {{ follow ? '跟随中' : '已暂停' }}
        </el-button>
        <el-button link size="small" :disabled="!text" @click="copyText">复制</el-button>
        <button type="button" class="pl-icon-btn" title="收起输出" @click="$emit('close')">
          <el-icon :size="13"><ArrowDown /></el-icon>
        </button>
      </div>
    </header>

    <div v-if="run" class="pl-console-tabs">
      <button
        type="button"
        class="pl-tab"
        :class="{ on: active === ALL }"
        @click="setActive(ALL)"
      >
        全部
        <span v-if="runningCount" class="pl-tab-count">{{ runningCount }}</span>
      </button>
      <template v-for="(st, si) in run.stages" :key="si">
        <span class="pl-tab-stage">{{ st.name || `阶段 ${si + 1}` }}</span>
        <button
          v-for="(tr, ti) in st.tasks"
          :key="`${si}-${ti}`"
          type="button"
          class="pl-tab"
          :class="{ on: active === keyOf(si, ti) }"
          @click="setActive(keyOf(si, ti))"
        >
          <span class="pl-tab-dot" :class="tr.status" />
          <span class="pl-tab-name">{{ taskName(si, ti) }}</span>
          <span v-if="tr.durationMs" class="pl-tab-dur">{{ formatDuration(tr.durationMs) }}</span>
        </button>
      </template>
    </div>

    <div ref="bodyRef" class="pl-console-body">
      <pre v-if="text" ref="preRef" class="pl-console-pre">{{ text }}</pre>
      <div v-else class="pl-console-empty">
        <template v-if="!run">运行流水线后在此查看每个任务的输出</template>
        <template v-else-if="runningCount">正在执行 {{ runningLabel }}…</template>
        <template v-else>该任务暂无输出</template>
      </div>
      <div v-if="tail" class="pl-console-tail">
        <span class="pl-tail-caret" />
        {{ tail }}
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowDown, Monitor } from '@element-plus/icons-vue'
import { formatDuration, statusMeta } from '../../utils/pipelineModel'

const ALL = 'all'

const props = defineProps({
  run: { type: Object, default: null },
  stages: { type: Array, default: () => [] },
  modelValue: { type: String, default: 'all' },
  height: { type: Number, default: 208 },
})

const emit = defineEmits(['update:modelValue', 'update:height', 'close', 'select'])

const active = ref(props.modelValue || ALL)
const follow = ref(true)
const bodyRef = ref(null)
const preRef = ref(null)
let dragState = null

watch(
  () => props.modelValue,
  (v) => {
    if (v && v !== active.value) active.value = v
  },
)

// 运行切换时回到「全部」
watch(
  () => props.run?.id,
  () => {
    active.value = ALL
    emit('update:modelValue', ALL)
  },
)

const runningCount = computed(() => {
  // 运行已结束就别再把 pending/running 当「正在执行」：失败/取消后未执行的任务会停在 pending
  if (props.run?.status && props.run.status !== 'running' && props.run.status !== 'pending') return 0
  return taskRows.value.filter((r) => r.tr.status === 'running' || r.tr.status === 'pending').length
})

// 扁平化运行结构，便于拼接「全部」输出
const taskRows = computed(() => {
  const rows = []
  ;(props.run?.stages || []).forEach((st, si) => {
    ;(st.tasks || []).forEach((tr, ti) => {
      rows.push({ si, ti, stage: st, tr })
    })
  })
  return rows
})

const runningLabel = computed(() => {
  const live = taskRows.value.filter((r) => r.tr.status === 'running')
  if (live.length) return live.map((r) => taskName(r.si, r.ti)).join('、')
  return '…'
})

const text = computed(() => {
  if (!props.run) return ''
  if (active.value === ALL) {
    return taskRows.value
      .filter((r) => r.tr.startedAt || r.tr.output)
      .map((r) => {
        const meta = [statusMeta(r.tr.status).label]
        if (r.tr.durationMs) meta.push(formatDuration(r.tr.durationMs))
        if (r.tr.exitCode) meta.push(`退出码 ${r.tr.exitCode}`)
        const head = `── ${r.stage.name || `阶段 ${r.si + 1}`} / ${taskName(r.si, r.ti)} · ${meta.join(' · ')} ──`
        const body = r.tr.output || ''
        const err = r.tr.error && !body.includes(r.tr.error) ? `\n${r.tr.error}` : ''
        return `${head}\n${body}${err}`.trimEnd()
      })
      .join('\n\n')
  }
  const row = taskRows.value.find((r) => keyOf(r.si, r.ti) === active.value)
  if (!row) return ''
  return `${row.tr.output || ''}${row.tr.error ? `\n${row.tr.error}` : ''}`.trim()
})

const tail = computed(() => {
  if (props.run?.status && props.run.status !== 'running') return ''
  const row = taskRows.value.find((r) => r.tr.status === 'running' && r.tr.startedAt)
  if (!row) return ''
  return active.value === ALL || active.value === keyOf(row.si, row.ti) ? '运行中' : ''
})

// 上传进度：从运行中任务的进度行里取整体百分比（如「正在上传 3/12 个文件 · … （42%）」）
const uploadProgress = computed(() => {
  if (props.run?.status && props.run.status !== 'running') return null
  for (const row of taskRows.value) {
    if (row.tr.status !== 'running') continue
    const out = String(row.tr.output || '')
    if (!/正在上传|正在计算文件校验/.test(out)) continue
    const m = out.match(/（(\d+)%）/)
    if (!m) continue
    const pct = Math.max(0, Math.min(100, Number(m[1])))
    return { pct, text: out.split('\n')[0] }
  }
  return null
})

function keyOf(si, ti) {
  return `${si}:${ti}`
}

function taskName(si, ti) {
  return props.stages?.[si]?.tasks?.[ti]?.name || `任务 ${si + 1}-${ti + 1}`
}

function setActive(key) {
  active.value = key
  follow.value = true
  emit('update:modelValue', key)
  if (key !== ALL) {
    const [si, ti] = key.split(':').map(Number)
    emit('select', { si, ti })
  }
  scrollToEnd()
}

async function scrollToEnd() {
  await nextTick()
  const el = bodyRef.value
  if (el) el.scrollTop = el.scrollHeight
}

// 输出变化时按「跟随」状态滚动
watch(
  () => text.value,
  () => {
    if (follow.value) scrollToEnd()
  },
)

// 用户往上翻即暂停跟随
function onScroll() {
  const el = bodyRef.value
  if (!el) return
  const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 24
  if (!atBottom && follow.value) follow.value = false
  else if (atBottom && !follow.value) follow.value = true
}

function toggleFollow() {
  follow.value = !follow.value
  if (follow.value) scrollToEnd()
}

async function copyText() {
  const val = text.value
  if (!val) return
  try {
    await navigator.clipboard.writeText(val)
    ElMessage.success('输出已复制')
  } catch {
    ElMessage.error('复制失败，请手动选择文本')
  }
}

// 拖动上边缘调整高度
function startResize(e) {
  dragState = { startY: e.clientY, startH: props.height }
  window.addEventListener('mousemove', onResize)
  window.addEventListener('mouseup', stopResize)
  document.body.style.cursor = 'row-resize'
  document.body.style.userSelect = 'none'
  e.preventDefault()
}

function onResize(e) {
  if (!dragState) return
  const max = Math.max(160, Math.round(window.innerHeight * 0.72))
  const next = Math.min(max, Math.max(96, dragState.startH - (e.clientY - dragState.startY)))
  emit('update:height', next)
}

function stopResize() {
  dragState = null
  window.removeEventListener('mousemove', onResize)
  window.removeEventListener('mouseup', stopResize)
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
}

watch(bodyRef, (el) => {
  if (el) el.addEventListener('scroll', onScroll, { passive: true })
})

onMounted(() => {
  if (text.value) scrollToEnd()
})

onBeforeUnmount(stopResize)
</script>

<style scoped>
.pl-console {
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  min-height: 0;
  border-top: 1px solid var(--app-border);
  background: var(--app-inset-bg);
  position: relative;
}
.pl-console-resizer {
  position: absolute;
  top: -3px;
  left: 0;
  right: 0;
  height: 6px;
  cursor: row-resize;
  z-index: 2;
}
.pl-console-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 4px 10px;
  border-bottom: 1px solid var(--app-border);
  flex-shrink: 0;
}
.pl-console-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--app-text);
  min-width: 0;
}
.pl-console-run {
  font-family: var(--app-font-mono, ui-monospace, monospace);
  font-size: 10.5px;
  font-weight: 400;
  color: var(--app-text-muted);
}
.pl-console-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}
.pl-console-progress {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 128px;
}
.pl-console-progress :deep(.el-progress) { flex: 1; }
.pl-console-progress-text {
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  color: var(--app-text-muted);
  min-width: 30px;
  text-align: right;
}
.pl-console-tabs {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 8px;
  overflow-x: auto;
  overflow-y: hidden;
  border-bottom: 1px solid var(--app-border);
  flex-shrink: 0;
  scrollbar-width: thin;
}
.pl-tab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex-shrink: 0;
  border: 1px solid transparent;
  border-radius: 5px;
  background: transparent;
  color: var(--app-text-secondary);
  font-size: 11px;
  line-height: 18px;
  padding: 1px 7px;
  cursor: pointer;
  max-width: 190px;
}
.pl-tab:hover {
  background: color-mix(in srgb, var(--app-accent-color) 10%, transparent);
}
.pl-tab.on {
  background: var(--app-panel-bg);
  border-color: var(--app-border);
  color: var(--app-text);
  font-weight: 600;
}
.pl-tab-stage {
  font-size: 10px;
  color: var(--app-text-muted);
  padding: 0 2px 0 6px;
  flex-shrink: 0;
}
.pl-tab-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-tab-dur {
  font-size: 9.5px;
  color: var(--app-text-muted);
}
.pl-tab-count {
  min-width: 14px;
  height: 14px;
  padding: 0 4px;
  border-radius: 7px;
  background: color-mix(in srgb, var(--app-accent-color) 22%, transparent);
  font-size: 9.5px;
  line-height: 14px;
  text-align: center;
}
.pl-tab-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--app-text-muted);
  flex-shrink: 0;
}
.pl-tab-dot.running {
  background: var(--accent);
  animation: pl-pulse 1.2s ease-in-out infinite;
}
.pl-tab-dot.success {
  background: var(--success);
}
.pl-tab-dot.failed {
  background: var(--danger);
}
.pl-tab-dot.cancelled {
  background: var(--warning);
}
.pl-tab-dot.skipped {
  background: transparent;
  box-shadow: inset 0 0 0 1px var(--app-border);
}
@keyframes pl-pulse {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.35;
  }
}
.pl-console-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 6px 10px 8px;
  position: relative;
}
.pl-console-pre {
  margin: 0;
  font-family: var(--app-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
  font-size: 11px;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--app-text);
  user-select: text;
}
.pl-console-empty {
  font-size: 11.5px;
  color: var(--app-text-muted);
  padding: 10px 2px;
}
.pl-console-tail {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 10.5px;
  color: var(--app-text-muted);
  padding: 2px 0 0;
}
.pl-tail-caret {
  width: 6px;
  height: 11px;
  background: var(--app-accent-color);
  animation: pl-pulse 1s steps(2, start) infinite;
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
</style>
