<template>
  <div class="bk-status-bar" :class="{ warn: status.due }">
    <span>{{ status.due ? status.hint || '建议尽快备份' : '状态正常' }}</span>
    <span class="sep">·</span>
    <span>上次 {{ lastBackupText }}</span>
    <span class="sep">·</span>
    <span class="inline-ctl">
      提醒
      <el-input-number
        :model-value="remindDays"
        :min="0"
        :max="365"
        size="small"
        controls-position="right"
        @change="(v) => emit('set', { backupRemindDays: v }, true)"
      />
      天
    </span>
  </div>
</template>

<script setup>
// 备份态势条：到期提醒 + 上次备份时间 + 提醒天数。
defineProps({
  status: { type: Object, default: () => ({}) },
  lastBackupText: { type: String, default: '尚未备份' },
  remindDays: { type: Number, default: 0 },
})
const emit = defineEmits(['set'])
</script>
