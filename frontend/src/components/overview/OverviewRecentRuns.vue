<template>
  <section class="app-card">
    <div class="section-head">
      <div>
        <h3 class="block-label">最近运行</h3>
        <p class="section-hint">最新 {{ runs.length || 0 }} 次流水线执行</p>
      </div>
      <button type="button" class="ov-link" @click="emit('navigate', 'pipelines')">全部</button>
    </div>

    <ul v-if="runs.length" class="ov-list">
      <li v-for="r in runs" :key="r.id">
        <button type="button" class="ov-row" @click="emit('open-run', r)">
          <span class="dot" :class="runMeta(r.status).dot" />
          <span class="ov-row-main">
            <span class="ov-row-title">{{ r.pipelineName || r.pipelineId }}</span>
            <span class="ov-row-sub mono">{{ r.id.slice(0, 8) }} · {{ shortTime(r.startedAt) }}</span>
          </span>
          <span class="ov-state" :class="runMeta(r.status).tone">{{ runMeta(r.status).label }}</span>
        </button>
      </li>
    </ul>

    <div v-else class="ov-empty">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
        <path d="M4 5h5M4 12h9M4 19h5" />
        <circle cx="18" cy="5" r="2" />
        <circle cx="18" cy="18" r="2" />
        <path d="M18 7v9" />
      </svg>
      <span class="app-empty-title">还没有运行记录</span>
      <span class="app-empty-desc">在「流水线」里创建并执行第一条自动化任务。</span>
    </div>
  </section>
</template>

<script setup>
import { runMeta, shortTime } from '../../utils/overviewDigest'

// 最近运行：点一行跳到该次运行的详情（页面处理跳转参数）。
defineProps({
  runs: { type: Array, default: () => [] },
})

const emit = defineEmits(['navigate', 'open-run'])
</script>
