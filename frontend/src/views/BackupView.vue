<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">备份</h2>
          <p class="page-desc">加密配置 · 本机或对象存储</p>
        </div>
        <div class="head-actions">
          <el-button type="primary" size="small" @click="openExportDlg">导出</el-button>
          <el-button size="small" type="warning" plain :loading="importing" @click="importBackup">导入</el-button>
        </div>
      </div>
    </header>

    <BackupExportDialog
      v-model:open="exportDlg"
      v-model:label="form.backupLabel"
      :name-preview="exportNamePreview"
      :include-audit="includeAudit"
      :exporting="exporting"
      @update:include-audit="(v) => (includeAudit = v)"
      @confirm="confirmExport"
    />

    <div class="page-scroll">
      <BackupStatusBar
        :status="status"
        :last-backup-text="lastBackupText"
        :remind-days="form.backupRemindDays"
        @set="applyField"
      />

      <BackupAutoCard
        :form="form"
        :s3-list="s3List"
        :auto-files="autoFiles"
        :auto-running="autoRunning"
        :restoring-path="restoringPath"
        @set="applyField"
        @pick-dir="pickDir"
        @go-s3="goS3"
        @run-now="runAutoNow"
        @restore-s3="restoreFromS3"
      />
    </div>
  </div>
</template>

<script setup>
import { watch } from 'vue'
import { useBackupSettings } from '../composables/useBackupSettings'
import BackupStatusBar from '../components/backup/BackupStatusBar.vue'
import BackupAutoCard from '../components/backup/BackupAutoCard.vue'
import BackupExportDialog from '../components/backup/BackupExportDialog.vue'

// 备份页只做装配：状态与动作在 useBackupSettings，
// 态势条 / 自动备份卡片 / 导出对话框各一个组件。
// 字段改动统一走 applyField：写进表单，第三个参数为真时立刻保存。
const props = defineProps({ active: { type: Boolean, default: false } })
const emit = defineEmits(['navigate'])

const {
  status,
  form,
  s3List,
  autoFiles,
  autoRunning,
  importing,
  restoringPath,
  exportDlg,
  includeAudit,
  exporting,
  lastBackupText,
  exportNamePreview,
  refresh,
  saveSettings,
  onToggleAuto,
  pickDir,
  openExportDlg,
  confirmExport,
  importBackup,
  restoreFromS3,
  runAutoNow,
  goS3,
} = useBackupSettings({ onNavigate: (target) => emit('navigate', target) })

/**
 * 子组件字段回抛：写入表单，必要时立刻保存
 * @param {object} patch 字段补丁
 * @param {boolean|string} [when] true 表示立即保存；'toggle-auto' 走开关专用流程
 */
function applyField(patch, when) {
  Object.assign(form, patch)
  if (when === 'toggle-auto') {
    onToggleAuto()
    return
  }
  if (when === true) saveSettings()
}

watch(
  () => props.active,
  (v) => {
    if (v) refresh()
  },
  { immediate: true },
)

defineExpose({ refresh })
</script>
