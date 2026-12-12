<template>
  <el-dialog
    :model-value="open"
    title="套用策略模板"
    width="520px"
    append-to-body
    destroy-on-close
    @update:model-value="(v) => emit('update:open', v)"
  >
    <p class="field-hint">将选中的 {{ count }} 台服务器统一设为下列预设之一。</p>
    <div class="srv-tpl-list">
      <button
        v-for="t in templates"
        :key="t.id"
        type="button"
        class="srv-tpl-card"
        :disabled="applying"
        @click="emit('apply', t.id)"
      >
        <strong>{{ t.label }}</strong>
        <span>{{ t.hint }}</span>
      </button>
    </div>
    <template #footer>
      <el-button @click="emit('update:open', false)">取消</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
// 批量套用策略模板：模板与选中数量由页面传，组件只回抛「套哪个」。
defineProps({
  open: { type: Boolean, default: false },
  templates: { type: Array, default: () => [] },
  count: { type: Number, default: 0 },
  applying: { type: Boolean, default: false },
})
const emit = defineEmits(['update:open', 'apply'])
</script>
