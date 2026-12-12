<template>
  <div class="audit-expand">
    <div class="audit-meta-grid">
      <div><span class="audit-mk">ID</span><code>{{ row.id || '—' }}</code></div>
      <div><span class="audit-mk">来源</span>{{ row.source || '—' }}</div>
      <div><span class="audit-mk">调用方</span>{{ row.caller || '—' }}</div>
      <div><span class="audit-mk">耗时</span>{{ row.ms != null ? row.ms + ' ms' : '—' }}</div>
      <div class="span-2"><span class="audit-mk">原因</span>{{ row.reason || '—' }}</div>
      <div v-if="row.sensitiveIds?.length" class="span-2">
        <span class="audit-mk">敏感库</span>
        <code v-for="sid in row.sensitiveIds" :key="sid" class="audit-sid">{{ sid }}</code>
      </div>
    </div>

    <div class="audit-block" @click.stop>
      <div class="audit-block-head">
        <b>操作预览</b>
        <span class="audit-pv-tip">还原该次调用要执行的内容</span>
      </div>
      <div v-if="state?.loading" class="audit-pv-status">正在还原…</div>
      <AuditPreview v-else-if="state?.preview" :preview="state.preview" />
      <p v-else class="audit-pv-status">{{ state?.error || '该记录无法还原预览' }}</p>
    </div>

    <div class="audit-block">
      <div class="audit-block-head">
        <b>参数</b>
        <el-button text size="small" @click.stop="emit('copy', row.params)">复制</el-button>
      </div>
      <pre class="audit-mono">{{ prettyJson(row.params) || '—' }}</pre>
    </div>

    <div class="audit-block">
      <div class="audit-block-head">
        <b>结果</b>
        <el-button text size="small" @click.stop="emit('copy', row.result)">复制</el-button>
      </div>
      <pre class="audit-mono">{{ prettyJson(row.result) || '—' }}</pre>
    </div>
  </div>
</template>

<script setup>
import AuditPreview from '../AuditPreview.vue'
import { prettyJson } from '../../utils/auditDigest'

// 审计展开详情：元信息 + 按需还原的操作预览 + 参数/结果原文。
// 预览状态由页面缓存持有（previews[key]），组件只按状态渲染三种形态。
defineProps({
  row: { type: Object, required: true },
  state: { type: Object, default: null },
})
const emit = defineEmits(['copy'])
</script>
