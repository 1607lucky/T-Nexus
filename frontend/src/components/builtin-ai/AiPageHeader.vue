<template>
  <header class="page-head">
    <div class="head-row">
      <div>
        <h2 class="hub-main-title">内置 AI</h2>
        <p class="page-desc">本机对话助手 · 工具走策略与审批 · 密钥加密落盘</p>
      </div>
      <div class="head-actions">
        <span v-if="quota" class="ai-chip">{{ quota }}</span>
        <span
          v-if="conn"
          class="ai-chip ai-chip--conn"
          :class="conn.ok ? 'ok' : 'bad'"
          :title="conn.detail"
        >{{ conn.label }}</span>
        <span v-if="running && panel === 'chat'" class="ai-chip ai-chip--run">
          <RunPulse />
          {{ runLabel }}
        </span>
        <el-button size="small" :type="panel === 'chat' ? 'primary' : 'default'" @click="emit('panel', 'chat')">对话</el-button>
        <el-button size="small" :type="panel === 'settings' ? 'primary' : 'default'" @click="emit('panel', 'settings')">模型设置</el-button>
      </div>
    </div>
  </header>
</template>

<script setup>
import RunPulse from '../ui/RunPulse.vue'

// 页面抬头：标题 + 三枚状态胶囊 + 面板切换。
// 胶囊只在有内容时出现（未配额不出、未测连不出、未运行不出），判断在页面侧算好。
defineProps({
  quota: { type: String, default: '' },
  conn: { type: Object, default: null },
  running: { type: Boolean, default: false },
  panel: { type: String, default: 'chat' },
  runLabel: { type: String, default: '' },
})
const emit = defineEmits(['panel'])
</script>
