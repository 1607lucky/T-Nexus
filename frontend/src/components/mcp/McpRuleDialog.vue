<template>
  <el-dialog
    :model-value="open"
    :title="`${clientName} 规则（复制粘贴）`"
    width="640px"
    append-to-body
    @update:model-value="(v) => emit('update:open', v)"
  >
    <p class="system-setting-hint" style="margin-bottom:8px">
      复制后粘贴到 {{ clientName }} 的 User Rules / 项目 Rules。正文不含文件标记，可直接用。
    </p>
    <el-input :model-value="text" type="textarea" :rows="14" readonly class="mcp-rule-preview" />
    <template #footer>
      <el-button type="primary" @click="emit('copy')">复制</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
// 规则预览：只支持复制的客户端（如 Cursor 一类以 User Rules 为载体的）走这条路。
defineProps({
  open: { type: Boolean, default: false },
  clientName: { type: String, default: 'Cursor' },
  text: { type: String, default: '' },
})
const emit = defineEmits(['update:open', 'copy'])
</script>
