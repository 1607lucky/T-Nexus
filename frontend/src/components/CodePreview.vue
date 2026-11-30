<template>
  <div class="code-preview" :class="[{ danger }, kind]">
    <div v-if="kind !== 'empty'" class="toolbar">
      <span class="tag">{{ tagLabel }}</span>
      <el-button link size="small" type="primary" @click="copy">复制</el-button>
    </div>
    <pre
      class="mono body"
      :class="{ danger }"
      v-html="html"
    />
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { ElMessage } from 'element-plus'
import { prepareApprovalPreview } from '../utils/sqlPreview'

const props = defineProps({
  tool: { type: String, default: '' },
  text: { type: String, default: '' },
  danger: { type: Boolean, default: false },
})

const prepared = computed(() => prepareApprovalPreview(props.tool, props.text))
const kind = computed(() => prepared.value.kind)
const html = computed(() => prepared.value.html || '—')
const tagLabel = computed(() => {
  if (kind.value === 'sql') return 'SQL · 已格式化'
  if (kind.value === 'shell') return 'Shell · 已格式化'
  return '预览'
})

async function copy() {
  const text = prepared.value.plain || props.text || ''
  if (!text) {
    ElMessage.warning('无可复制内容')
    return
  }
  try {
    await navigator.clipboard.writeText(text)
    ElMessage.success('已复制')
  } catch {
    try {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.setAttribute('readonly', '')
      ta.style.position = 'fixed'
      ta.style.left = '-9999px'
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
      ElMessage.success('已复制')
    } catch {
      ElMessage.error('复制失败')
    }
  }
}
</script>

<style scoped>
.code-preview {
  border-radius: var(--app-radius-md);
  background: var(--app-inset-bg);
  border-left: 3px solid var(--app-accent-color, #3b82f6);
  overflow: hidden;
}
.code-preview.danger {
  border-left-color: #dc2626;
}
.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 4px 10px;
  border-bottom: 1px solid var(--app-border);
  background: color-mix(in srgb, var(--app-panel-bg) 70%, var(--app-inset-bg));
}
.tag {
  font-size: 11px;
  font-weight: 600;
  color: var(--app-text-muted);
  letter-spacing: 0.02em;
}
.mono {
  font-family: var(--app-font-mono, ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace);
  font-size: 12.5px;
  line-height: 1.55;
}
.body {
  margin: 0;
  padding: 12px 14px;
  max-height: 360px;
  overflow: auto;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  tab-size: 2;
  color: var(--app-text);
  user-select: text;
  -webkit-user-select: text;
}
.body :deep(*) {
  white-space: inherit;
  user-select: text;
  -webkit-user-select: text;
}

.body :deep(.sql-kw),
.body :deep(.sh-kw) {
  color: #2563eb;
  font-weight: 700;
}
.body :deep(.sql-string),
.body :deep(.sh-string) {
  color: #b45309;
}
.body :deep(.sql-number),
.body :deep(.sh-number) {
  color: #0d9488;
}
.body :deep(.sql-comment),
.body :deep(.sh-comment) {
  color: var(--app-text-muted);
  font-style: italic;
}
.body :deep(.sql-ident) {
  color: #7c3aed;
}
.body :deep(.sh-flag) {
  color: #0f766e;
}
.body :deep(.sh-op) {
  color: #dc2626;
  font-weight: 700;
}
.body :deep(.sh-var) {
  color: #7c3aed;
}

html.dark .body :deep(.sql-kw),
html.dark .body :deep(.sh-kw) { color: #93c5fd; }
html.dark .body :deep(.sql-string),
html.dark .body :deep(.sh-string) { color: #fbbf24; }
html.dark .body :deep(.sql-number),
html.dark .body :deep(.sh-number) { color: #5eead4; }
html.dark .body :deep(.sql-ident),
html.dark .body :deep(.sh-var) { color: #c4b5fd; }
html.dark .body :deep(.sh-flag) { color: #5eead4; }
html.dark .body :deep(.sh-op) { color: #fca5a5; }
</style>
