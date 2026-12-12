<template>
  <el-dialog
    :model-value="open"
    title="生成临时访问链接"
    width="560px"
    append-to-body
    destroy-on-close
    @update:model-value="(v) => emit('update:open', v)"
  >
    <el-form label-position="top" size="small">
      <el-form-item label="存储">
        <el-input :model-value="target" disabled />
      </el-form-item>
      <el-form-item label="对象键" required>
        <el-input :model-value="form.key" placeholder="例如 backups/app.tar.gz" @update:model-value="(v) => emit('set', 'key', v)" @keyup.enter="emit('generate')" />
      </el-form-item>
      <div class="s3-link-row">
        <el-form-item label="链接用途">
          <el-radio-group :model-value="form.method" @update:model-value="(v) => emit('set', 'method', v)">
            <el-radio-button v-for="m in LINK_METHODS" :key="m.value" :value="m.value">{{ m.label }}</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="有效期">
          <el-select :model-value="form.expires" style="width:140px" @change="(v) => emit('set', 'expires', v)">
            <el-option v-for="e in LINK_EXPIRES" :key="e.value" :label="e.label" :value="e.value" />
          </el-select>
        </el-form-item>
      </div>
      <el-alert
        type="warning"
        :closable="false"
        show-icon
        title="链接自带签名，有效期内任何拿到它的人都能直接访问；PUT 链接等于临时写权限，注意不要外传。"
      />
      <el-form-item v-if="result" label="链接" style="margin-top:12px">
        <el-input :model-value="result.url" type="textarea" :rows="3" readonly />
        <div class="s3-link-actions">
          <el-button size="small" @click="emit('copy')">复制链接</el-button>
          <span class="s3-link-expire">有效期至 {{ result.expiresAt }}</span>
        </div>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="emit('update:open', false)">关闭</el-button>
      <el-button type="primary" :loading="loading" :disabled="!String(form.key || '').trim()" @click="emit('generate')">
        生成链接
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { LINK_EXPIRES, LINK_METHODS } from '../../utils/s3Storage'

// 预签名链接：只签 URL，不读写对象内容，所以这里只有「用途 + 有效期」两个选项。
defineProps({
  open: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  target: { type: String, default: '' },
  form: { type: Object, required: true },
  result: { type: Object, default: null },
})
const emit = defineEmits(['update:open', 'set', 'generate', 'copy'])
</script>
