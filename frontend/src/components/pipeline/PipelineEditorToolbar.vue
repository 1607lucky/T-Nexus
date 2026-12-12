<template>
  <header class="pl-toolbar">
    <div class="pl-toolbar-left">
      <el-button size="small" class="pl-back" @click="emit('back')">
        <el-icon><ArrowLeft /></el-icon>
        流水线
      </el-button>
      <el-input
        v-model="name"
        class="pl-name"
        size="small"
        maxlength="80"
        placeholder="流水线名称"
        :disabled="readonly"
      />
      <el-switch v-model="enabled" size="small" inline-prompt active-text="启用" inactive-text="停用" :disabled="readonly" />
      <span
        v-if="tampered"
        class="pl-unsaved pl-tampered"
        title="定义与平台最后保存的不一致，保存或确认改动后重新建立基线"
      >
        平台外修改
      </span>
      <span v-if="dirty" class="pl-unsaved">{{ hasId ? '有未保存修改' : '未保存' }}</span>
    </div>

    <div class="pl-toolbar-right">
      <el-button size="small" @click="emit('history')">运行历史</el-button>
      <el-button
        size="small"
        :disabled="!hasId"
        :loading="preflighting"
        title="运行前检查：服务器、S3、本机路径与凭据占位符"
        @click="emit('preflight')"
      >
        <el-icon class="btn-ico"><Search /></el-icon>
        预检
      </el-button>
      <el-button
        size="small"
        :type="scheduleEnabled ? 'warning' : 'default'"
        :plain="!!scheduleEnabled"
        :disabled="!hasId || readonly"
        title="定时调度（仅界面可设，AI 改过定义会自动停用）"
        @click="emit('schedule')"
      >
        <el-icon class="btn-ico"><Timer /></el-icon>
        {{ scheduleEnabled ? '定时中' : '定时' }}
      </el-button>
      <el-button size="small" @click="emit('yaml')">YAML</el-button>
      <el-button size="small" type="primary" :loading="saving" :disabled="readonly" @click="emit('save')">保存</el-button>

      <el-button v-if="!running" size="small" type="success" :disabled="!hasId" :loading="starting" @click="emit('run')">
        <el-icon class="btn-ico"><VideoPlay /></el-icon>
        运行
      </el-button>
      <el-button v-else size="small" type="danger" plain @click="emit('cancel')">
        <el-icon class="btn-ico"><Close /></el-icon>
        停止
      </el-button>

      <el-button
        size="small"
        :type="consoleOpen ? 'primary' : 'default'"
        :plain="consoleOpen"
        :disabled="!hasRun"
        title="执行输出控制台"
        @click="emit('toggle-console')"
      >
        <span v-if="running" class="pl-live-dot" />
        <el-icon v-else class="btn-ico"><Monitor /></el-icon>
        输出
      </el-button>
      <el-button
        size="small"
        circle
        :title="inspectorOpen ? '隐藏配置面板' : '显示配置面板'"
        @click="emit('toggle-inspector')"
      >
        <el-icon><Setting /></el-icon>
      </el-button>
      <el-button size="small" circle title="删除流水线" :disabled="!hasId || readonly" @click="emit('remove')">
        <el-icon><Delete /></el-icon>
      </el-button>
    </div>
  </header>
</template>

<script setup>
import { ArrowLeft, Close, Delete, Monitor, Search, Setting, Timer, VideoPlay } from '@element-plus/icons-vue'

// 工具栏整体是「命令条」：不持有任何业务状态，只按入参决定按钮形态并发事件。
// 运行中一律只读（readonly 由父层按运行状态算好），避免改一半被运行覆盖。
defineProps({
  hasId: { type: Boolean, default: false },
  hasRun: { type: Boolean, default: false },
  running: { type: Boolean, default: false },
  readonly: { type: Boolean, default: false },
  dirty: { type: Boolean, default: false },
  tampered: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  starting: { type: Boolean, default: false },
  preflighting: { type: Boolean, default: false },
  scheduleEnabled: { type: Boolean, default: false },
  consoleOpen: { type: Boolean, default: false },
  inspectorOpen: { type: Boolean, default: true },
})

const emit = defineEmits([
  'back',
  'history',
  'preflight',
  'schedule',
  'yaml',
  'save',
  'run',
  'cancel',
  'toggle-console',
  'toggle-inspector',
  'remove',
])

const name = defineModel('name', { type: String, default: '' })
const enabled = defineModel('enabled', { type: Boolean, default: true })

// 组件名用于 devtools 与错误栈定位，避免只显示匿名组件
</script>

<style scoped>
.pl-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--app-border);
  background: var(--app-panel-bg);
  flex-wrap: wrap;
  flex-shrink: 0;
}
.pl-toolbar-left,
.pl-toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.pl-back {
  margin-right: 2px;
}
.pl-name {
  width: 220px;
}
.btn-ico {
  margin-right: 4px;
}
.pl-unsaved {
  font-size: 11px;
  color: var(--warning);
  border: 1px solid color-mix(in oklch, var(--warning) 45%, transparent);
  border-radius: var(--r-md);
  padding: 0 6px;
  line-height: 16px;
}
/* 平台外改动：比「未保存」更醒目，提示需要人工确认 */
.pl-tampered {
  color: var(--danger);
  border-color: color-mix(in oklch, var(--danger) 55%, transparent);
  background: color-mix(in oklch, var(--danger) 10%, transparent);
  font-weight: 600;
}
.pl-live-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--accent);
  margin-right: 5px;
  animation: pl-live 1.2s ease-in-out infinite;
}
@keyframes pl-live {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.3;
  }
}
</style>
