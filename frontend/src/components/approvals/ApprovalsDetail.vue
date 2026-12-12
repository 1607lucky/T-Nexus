<template>
  <section v-if="current" class="app-card detail-card">
    <div class="detail-head">
      <h3 class="block-label" style="margin: 0">详情</h3>
      <span class="countdown" :class="{ urgent: remain < 60 }">
        剩余 {{ formatRemain(remain) }} · 超时自动拒绝
      </span>
    </div>
    <div class="meta-grid">
      <div><span class="mk">时间</span>{{ formatTime(current.createdAt) }}</div>
      <div><span class="mk">工具</span><code>{{ current.tool }}</code></div>
      <div><span class="mk">目标</span><code>{{ current.server || '—' }}</code></div>
      <div><span class="mk">来源</span>{{ current.source || 'MCP' }}</div>
    </div>
    <p class="impact-line">{{ impactOf(current) }}</p>
    <div class="intent-banner" :class="{ missing: !current.intent }">
      <span class="intent-label">目的 intent</span>
      <span class="intent-text">{{ current.intent || '（未填写 — 改动型应被拒绝）' }}</span>
    </div>
    <p v-if="current.reason" class="reason">{{ current.reason }}</p>

    <template v-if="current.pipeline">
      <div class="preview-label">流水线预览（变更标记：绿=新增 / 橙=修改 / 红=删除）</div>
      <PipelinePreview :preview="current.pipeline" />
    </template>
    <template v-else>
      <div class="preview-label">命令 / SQL 预览</div>
      <CodePreview :tool="current.tool" :text="current.preview" :danger="!!current.isDanger" />
    </template>

    <el-collapse v-if="current.paramsJson" class="params-collapse">
      <el-collapse-item title="参数（已脱敏）" name="params">
        <pre class="mono pre">{{ prettyJson(current.paramsJson) }}</pre>
      </el-collapse-item>
    </el-collapse>

    <div v-if="contextRows.length" class="ctx-block">
      <div class="preview-label">该目标最近审计</div>
      <ul class="ctx-list">
        <li v-for="r in contextRows" :key="r.id || r.time + r.tool">
          <span class="ctx-time">{{ formatTime(r.time) }}</span>
          <span class="ctx-tool">{{ r.tool }}</span>
          <span class="badge" :class="r.decision">{{ r.decision || '—' }}</span>
        </li>
      </ul>
    </div>

    <ApprovalsAiReview
      :text="reviewText"
      :error="reviewError"
      :running="reviewRunning"
      :starting="reviewStarting"
      @start="emit('ask-ai')"
      @stop="emit('stop-ai')"
    />

    <div v-if="similarCount > 1" class="similar-banner">
      另有 {{ similarCount - 1 }} 条同类待批（同工具 · 目标 · 摘要）
    </div>
    <div class="detail-actions">
      <el-button type="danger" plain @click="emit('resolve', { id: current.id, allow: false })">拒绝</el-button>
      <el-button v-if="similarCount > 1" type="danger" plain @click="emit('resolve-similar', false)">
        同类一并拒绝 ({{ similarCount }})
      </el-button>
      <el-button type="primary" plain :loading="reviewStarting" :disabled="reviewRunning" @click="emit('ask-ai')">
        问问 AI
      </el-button>
      <el-button v-if="similarCount > 1" type="primary" plain @click="emit('resolve-similar', true)">
        同类一并放行 ({{ similarCount }})
      </el-button>
      <el-button type="primary" @click="emit('resolve', { id: current.id, allow: true })">放行</el-button>
    </div>
  </section>
</template>

<script setup>
import CodePreview from '../CodePreview.vue'
import PipelinePreview from '../pipeline/PipelinePreview.vue'
import ApprovalsAiReview from './ApprovalsAiReview.vue'
import { formatTime } from '../../utils/formatTime'
import { formatRemain, impactOf, prettyJson } from '../../utils/approvalsQueue'

// 审批详情：事实（时间/工具/目标/来源）→ 影响面 → intent → 预览 → 上下文 → AI → 动作。
// 顺序刻意从「最客观」走到「最判断」，让人先看到原始信息再读 AI 意见。
defineProps({
  current: { type: Object, default: null },
  /** 详情项的剩余秒数（页面按本地时钟重算） */
  remain: { type: Number, default: 0 },
  contextRows: { type: Array, default: () => [] },
  similarCount: { type: Number, default: 0 },
  reviewText: { type: String, default: '' },
  reviewError: { type: String, default: '' },
  reviewRunning: { type: Boolean, default: false },
  reviewStarting: { type: Boolean, default: false },
})

const emit = defineEmits(['resolve', 'resolve-similar', 'ask-ai', 'stop-ai'])
</script>
