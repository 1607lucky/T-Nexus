<template>
  <el-dialog
    :model-value="open"
    title="Token 工具级禁用"
    width="560px"
    append-to-body
    destroy-on-close
    @update:model-value="(v) => emit('update:open', v)"
  >
    <p class="system-setting-hint" style="margin-bottom:10px">
      勾选后该 Token 调用对应工具会直接拒绝（比整档策略更细）。当前：{{ form.name || '—' }}
    </p>
    <el-input
      :model-value="keyword"
      size="small"
      clearable
      placeholder="筛选工具名"
      style="margin-bottom:10px"
      @update:model-value="(v) => emit('update:keyword', v)"
    />
    <el-checkbox-group :model-value="form.deniedTools" class="mcp-denied-tools" @update:model-value="(v) => emit('update:denied', v)">
      <el-checkbox v-for="t in options" :key="t.name" :label="t.name">
        <code class="mono">{{ t.name }}</code>
        <span class="tool-desc">{{ t.title }}</span>
      </el-checkbox>
    </el-checkbox-group>
    <template #footer>
      <el-button @click="emit('update:open', false)">取消</el-button>
      <el-button type="primary" :loading="saving" @click="emit('save')">保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
// 工具级禁用：勾选集回抛给 composable，避免在组件里直接改 form 的数组。
defineProps({
  open: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  form: { type: Object, required: true },
  options: { type: Array, default: () => [] },
  keyword: { type: String, default: '' },
})
const emit = defineEmits(['update:open', 'update:keyword', 'update:denied', 'save'])
</script>
