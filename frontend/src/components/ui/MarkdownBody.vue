<template>
  <!-- eslint-disable-next-line vue/no-v-html -- 内容经 utils/markdown 的 DOMPurify 白名单净化后才渲染 -->
  <div class="md-body" v-html="html" />
</template>

<script setup>
import { computed } from 'vue'
import { renderMarkdown, renderMarkdownCached } from '../../utils/markdown'

// Markdown 正文的唯一出口。
// 之前对话气泡与审核意见各自 v-html + 各自写一份 .ai-md :deep(...) 排版，
// 改一次字号要改两处且已经漂过；这里统一走 md-body，排版只有 styles/markdown.css 一份。
const props = defineProps({
  text: { type: String, default: '' },
  // live 为真表示正文仍在流式追加：半成品每拍都在变，不进缓存
  live: { type: Boolean, default: false },
})

const html = computed(() => (props.live ? renderMarkdown(props.text) : renderMarkdownCached(props.text)))
</script>
