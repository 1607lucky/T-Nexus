<template>
  <el-dialog v-model="open" title="运行前检查" width="640px" append-to-body>
    <div v-if="!result" class="pref-empty">正在检查…</div>
    <template v-else>
      <el-alert
        :type="result.ok ? 'success' : 'error'"
        :closable="false"
        show-icon
        :title="result.ok
          ? `检查通过（${result.deep ? '已拨测端口与 Bucket' : '快速检查'}）`
          : '发现阻断问题，运行会被拒绝'"
      />
      <ul v-if="result.issues?.length" class="pref-list">
        <li v-for="(it, idx) in result.issues" :key="idx" :class="it.level">
          <span class="pref-badge">{{ it.level === 'error' ? '阻断' : '提示' }}</span>
          <span class="pref-where">{{ it.taskName || '流水线' }}</span>
          <span class="pref-msg">{{ it.message }}</span>
        </li>
      </ul>
      <p v-else class="pref-empty">没有发现问题</p>
    </template>
    <template #footer>
      <el-button size="small" @click="open = false">关闭</el-button>
      <el-button size="small" :loading="loading" @click="emit('deep-check')">深度检查（拨测端口）</el-button>
      <el-button size="small" type="success" :disabled="!result?.ok || running" @click="emit('proceed')">
        立即运行
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup>
defineProps({
  result: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  /** 已在运行时不能再点「立即运行」 */
  running: { type: Boolean, default: false },
})

const emit = defineEmits(['deep-check', 'proceed'])
const open = defineModel('open', { type: Boolean, default: false })

// 组件名用于 devtools 与错误栈定位，避免只显示匿名组件
</script>

<style scoped>
.pref-list {
  list-style: none;
  margin: 12px 0 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 320px;
  overflow: auto;
}
.pref-list li {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  font-size: 12px;
  line-height: 1.5;
}
.pref-badge {
  flex-shrink: 0;
  padding: 0 6px;
  border-radius: 4px;
  font-size: 11px;
  line-height: 18px;
}
.pref-list li.error .pref-badge {
  background: var(--el-color-danger-light-8);
  color: var(--el-color-danger);
}
.pref-list li.warn .pref-badge {
  background: var(--el-color-warning-light-8);
  color: var(--el-color-warning);
}
.pref-where {
  flex-shrink: 0;
  color: var(--app-text);
  font-weight: 600;
}
.pref-msg {
  color: var(--app-text-secondary);
  word-break: break-all;
}
.pref-empty {
  margin: 12px 0 0;
  font-size: 12px;
  color: var(--app-text-secondary);
}
</style>
