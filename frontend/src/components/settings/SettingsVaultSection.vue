<template>
  <SettingSection id="settings-vault" title="凭据库安全">
    <SettingRow label="当前状态" :desc="summary" control-class="vault-actions">
      <el-button v-if="vault.unlocked && vault.mode === 'master'" size="small" @click="emit('lock')">锁定</el-button>
      <el-button v-if="!vault.unlocked" type="primary" size="small" @click="emit('unlock')">解锁</el-button>
      <el-button v-if="vault.unlocked && vault.mode === 'basic'" size="small" @click="emit('enable-master')">
        启用主密码
      </el-button>
      <el-button
        v-if="vault.unlocked && vault.mode === 'master'"
        size="small"
        type="danger"
        plain
        @click="emit('disable-master')"
      >
        关闭主密码
      </el-button>
    </SettingRow>
    <SettingRow
      label="空闲自动锁定"
      desc="主密码模式下，空闲达到设定分钟后自动锁定；设为 0 表示关闭。"
      control-class="idle-lock"
    >
      <el-input-number
        :model-value="idleMinutes"
        :min="0"
        :max="1440"
        size="small"
        controls-position="right"
        :disabled="vault.mode !== 'master'"
        @change="(v) => emit('save-idle', v)"
      />
      <span class="unit">分钟</span>
    </SettingRow>
    <SettingRow
      v-if="vault.unlocked && vault.mode === 'master'"
      label="修改主密码"
      desc="更换主密码后仍使用同一数据密钥（DEK），无需重加密全部凭据。"
    >
      <el-button size="small" type="primary" plain @click="emit('change-master')">修改</el-button>
    </SettingRow>
  </SettingSection>
</template>

<script setup>
import SettingSection from './SettingSection.vue'
import SettingRow from './SettingRow.vue'

// 凭据库区块：只按状态决定按钮显隐，所有写操作回抛给页面。
defineProps({
  vault: { type: Object, required: true },
  idleMinutes: { type: Number, default: 0 },
  summary: { type: String, default: '' },
})
const emit = defineEmits(['lock', 'unlock', 'enable-master', 'disable-master', 'change-master', 'save-idle'])
</script>
