<template>
  <header class="app-topbar">
    <!-- macOS 红绿灯右侧保持纯空白：仅作为窗口拖拽区，不放任何元素 -->
    <div class="tb-spacer" />

    <button
      type="button"
      class="tb-status"
      :class="{ on: online }"
      :title="online ? `MCP 服务在线${httpUrl ? '：' + httpUrl : ''}` : 'MCP 服务离线，点击前往接入设置'"
      @click="$emit('change-view', 'mcp')"
    >
      <span class="dot" :class="online ? 'on pulse' : 'off'" />
      <span class="tb-status-text">{{ online ? 'MCP 在线' : 'MCP 离线' }}</span>
      <span v-if="online && httpUrl" class="tb-status-url">{{ shortUrl }}</span>
    </button>
  </header>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  online: { type: Boolean, default: false },
  httpUrl: { type: String, default: '' },
})
defineEmits(['change-view'])

const shortUrl = computed(() => {
  const url = props.httpUrl || ''
  return url.replace(/^https?:\/\//, '')
})
</script>

<style scoped>
.tb-spacer { flex: 1; }

.tb-status {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 26px;
  padding: 0 10px;
  border-radius: var(--r-full);
  border: 1px solid var(--hairline);
  background: var(--surface-2);
  color: var(--muted);
  font-size: var(--fs-sm);
  white-space: nowrap;
  transition: border-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out), background var(--dur-fast) var(--ease-out);
}
.tb-status:hover { border-color: var(--border-strong); color: var(--fg-2); }
.tb-status.on {
  border-color: color-mix(in oklch, var(--accent) 30%, transparent);
  background: color-mix(in oklch, var(--accent) 10%, transparent);
  color: var(--accent);
}
.tb-status-url {
  font-family: var(--font-mono);
  font-size: 10.5px;
  color: color-mix(in oklch, var(--accent) 72%, var(--muted));
  max-width: 160px;
  overflow: hidden;
  text-overflow: ellipsis;
}

@media (max-width: 860px) {
  .tb-status-text,
  .tb-status-url { display: none; }
}
</style>
