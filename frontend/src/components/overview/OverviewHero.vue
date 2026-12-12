<template>
  <header class="ov-hero">
    <div class="ov-hero-text">
      <div class="ov-eyebrow">
        <span class="dot" :class="online ? 'on pulse' : 'off'" />
        <span>{{ online ? 'MCP 服务在线' : 'MCP 服务离线' }}</span>
        <span class="ov-sep" aria-hidden="true" />
        <time>{{ dateLabel }}</time>
      </div>
      <h1 class="ov-title">{{ title }}</h1>
      <p class="ov-desc">{{ desc }}</p>
    </div>
    <div class="ov-hero-actions">
      <button type="button" class="btn btn-sm" :disabled="loading" @click="emit('refresh')">
        <svg :class="{ spinning: loading }" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M21 12a9 9 0 11-3-6.7" />
          <path d="M21 4v5h-5" />
        </svg>
        刷新
      </button>
      <button type="button" class="btn btn-sm btn-soft" @click="emit('navigate', 'mcp')">
        接入配置
      </button>
    </div>
  </header>
</template>

<script setup>
// 概览页头：在线状态 + 日期 + 一句话结论 + 刷新/接入。
// 结论文案由 useOverviewData 统一给出，这里只负责摆位置。
defineProps({
  online: { type: Boolean, default: false },
  dateLabel: { type: String, default: '' },
  title: { type: String, default: '' },
  desc: { type: String, default: '' },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['refresh', 'navigate'])
</script>
