<template>
  <section class="app-card ov-service" :class="{ 'ov-service--full': full }">
    <div class="section-head">
      <div>
        <h3 class="block-label">服务状态</h3>
        <p class="section-hint">MCP HTTP 接入点</p>
      </div>
      <span class="status-pill" :class="{ on: online }">
        <span class="dot" :class="online ? 'on pulse' : 'off'" />
        {{ online ? '在线' : '离线' }}
      </span>
    </div>

    <div class="ov-kv-list">
      <div class="ov-kv">
        <span class="ov-k">HTTP 端点</span>
        <button
          type="button"
          class="ov-v ov-copy mono"
          :disabled="!status.httpUrl"
          :title="status.httpUrl ? '点击复制' : '服务未启动'"
          @click="emit('copy-endpoint')"
        >
          <span class="ov-copy-text">{{ status.httpUrl || '—' }}</span>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
            <rect x="9" y="9" width="11" height="11" rx="2" />
            <path d="M5 15V5a2 2 0 012-2h8" />
          </svg>
        </button>
      </div>
      <div class="ov-kv">
        <span class="ov-k">监听范围</span>
        <span class="ov-v">{{ status.bindLan ? '局域网可访问' : '仅本机' }}</span>
      </div>
      <div class="ov-kv">
        <span class="ov-k">工具 / 令牌</span>
        <span class="ov-v mono">{{ status.toolCount || 0 }} / {{ status.tokenCount || 0 }}</span>
      </div>
      <div class="ov-kv">
        <span class="ov-k">启动时间</span>
        <span class="ov-v mono">{{ status.startedAt ? formatTime(status.startedAt) : '—' }}</span>
      </div>
    </div>

    <p v-if="!online" class="ov-note">
      服务未运行，MCP 客户端暂时无法连接。启动后即可发现工具、资产与流水线。
    </p>

    <div class="ov-service-foot">
      <button type="button" class="btn btn-sm btn-ghost" @click="emit('navigate', 'mcp')">
        打开接入设置
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M5 12h14" />
          <path d="M13 6l6 6-6 6" />
        </svg>
      </button>
    </div>
  </section>
</template>

<script setup>
import { formatTime } from '../../utils/formatTime'

// 服务状态卡：端点 / 监听范围 / 工具令牌数 / 启动时间。
// 复制端点会写剪贴板并弹提示，属于「动作」，抛给页面做，组件保持只读。
defineProps({
  status: { type: Object, default: () => ({}) },
  online: { type: Boolean, default: false },
  /** 占满整行（有待审时用） */
  full: { type: Boolean, default: false },
})

const emit = defineEmits(['navigate', 'copy-endpoint'])
</script>
