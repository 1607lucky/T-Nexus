<template>
  <el-dialog
    :model-value="open"
    title="出站白名单"
    width="560px"
    append-to-body
    @update:model-value="(v) => emit('update:open', v)"
  >
    <div v-loading="loading">
      <el-checkbox :model-value="disabled" @update:model-value="(v) => emit('update:disabled', v)">
        关闭出站白名单检查
      </el-checkbox>
      <p class="field-hint">每行一个 host（不含协议）；拦截 curl/wget 等访问未列出主机</p>
      <el-input
        :model-value="hostsText"
        type="textarea"
        :rows="10"
        placeholder="github.com&#10;registry.npmjs.org"
        @update:model-value="(v) => emit('update:hostsText', v)"
      />
    </div>
    <template #footer>
      <el-button size="small" @click="emit('update:open', false)">取消</el-button>
      <el-button size="small" type="primary" :loading="saving" @click="emit('save')">保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
// 出站白名单：MCP 全局设置，不属于某台服务器。
defineProps({
  open: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
  hostsText: { type: String, default: '' },
})
const emit = defineEmits(['update:open', 'update:disabled', 'update:hostsText', 'save'])
</script>
