<template>
  <el-dialog
    :model-value="open"
    width="420px"
    append-to-body
    destroy-on-close
    class="backup-export-dlg"
    :show-close="true"
    @update:model-value="(v) => emit('update:open', v)"
  >
    <template #header>
      <div class="bk-ex-head">
        <strong>导出备份</strong>
        <span>确认标识与打包内容</span>
      </div>
    </template>
    <label class="bk-ex-label-field">
      <span>标识 <em>*</em></span>
      <el-input
        :model-value="label"
        size="small"
        maxlength="64"
        clearable
        placeholder="如 prod / 办公本机"
        @update:model-value="(v) => emit('update:label', v)"
      />
      <span class="bk-ex-label-preview">文件名：{{ namePreview }}</span>
    </label>
    <div class="bk-ex-options" role="radiogroup" aria-label="导出内容">
      <button
        type="button"
        class="bk-ex-opt"
        :class="{ on: !includeAudit }"
        role="radio"
        :aria-checked="!includeAudit"
        @click="emit('update:includeAudit', false)"
      >
        <span class="bk-ex-opt-title">仅配置</span>
        <span class="bk-ex-opt-desc">加密配置与凭据，体积小</span>
      </button>
      <button
        type="button"
        class="bk-ex-opt"
        :class="{ on: includeAudit }"
        role="radio"
        :aria-checked="includeAudit"
        @click="emit('update:includeAudit', true)"
      >
        <span class="bk-ex-opt-title">含审计</span>
        <span class="bk-ex-opt-desc">额外带上审计日志，文件更大</span>
      </button>
    </div>
    <template #footer>
      <el-button @click="emit('update:open', false)">取消</el-button>
      <el-button type="primary" :loading="exporting" @click="emit('confirm')">
        {{ includeAudit ? '导出（含审计）' : '导出' }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup>
// 导出对话框：两张卡片当单选按钮用（比 radio 更能放得下「体积小 / 文件更大」的解释）。
defineProps({
  open: { type: Boolean, default: false },
  label: { type: String, default: '' },
  namePreview: { type: String, default: '' },
  includeAudit: { type: Boolean, default: false },
  exporting: { type: Boolean, default: false },
})
const emit = defineEmits(['update:open', 'update:label', 'update:includeAudit', 'confirm'])
</script>
