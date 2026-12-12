<template>
  <div v-if="rows.length" class="pl-vars">
    <div v-for="(v, i) in rows" :key="i" class="pl-var-block">
      <div class="pl-var-row">
        <el-input
          v-model="v.key"
          size="small"
          placeholder="KEY"
          :class="{ 'pl-input-invalid': !VAR_KEY_RE.test(String(v.key || '').trim()) }"
          :disabled="readonly"
        />
        <el-input v-model="v.value" size="small" placeholder="值" :disabled="readonly" />
        <button v-if="!readonly" type="button" class="pl-icon-btn" :title="`删除${noun}`" @click="remove(i)">
          <el-icon :size="12"><Delete /></el-icon>
        </button>
      </div>
      <el-input
        v-model="v.note"
        size="small"
        class="pl-var-note"
        maxlength="200"
        placeholder="备注（可选）：这个变量是干什么的"
        :disabled="readonly"
      />
    </div>
  </div>
  <p v-else class="pl-empty-tip">
    <slot name="empty" />
  </p>
</template>

<script setup>
import { Delete } from '@element-plus/icons-vue'
import { VAR_KEY_RE } from '../../utils/pipelineModel'

// 流水线变量与任务环境变量是同一套行结构（key / value / note），
// 之前两处各写一份，改占位文案或校验描边要改两遍；这里只留一份。
//
// rows 用 defineModel 接：行对象本身就属于父层的草稿，
// 子组件就地编辑这些行（v-model 写回同一份对象），删除则回抛给父层，
// 这样「谁持有数据」仍然只有一个答案。
defineProps({
  readonly: { type: Boolean, default: false },
  /** 删除按钮的提示用词（变量 / 环境变量） */
  noun: { type: String, default: '变量' },
})

const emit = defineEmits(['remove'])
const rows = defineModel('rows', { type: Array, default: () => [] })

/**
 * 删除一行（由父层做 splice，保证可选做后续清理）
 * @param {number} index 行号
 */
function remove(index) {
  emit('remove', index)
}
</script>

<style scoped>
.pl-vars {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.pl-var-block {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.pl-var-row {
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 6px;
  align-items: center;
}
.pl-var-note :deep(input) {
  font-size: 11.5px;
}
.pl-empty-tip {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--app-text-muted);
}
.pl-empty-tip code {
  font-family: var(--app-font-mono, ui-monospace, monospace);
  font-size: 11px;
  padding: 0 3px;
  border-radius: 3px;
  background: var(--app-inset-bg, rgba(127, 127, 127, 0.1));
}
.pl-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  padding: 0;
  border: none;
  border-radius: 5px;
  background: transparent;
  color: var(--app-text-muted);
  cursor: pointer;
}
.pl-icon-btn:hover {
  background: color-mix(in oklch, var(--danger) 14%, transparent);
  color: var(--danger);
}
/* 变量名不合法时直接标红边框，不用等保存才提示 */
.pl-input-invalid :deep(.el-input__wrapper) {
  box-shadow: 0 0 0 1px var(--el-color-danger) inset;
}
</style>
