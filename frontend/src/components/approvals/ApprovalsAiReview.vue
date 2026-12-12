<template>
  <div class="ai-review-block">
    <div class="ai-review-head">
      <div class="ai-review-title">
        <span>问问 AI</span>
        <span class="ai-review-hint">辅助核对风险与敏感点，不代替人工决定</span>
      </div>
      <div class="ai-review-actions">
        <el-button v-if="running" size="small" type="danger" plain @click="emit('stop')">停止</el-button>
        <el-button
          size="small"
          type="primary"
          plain
          :loading="starting"
          :disabled="running"
          @click="emit('start')"
        >{{ text ? '重新分析' : '开始分析' }}</el-button>
      </div>
    </div>
    <div v-if="error" class="ai-review-error">{{ error }}</div>
    <div v-else-if="running && !text" class="ai-review-waiting">
      <span class="ai-review-pulse" aria-hidden="true" />
      正在生成精简审核意见…
    </div>
    <MarkdownBody v-else-if="text" class="ai-review-body" :text="text" />
    <div v-else class="ai-review-empty">
      长命令 / 复杂 SQL / 流水线变更容易漏看。可让本机模型从破坏面、敏感数据、环境误伤、回滚可行性等角度先扫一遍。
    </div>
  </div>
</template>

<script setup>
import MarkdownBody from '../ui/MarkdownBody.vue'

// AI 辅助审核面板：四态（生成中 / 有内容 / 出错 / 空）。
// 只负责展示，启动与停止都抛给页面（它要校验模型设置、处理事件流）。
defineProps({
  text: { type: String, default: '' },
  error: { type: String, default: '' },
  running: { type: Boolean, default: false },
  starting: { type: Boolean, default: false },
})

const emit = defineEmits(['start', 'stop'])
</script>
