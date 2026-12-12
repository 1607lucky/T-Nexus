<template>
  <el-dialog
    :model-value="open"
    title="YAML 导入 / 导出"
    width="780px"
    append-to-body
    destroy-on-close
    @update:model-value="emit('update:open', $event)"
  >
    <div class="yaml-toolbar">
      <el-button size="small" :disabled="!canExport" @click="emit('export')">从当前流水线导出</el-button>
      <span class="pl-hint">可直接粘贴修改后应用；应用会覆盖当前流水线。</span>
    </div>
    <el-input
      v-model="text"
      type="textarea"
      :rows="24"
      class="pl-code"
      placeholder="name: 发布&#10;stages:&#10;  - name: 构建&#10;    tasks:&#10;      - name: build&#10;        type: shell&#10;        script: npm run build"
    />
    <template #footer>
      <el-button @click="emit('update:open', false)">关闭</el-button>
      <el-button type="primary" :loading="saving" @click="emit('apply')">应用 YAML</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
defineProps({
  open: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  /** 已保存的流水线才能从后端导出 */
  canExport: { type: Boolean, default: false },
})

const emit = defineEmits(['update:open', 'export', 'apply'])

const text = defineModel('text', { type: String, default: '' })

// 组件名用于 devtools 与错误栈定位，避免只显示匿名组件
</script>

<style scoped>
.yaml-toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 8px;
}
.pl-hint {
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.pl-code :deep(textarea) {
  font-family: var(--app-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
  font-size: 12px;
  line-height: 1.55;
}
</style>
