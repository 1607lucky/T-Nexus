<template>
  <div class="ap">
    <div class="ap-head">
      <span class="ap-label">{{ preview?.label || '操作预览' }}</span>
      <el-tag v-if="preview?.danger" size="small" type="warning" effect="plain">改动型操作</el-tag>
      <span class="ap-spacer" />
      <span class="ap-tool">{{ preview?.tool }}</span>
    </div>

    <PipelinePreview v-if="preview?.kind === 'pipeline' && preview?.pipeline" :preview="preview.pipeline" />

    <template v-else-if="preview?.kind !== 'json'">
      <CodePreview :tool="preview?.tool || ''" :text="preview?.text || ''" :danger="!!preview?.danger" />
    </template>

    <template v-else>
      <pre class="ap-json">{{ pretty(preview?.text) }}</pre>
    </template>

    <div v-if="preview?.meta?.length" class="ap-meta">
      <div v-for="f in preview.meta" :key="f.label" class="ap-meta-row">
        <span class="ap-mk">{{ f.label }}</span>
        <span class="ap-mv">{{ f.value }}</span>
      </div>
    </div>

    <p v-if="preview?.note" class="ap-note">{{ preview.note }}</p>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import CodePreview from './CodePreview.vue'
import PipelinePreview from './pipeline/PipelinePreview.vue'

const props = defineProps({
  preview: { type: Object, default: null },
})

const label = computed(() => props.preview?.label || '')

function pretty(s) {
  const raw = String(s || '').trim()
  if (!raw) return '—'
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}
</script>

<style scoped>
.ap {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.ap-head {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
}
.ap-label {
  font-weight: 600;
  color: var(--app-text-secondary);
}
.ap-spacer {
  flex: 1;
}
.ap-tool {
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 10.5px;
  color: var(--app-text-muted);
}
.ap-json {
  margin: 0;
  padding: 10px 12px;
  max-height: 260px;
  overflow: auto;
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 11.5px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-inset-bg);
  color: var(--app-text);
  user-select: text;
}
.ap-meta {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px 16px;
  font-size: 11.5px;
}
.ap-meta-row {
  display: flex;
  gap: 8px;
  min-width: 0;
}
.ap-mk {
  flex-shrink: 0;
  min-width: 72px;
  color: var(--app-text-muted);
}
.ap-mv {
  min-width: 0;
  color: var(--app-text);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
.ap-note {
  margin: 0;
  font-size: 11px;
  line-height: 1.5;
  color: var(--app-text-muted);
}
</style>
