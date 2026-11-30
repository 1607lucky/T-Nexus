<template>
  <div class="pv">
    <header class="pv-head">
      <el-tag size="small" :type="actionMeta.type" effect="dark">{{ actionMeta.label }}</el-tag>
      <span class="pv-name">{{ target?.name || '未命名流水线' }}</span>
      <span v-if="target?.id" class="pv-id">{{ shortId(target.id) }}</span>
      <el-tag v-if="action === 'update' && headerPipeline && !headerPipeline.enabled" size="small" type="info" effect="plain">停用</el-tag>
      <el-tag v-if="headerPipeline?.allowAIRun" size="small" type="warning" effect="plain">AI 可运行</el-tag>
      <el-tag v-if="risky" size="small" type="danger" effect="dark">高风险</el-tag>
      <span class="pv-spacer" />
      <span v-if="counts.added" class="pv-chip added">新增 {{ counts.added }}</span>
      <span v-if="counts.modified" class="pv-chip modified">修改 {{ counts.modified }}</span>
      <span v-if="counts.removed" class="pv-chip removed">删除 {{ counts.removed }}</span>
      <span v-if="counts.modified" class="pv-hint">点击黄色节点可看逐字段改动</span>
      <el-radio-group v-if="hasOld" v-model="version" size="small">
        <el-radio-button label="next">变更后</el-radio-button>
        <el-radio-button label="old">变更前</el-radio-button>
      </el-radio-group>
    </header>

    <p v-if="preview.note" class="pv-source">{{ preview.note }}</p>

    <p v-if="preview.error" class="pv-error" :title="preview.error">
      结构校验未通过：{{ friendlyError(preview.error) }}（放行后保存仍会失败）
    </p>

    <div v-if="preview.blocked" class="pv-blocked">
      {{ preview.blocked }}
    </div>

    <div v-if="warnings.length" class="pv-warn">
      <div class="pv-warn-head">
        <el-icon :size="12"><WarningFilled /></el-icon>
        <span>展开后包含 {{ warnings.length }} 项高风险动作，请逐条确认</span>
      </div>
      <ul class="pv-warn-list">
        <li v-for="w in warnings" :key="w">{{ w }}</li>
      </ul>
    </div>

    <div v-if="changes.length" class="pv-changes">
      <span v-for="c in changes" :key="c" class="pv-change">{{ c }}</span>
    </div>

    <p v-else-if="action === 'update'" class="pv-note">流水线级配置无变化，仅结构有改动时以画布标记为准。</p>

    <div class="pv-canvas">
      <PipelineCanvas
        :key="version"
        :stages="stages"
        :marks="marks"
        :selected="null"
        readonly
        @select="onSelect"
      />
    </div>

    <div v-if="picked" class="pv-detail">
      <div class="pv-detail-head">
        <span class="pv-detail-title">{{ picked.title }}</span>
        <el-tag size="small" :type="markMeta(picked.mark?.kind).type" effect="plain">
          {{ markMeta(picked.mark?.kind).label }}
        </el-tag>
        <span class="pv-spacer" />
        <button type="button" class="pv-close" title="收起详情" @click="picked = null">
          <el-icon :size="12"><Close /></el-icon>
        </button>
      </div>
      <div v-if="picked.fields.length" class="pv-detail-block">
        <span class="pv-detail-label">本次改动（旧 → 新）</span>
        <div class="pv-diff-list">
          <div v-for="f in picked.fields" :key="f.key" class="pv-diff-row">
            <span class="pv-diff-key">{{ changedFieldLabel(f) }}</span>
            <div class="pv-diff-values">
              <pre class="pv-diff-val old">{{ f.old }}</pre>
              <span class="pv-diff-arrow">→</span>
              <pre class="pv-diff-val new">{{ f.new }}</pre>
            </div>
          </div>
        </div>
      </div>
      <template v-if="picked.task">
        <div class="pv-detail-meta">
          <span>{{ taskTypeMeta(picked.task.type).label }}</span>
          <span v-if="picked.task.server">服务器 {{ picked.task.server }}</span>
          <span v-if="picked.task.s3">S3 {{ picked.task.s3 }}</span>
          <span>超时 {{ picked.task.timeoutSecs }}s</span>
          <span v-if="picked.task.retry">重试 {{ picked.task.retry }}</span>
          <span v-if="picked.task.continueOnFail">失败继续</span>
        </div>
        <div v-if="picked.task.envRows?.length" class="pv-detail-block">
          <span class="pv-detail-label">任务环境变量</span>
          <div class="pv-env-list">
            <div v-for="(e, i) in picked.task.envRows" :key="i" class="pv-env-row">
              <code class="pv-env-key">{{ e.key || '（未命名）' }}</code>
              <span class="pv-env-val">{{ e.value }}</span>
              <span v-if="e.note" class="pv-env-note">{{ e.note }}</span>
            </div>
          </div>
        </div>
        <div v-if="isCommandTask(picked.task.type) && expandedScript" class="pv-detail-block">
          <span class="pv-detail-label">变量展开后（实际执行）</span>
          <pre class="pv-script">{{ expandedScript }}</pre>
        </div>
        <div v-else-if="isCommandTask(picked.task.type)" class="pv-detail-block">
          <span class="pv-detail-label">脚本</span>
          <pre class="pv-script">{{ picked.task.script || '（空脚本）' }}</pre>
        </div>
        <div v-if="picked.task.type === 'upload' || picked.task.type === 'download'" class="pv-detail-block">
          <span class="pv-detail-label">{{ picked.task.type === 'upload' ? '上传路径' : '下载路径' }}</span>
          <pre class="pv-script">本机：{{ picked.task.localPath }}{{ '\n' }}远端：{{ picked.task.remotePath }}</pre>
        </div>
        <div v-if="picked.task.type === 's3_upload' || picked.task.type === 's3_download'" class="pv-detail-block">
          <span class="pv-detail-label">{{ picked.task.type === 's3_upload' ? 'S3 上传' : 'S3 下载' }}</span>
          <pre class="pv-script">S3：{{ picked.task.s3 }}{{ '\n' }}本机：{{ picked.task.localPath }}{{ '\n' }}对象键：{{ picked.task.remotePath || '（桶根）' }}</pre>
        </div>
        <div v-if="picked.task.type === 'wait'" class="pv-detail-block">
          <span class="pv-detail-label">等待</span>
          <pre class="pv-script">{{ picked.task.waitSecs }} 秒</pre>
        </div>
        <div v-if="picked.task.type === 'http'" class="pv-detail-block">
          <span class="pv-detail-label">HTTP 检查</span>
          <pre class="pv-script">{{ picked.task.method || 'GET' }} {{ picked.task.url }}{{ '\n' }}期望状态码：{{ picked.task.expectStatus }}
重试间隔：{{ picked.task.intervalSecs }} 秒</pre>
        </div>
      </template>
      <p v-if="picked.mark.note" class="pv-detail-note">{{ picked.mark.note }}</p>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { Close, WarningFilled } from '@element-plus/icons-vue'
import PipelineCanvas from './PipelineCanvas.vue'
import { changedFieldLabel, envPairsFromRows, isCommandTask, markFields, toEditorModel, taskTypeMeta } from '../../utils/pipelineModel'
import { friendlyError } from '../../utils/errorMessage'

const props = defineProps({
  preview: { type: Object, required: true },
})

const ACTION_META = {
  create: { label: '新建流水线', type: 'success' },
  update: { label: '更新流水线', type: 'warning' },
  delete: { label: '删除流水线', type: 'danger' },
  run: { label: '运行流水线', type: '' },
}

const MARK_META = {
  added: { label: '新增', type: 'success' },
  removed: { label: '删除', type: 'danger' },
  modified: { label: '修改', type: 'warning' },
}

const version = ref('next')
const picked = ref(null)

const action = computed(() => props.preview?.action || 'create')
const actionMeta = computed(() => ACTION_META[action.value] || ACTION_META.create)
const target = computed(() => props.preview?.pipeline || null)
const headerPipeline = computed(() => (version.value === 'old' ? props.preview?.current : target.value))
const hasOld = computed(() => action.value === 'update' && !!props.preview?.current)
const changes = computed(() => props.preview?.changes || [])
const warnings = computed(() => props.preview?.warnings || [])
const risky = computed(() => warnings.value.length > 0 || !!props.preview?.blocked)

// 审批列表每秒轮询会重建 preview 对象；仅在切换审批项（目标流水线变化）时重置视图
watch(
  () => `${props.preview?.action || ''}|${props.preview?.pipeline?.id || ''}`,
  () => {
    version.value = 'next'
    picked.value = null
  },
)

const marks = computed(() => {
  if (version.value === 'old') {
    const keep = (props.preview?.marks || []).filter((m) => m.kind === 'modified')
    return [...(props.preview?.oldMarks || []), ...keep]
  }
  return props.preview?.marks || []
})

// 轮询会刷新 preview 对象；结构未变时复用同一份节点模型，避免画布每秒重建、滚动位置丢失
let stagesCacheKey = ''
let stagesCache = []

const stages = computed(() => {
  const src = version.value === 'old' ? props.preview?.current : target.value
  if (!src) return []
  const key = `${version.value}|${JSON.stringify(src.stages || [])}`
  if (key === stagesCacheKey) return stagesCache
  stagesCacheKey = key
  stagesCache = toEditorModel(src).stages
  return stagesCache
})

const counts = computed(() => {
  let added = 0
  let modified = 0
  let removed = 0
  ;(props.preview?.marks || []).forEach((m) => {
    if (m.kind === 'added') added += 1
    else if (m.kind === 'modified') modified += 1
  })
  ;(props.preview?.oldMarks || []).forEach((m) => {
    if (m.kind === 'removed') removed += 1
  })
  return { added, modified, removed }
})

function markMeta(kind) {
  return MARK_META[kind] || { label: '未变更', type: 'info' }
}

function shortId(id) {
  return String(id || '').slice(-8)
}

// 变量展开预览：流水线变量优先，其次任务 env；与后端 expandPipelineVars 顺序一致
const expandedScript = computed(() => {
  const raw = picked.value?.task?.script || ''
  if (!raw.includes('${')) return ''
  const vars = { ...(props.preview?.pipeline?.variables || {}) }
  envPairsFromRows(picked.value?.task?.envRows || []).forEach((p) => {
    vars[p.key] = p.value
  })
  const out = raw.replace(/\$\{([A-Za-z_][A-Za-z0-9_]*)\}/g, (m, k) => (k in vars ? vars[k] : m))
  return out === raw ? '' : out
})

// 点画布节点：展示该任务/阶段的配置与变更明细（不进入编辑）
function onSelect(node) {
  if (!node) {
    picked.value = null
    return
  }
  if (node.kind === 'stage') {
    const stage = stages.value[node.si]
    if (!stage) return
    const mark = stageMarkOf(node.si) || {}
    picked.value = {
      kind: 'stage',
      title: `阶段 ${node.si + 1} / ${stage.name || '未命名阶段'}`,
      task: null,
      fields: markFields(mark),
      mark,
    }
    return
  }
  if (node.kind !== 'task') {
    picked.value = null
    return
  }
  const stage = stages.value[node.si]
  const task = stage?.tasks?.[node.ti]
  if (!task) return
  const mark = ownMark(node.si, node.ti) || stageMarkOf(node.si) || {}
  picked.value = {
    kind: 'task',
    title: `${stage.name || `阶段 ${node.si + 1}`} / ${task.name || `任务 ${node.ti + 1}`}`,
    task,
    fields: markFields(mark),
    mark,
  }
}

// 任务自身的标记（阶段级标记不参与字段明细，避免把阶段改动算到任务上）
function ownMark(si, ti) {
  return marks.value.find((m) => m.stage === si && m.task === ti) || null
}

function stageMarkOf(si) {
  return marks.value.find((m) => m.stage === si && m.task === -1) || null
}
</script>

<style scoped>
.pv {
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-md);
  background: var(--app-inset-bg);
  overflow: hidden;
}
.pv-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  border-bottom: 1px solid var(--app-border);
  background: var(--app-panel-bg);
  flex-wrap: wrap;
}
.pv-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text);
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pv-id {
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 10.5px;
  color: var(--app-text-muted);
}
.pv-spacer {
  flex: 1;
}
.pv-chip {
  font-size: 10.5px;
  font-weight: 600;
  border-radius: 9px;
  padding: 1px 7px;
  border: 1px solid transparent;
}
.pv-chip.added {
  color: var(--success);
  background: color-mix(in srgb, var(--success) 14%, transparent);
  border-color: color-mix(in srgb, var(--success) 38%, transparent);
}
.pv-chip.modified {
  color: var(--warning);
  background: color-mix(in srgb, #f59e0b 14%, transparent);
  border-color: color-mix(in srgb, #f59e0b 38%, transparent);
}
.pv-chip.removed {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 12%, transparent);
  border-color: color-mix(in srgb, var(--danger) 36%, transparent);
}
.pv-hint {
  font-size: 10.5px;
  color: var(--app-text-muted);
}
.pv-error {
  margin: 0;
  padding: 7px 10px;
  font-size: 11.5px;
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 10%, transparent);
  border-bottom: 1px solid var(--app-border);
}
.pv-source {
  margin: 0;
  padding: 5px 10px;
  font-size: 11px;
  line-height: 1.5;
  color: var(--app-text-muted);
  background: color-mix(in srgb, var(--app-text) 3%, transparent);
  border-bottom: 1px solid var(--app-border);
}
.pv-blocked {
  padding: 7px 10px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 16%, transparent);
  border-bottom: 1px solid color-mix(in srgb, var(--danger) 40%, var(--app-border));
}
.pv-warn {
  padding: 7px 10px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, #f59e0b 10%, transparent);
}
.pv-warn-head {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--warning);
}
.pv-warn-list {
  margin: 5px 0 0;
  padding-left: 18px;
  max-height: 96px;
  overflow: auto;
  font-size: 11px;
  line-height: 1.6;
  color: var(--app-text-secondary);
}
.pv-changes {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 6px 10px;
  border-bottom: 1px solid var(--app-border);
}
.pv-change {
  font-size: 11px;
  color: var(--app-text-secondary);
  background: var(--app-panel-bg);
  border: 1px solid var(--app-border);
  border-radius: 5px;
  padding: 1px 6px;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pv-note {
  margin: 0;
  padding: 6px 10px;
  font-size: 11px;
  color: var(--app-text-muted);
  border-bottom: 1px solid var(--app-border);
}
.pv-canvas {
  height: 268px;
  display: flex;
  min-height: 0;
  background: var(--app-bg);
}
.pv-canvas > :deep(.pl-canvas) {
  flex: 1;
  min-height: 0;
}
.pv-detail {
  border-top: 1px solid var(--app-border);
  padding: 8px 10px;
  background: var(--app-panel-bg);
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.pv-detail-head {
  display: flex;
  align-items: center;
  gap: 8px;
}
.pv-detail-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--app-text);
}
.pv-close {
  width: 18px;
  height: 18px;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--app-text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}
.pv-close:hover {
  color: var(--app-accent-color);
  background: color-mix(in srgb, var(--app-accent-color) 12%, transparent);
}
.pv-detail-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  font-size: 10.5px;
  color: var(--app-text-muted);
}
.pv-detail-block {
  display: flex;
  flex-direction: column;
  gap: 3px;
}
.pv-detail-label {
  font-size: 10px;
  font-weight: 600;
  color: var(--app-text-muted);
}
.pv-script {
  margin: 0;
  max-height: 150px;
  overflow: auto;
  padding: 7px 9px;
  border-radius: 6px;
  background: var(--app-inset-bg);
  border: 1px solid var(--app-border);
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 11px;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  color: var(--app-text);
  user-select: text;
}
.pv-detail-note {
  margin: 0;
  font-size: 11px;
  color: var(--app-text-muted);
}
.pv-env-list {
  display: flex;
  flex-direction: column;
  gap: 3px;
  max-height: 120px;
  overflow: auto;
}
.pv-env-row {
  display: flex;
  align-items: baseline;
  gap: 8px;
  font-size: 11px;
}
.pv-env-key {
  flex-shrink: 0;
  color: var(--app-accent-color);
}
.pv-env-val {
  color: var(--app-text);
  overflow-wrap: anywhere;
}
.pv-env-note {
  color: var(--app-text-muted);
}
/* 变更明细：旧值压暗删除线、新值高亮，逐项对齐便于审批 */
.pv-diff-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 190px;
  overflow: auto;
}
.pv-diff-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: 11px;
}
.pv-diff-key {
  flex-shrink: 0;
  width: 96px;
  padding-top: 3px;
  font-weight: 600;
  color: var(--warning);
  overflow-wrap: anywhere;
}
.pv-diff-values {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: flex-start;
  gap: 5px;
}
.pv-diff-val {
  margin: 0;
  flex: 1;
  min-width: 0;
  max-height: 96px;
  overflow: auto;
  padding: 2px 6px;
  border-radius: 4px;
  border: 1px solid transparent;
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 10.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.pv-diff-val.old {
  color: var(--danger);
  background: color-mix(in srgb, var(--danger) 9%, transparent);
  border-color: color-mix(in srgb, var(--danger) 22%, transparent);
  text-decoration: line-through;
  text-decoration-color: color-mix(in srgb, var(--danger) 55%, transparent);
}
.pv-diff-val.new {
  color: var(--success);
  background: color-mix(in srgb, var(--success) 10%, transparent);
  border-color: color-mix(in srgb, var(--success) 28%, transparent);
}
.pv-diff-arrow {
  flex-shrink: 0;
  padding-top: 2px;
  color: var(--app-text-muted);
}
</style>
