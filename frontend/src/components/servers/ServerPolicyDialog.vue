<template>
  <el-dialog
    :model-value="open"
    title="AI 策略"
    width="480px"
    append-to-body
    destroy-on-close
    @update:model-value="(v) => emit('update:open', v)"
  >
    <el-form label-position="top" size="small">
      <el-form-item label="服务器">
        <el-input :model-value="form.alias" disabled />
      </el-form-item>
      <el-form-item label="AI 策略">
        <el-select :model-value="form.aiPolicy" style="width:100%" @change="(v) => emit('set', 'aiPolicy', v)">
          <el-option v-for="p in policies" :key="p.value" :label="p.label" :value="p.value" />
        </el-select>
      </el-form-item>
      <el-form-item v-if="form.aiPolicy === 'allowlist'" label="AI 白名单">
        <el-input
          :model-value="form.aiAllowlistText"
          type="textarea"
          :rows="4"
          placeholder="每行一条命令前缀或正则；只读命中才 auto，改动仍审批"
          @update:model-value="(v) => emit('set', 'aiAllowlistText', v)"
        />
      </el-form-item>
      <el-form-item label="sudo">
        <el-switch
          :model-value="form.aiAllowSudo"
          active-text="允许"
          inactive-text="禁止"
          @update:model-value="(v) => emit('set', 'aiAllowSudo', v)"
        />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="emit('update:open', false)">取消</el-button>
      <el-button type="primary" :loading="saving" @click="emit('save')">保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { POLICY_OPTIONS } from '../../utils/serverForm'

// 单台服务器的策略编辑：与编辑对话框共用字段名，但不碰凭据。
defineProps({
  open: { type: Boolean, default: false },
  form: { type: Object, required: true },
  saving: { type: Boolean, default: false },
})
const emit = defineEmits(['update:open', 'set', 'save'])

const policies = POLICY_OPTIONS
</script>
