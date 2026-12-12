<template>
  <el-dialog
    :model-value="open"
    title="Token 已签发（仅此一次）"
    width="560px"
    append-to-body
    :close-on-click-modal="false"
    @update:model-value="(v) => emit('update:open', v)"
  >
    <el-alert type="warning" :closable="false" show-icon title="关闭后无法再查看明文。请立即复制并妥善保存。" />
    <div class="mcp-plain-box">
      <code>{{ token }}</code>
    </div>
    <template #footer>
      <el-button type="primary" @click="emit('copy')">复制 Token</el-button>
      <el-button @click="emit('update:open', false)">我已保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
// 明文令牌只在这里出现一次，所以对话框禁止点遮罩关闭（误触就再也看不到了）。
defineProps({
  open: { type: Boolean, default: false },
  token: { type: String, default: '' },
})
const emit = defineEmits(['update:open', 'copy'])
</script>
