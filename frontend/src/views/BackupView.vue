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

    <el-dialog
      v-model="exportDlg"
      width="420px"
      append-to-body
      destroy-on-close
      class="backup-export-dlg"
      :show-close="true"
    >
      <template #header>
        <div class="ex-head">
          <strong>导出备份</strong>
          <span>确认标识与打包内容</span>
        </div>
      </template>
      <label class="ex-label-field">
        <span>标识 <em>*</em></span>
        <el-input
          v-model="form.backupLabel"
          size="small"
          maxlength="64"
          clearable
          placeholder="如 prod / 办公本机"
        />
        <span class="ex-label-preview">文件名：{{ exportNamePreview }}</span>
      </label>
      <div class="ex-options" role="radiogroup" aria-label="导出内容">
        <button
          type="button"
          class="ex-opt"
          :class="{ on: !includeAudit }"
          role="radio"
          :aria-checked="!includeAudit"
          @click="includeAudit = false"
        >
          <span class="ex-opt-title">仅配置</span>
          <span class="ex-opt-desc">加密配置与凭据，体积小</span>
        </button>
        <button
          type="button"
          class="ex-opt"
          :class="{ on: includeAudit }"
          role="radio"
          :aria-checked="includeAudit"
          @click="includeAudit = true"
        >
          <span class="ex-opt-title">含审计</span>
          <span class="ex-opt-desc">额外带上审计日志，文件更大</span>
        </button>
      </div>
      <template #footer>
        <el-button @click="exportDlg = false">取消</el-button>
        <el-button type="primary" :loading="exporting" @click="confirmExport">
          {{ includeAudit ? '导出（含审计）' : '导出' }}
        </el-button>
      </template>
    </el-dialog>

    <div class="page-scroll">
      <div class="status-bar" :class="{ warn: status.due }">
        <span>{{ status.due ? (status.hint || '建议尽快备份') : '状态正常' }}</span>
        <span class="sep">·</span>
        <span>上次 {{ lastBackupLabel }}</span>
        <span class="sep">·</span>
        <span class="inline-ctl">
          提醒
          <el-input-number
            v-model="form.backupRemindDays"
            :min="0"
            :max="365"
            size="small"
            controls-position="right"
            @change="saveSettings"
          />
          天
        </span>
      </div>

      <section class="app-card auto-card">
        <div class="row">
          <div class="row-main">
            <strong>自动备份</strong>
            <span class="muted">到期自动写出一份</span>
          </div>
          <el-switch v-model="form.autoBackupEnabled" size="small" @change="onToggleAuto" />
        </div>

        <div class="row">
          <span class="label">目标</span>
          <el-radio-group v-model="form.autoBackupTarget" size="small" @change="saveSettings">
            <el-radio-button value="local">本机</el-radio-button>
            <el-radio-button value="s3">对象存储</el-radio-button>
          </el-radio-group>
        </div>

        <div v-if="form.autoBackupTarget !== 's3'" class="row">
          <span class="label">目录</span>
          <div class="grow actions">
            <code class="mono path" :title="form.autoBackupDir || ''">{{ form.autoBackupDir || '未选择' }}</code>
            <el-button size="small" @click="pickDir">选择</el-button>
          </div>
        </div>
        <template v-else>
          <div class="row">
            <span class="label">存储</span>
            <div class="grow actions">
              <el-select
                v-model="form.autoBackupS3Alias"
                size="small"
                filterable
                clearable
                placeholder="别名"
                style="width: 200px"
                @change="saveSettings"
              >
                <el-option
                  v-for="it in s3List"
                  :key="it.alias"
                  :label="s3OptionLabel(it)"
                  :value="it.alias"
                />
              </el-select>
              <el-button link type="primary" size="small" @click="goS3">去登记</el-button>
            </div>
          </div>
          <div class="row">
            <span class="label">路径</span>
            <el-input
              v-model="form.autoBackupS3Prefix"
              size="small"
              clearable
              placeholder="backups/tnexus/"
              class="grow"
              @change="saveSettings"
            />
          </div>
        </template>

        <div class="row">
          <span class="label req">标识</span>
          <el-input
            v-model="form.backupLabel"
            size="small"
            maxlength="64"
            clearable
            placeholder="必填，拼进文件名"
            class="grow"
            @change="saveSettings"
          />
        </div>

        <div class="row metrics">
          <label class="metric">
            <span>间隔</span>
            <el-input-number
              v-model="form.autoBackupIntervalDays"
              :min="0"
              :max="365"
              size="small"
              controls-position="right"
              @change="saveSettings"
            />
            <span class="unit">天</span>
          </label>
          <label class="metric">
            <span>保留</span>
            <el-input-number
              v-model="form.autoBackupKeep"
              :min="0"
              :max="100"
              size="small"
              controls-position="right"
              @change="saveSettings"
            />
            <span class="unit">份</span>
          </label>
          <label class="metric switch">
            <span>含审计</span>
            <el-switch v-model="form.autoBackupIncludeAudit" size="small" @change="saveSettings" />
          </label>
          <el-button
            size="small"
            type="primary"
            plain
            :loading="autoRunning"
            class="run-btn"
            @click="runAutoNow"
          >
            立即备份
          </el-button>
        </div>

        <div v-if="autoFiles.length" class="auto-list">
          <div v-for="f in autoFiles.slice(0, 5)" :key="f.path" class="auto-row">
            <span class="mono">{{ f.name }}</span>
            <span class="muted">{{ locationLabel(f.location) }} · {{ formatSize(f.size) }}</span>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '@/api/app'
import { friendlyError } from '@/utils/errorMessage'

const props = defineProps({
  active: { type: Boolean, default: false },
})
const emit = defineEmits(['navigate'])

const status = ref({ due: false, hint: '', lastBackupAt: '', remindDays: 14 })
const exportDlg = ref(false)
const includeAudit = ref(false)
const exporting = ref(false)
const importing = ref(false)
const autoRunning = ref(false)
const autoFiles = ref([])
const s3List = ref([])
const form = reactive({
  backupRemindDays: 14,
  backupLabel: '',
  autoBackupEnabled: false,
  autoBackupTarget: 'local',
  autoBackupDir: '',
  autoBackupS3Alias: '',
  autoBackupS3Prefix: '',
  autoBackupIntervalDays: 7,
  autoBackupIncludeAudit: false,
  autoBackupKeep: 10,
})

const lastBackupLabel = computed(() => {
  if (!status.value?.lastBackupAt) return '尚未备份'
  return formatTime(status.value.lastBackupAt)
})

const exportNamePreview = computed(() => {
  const label = sanitizeLabelClient(form.backupLabel) || '标识'
  const d = new Date()
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `t-nexus-backup-${label}-${y}${m}${day}.zip`
})

function sanitizeLabelClient(raw) {
  const s = String(raw || '').trim()
  if (!s) return ''
  return s
    .replace(/[\\/:*?"<>|]+/g, '-')
    .replace(/\s+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^[-._]+|[-._]+$/g, '')
    .slice(0, 64)
}

function requireLabel() {
  const label = sanitizeLabelClient(form.backupLabel)
  if (!label) {
    ElMessage.warning('请先填写备份标识')
    return ''
  }
  form.backupLabel = label
  return label
}

function formatTime(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return String(iso).replace(/^t-nexus-auto-|\.zip$/gi, '') || iso
  return d.toLocaleString()
}

function formatSize(n) {
  const v = Number(n) || 0
  if (v < 1024) return `${v} B`
  if (v < 1024 * 1024) return `${(v / 1024).toFixed(1)} KB`
  return `${(v / (1024 * 1024)).toFixed(1)} MB`
}

function locationLabel(loc) {
  return loc === 's3' ? '对象存储' : '本机'
}

function s3OptionLabel(it) {
  if (!it) return ''
  const bucket = it.bucket ? ` · ${it.bucket}` : ''
  return `${it.alias}${bucket}`
}

function goS3() {
  emit('navigate', { view: 's3' })
}

async function refresh() {
  try {
    status.value = (await App.GetBackupStatus()) || {}
  } catch (_) {
    status.value = {}
  }
  try {
    const st = (await App.GetMCPSettings()) || {}
    form.backupRemindDays = Number(st.backupRemindDays) || 0
    form.backupLabel = st.backupLabel || ''
    form.autoBackupEnabled = !!st.autoBackupEnabled
    form.autoBackupTarget = st.autoBackupTarget === 's3' ? 's3' : 'local'
    form.autoBackupDir = st.autoBackupDir || ''
    form.autoBackupS3Alias = st.autoBackupS3Alias || ''
    form.autoBackupS3Prefix = st.autoBackupS3Prefix || ''
    form.autoBackupIntervalDays = Number(st.autoBackupIntervalDays) || 0
    form.autoBackupIncludeAudit = !!st.autoBackupIncludeAudit
    form.autoBackupKeep = Number(st.autoBackupKeep) || 0
  } catch (_) {}
  try {
    s3List.value = (await App.ListS3Storages()) || []
  } catch (_) {
    s3List.value = []
  }
  try {
    autoFiles.value = (await App.ListAutoBackups()) || []
  } catch (_) {
    autoFiles.value = []
  }
}

async function saveSettings() {
  try {
    if (form.backupLabel) {
      form.backupLabel = sanitizeLabelClient(form.backupLabel)
    }
    if (form.autoBackupEnabled && !sanitizeLabelClient(form.backupLabel)) {
      form.autoBackupEnabled = false
      ElMessage.warning('启用自动备份前请先填写标识')
    }
    const cur = await App.GetMCPSettings()
    await App.SaveMCPSettings({
      ...cur,
      backupRemindDays: Number(form.backupRemindDays) || 0,
      backupLabel: form.backupLabel || '',
      autoBackupEnabled: !!form.autoBackupEnabled,
      autoBackupTarget: form.autoBackupTarget === 's3' ? 's3' : 'local',
      autoBackupDir: form.autoBackupDir || '',
      autoBackupS3Alias: form.autoBackupS3Alias || '',
      autoBackupS3Prefix: form.autoBackupS3Prefix || '',
      autoBackupIntervalDays: Number(form.autoBackupIntervalDays) || 0,
      autoBackupIncludeAudit: !!form.autoBackupIncludeAudit,
      autoBackupKeep: Number(form.autoBackupKeep) || 0,
    })
    await refresh()
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  }
}

async function onToggleAuto() {
  if (form.autoBackupEnabled && !requireLabel()) {
    form.autoBackupEnabled = false
    return
  }
  await saveSettings()
}

async function pickDir() {
  try {
    const path = await App.PickAutoBackupDir()
    if (!path) return
    form.autoBackupDir = path
    await saveSettings()
  } catch (e) {
    if (String(e?.message || e).includes('取消')) return
    ElMessage.error(friendlyError(e, '选择目录失败'))
  }
}

function openExportDlg() {
  includeAudit.value = false
  exportDlg.value = true
}

async function confirmExport() {
  if (!requireLabel()) return
  exporting.value = true
  try {
    await saveSettings()
    const st = await App.GetVaultStatus()
    if (st && !(st.hasMasterPassword || st.mode === 'master')) {
      ElMessage.warning('未启用主密码：请妥善保管备份文件（持有文件即可恢复凭据）')
    }
    const path = await App.ExportConfigBackup(!!includeAudit.value)
    exportDlg.value = false
    if (path) ElMessage.success(`已导出：${path}`)
    await refresh()
  } catch (e) {
    if (String(e?.message || e).includes('取消')) {
      exportDlg.value = false
      return
    }
    ElMessage.error(friendlyError(e, '导出失败'))
  } finally {
    exporting.value = false
  }
}

async function importBackup() {
  try {
    await ElMessageBox.confirm(
      '将覆盖当前配置（导入前另存为 mcp.pre-import-*）。若备份启用了主密码，导入后需用该密码解锁。',
      '导入配置备份',
      { type: 'warning', confirmButtonText: '选择 zip', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  importing.value = true
  try {
    const res = (await App.ImportConfigBackup()) || {}
    await refresh()
    if (res.warning) {
      ElMessage.warning(res.warning)
    } else if (res.needsUnlock) {
      ElMessage.success(
        res.preImportBackup
          ? `已导入，请输入备份时的主密码解锁。原配置：${res.preImportBackup}`
          : '已导入，请输入备份时的主密码解锁',
      )
    } else {
      ElMessage.success(res.preImportBackup ? `已导入；原配置：${res.preImportBackup}` : '已导入')
    }
  } catch (e) {
    if (String(e?.message || e).includes('取消')) return
    ElMessage.error(friendlyError(e, '导入失败'))
  } finally {
    importing.value = false
  }
}

async function runAutoNow() {
  if (!requireLabel()) return
  autoRunning.value = true
  try {
    await saveSettings()
    const path = await App.RunAutoBackupNow()
    if (path) ElMessage.success(`已完成：${path}`)
    await refresh()
  } catch (e) {
    ElMessage.error(friendlyError(e, '自动备份失败'))
  } finally {
    autoRunning.value = false
  }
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

<style scoped>
.head-row {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
  flex-wrap: wrap;
}
.head-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.status-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 8px;
  margin-bottom: 14px;
  padding: 10px 14px;
  border-radius: 10px;
  font-size: 13px;
  background: var(--el-fill-color-light);
  color: var(--el-text-color-regular);
}
.status-bar.warn {
  background: color-mix(in srgb, var(--el-color-warning) 12%, transparent);
  color: var(--el-color-warning-dark-2, var(--el-color-warning));
}
.sep { opacity: 0.45; }
.inline-ctl {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.auto-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px 16px;
}
.row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.row-main {
  display: flex;
  align-items: baseline;
  gap: 10px;
  flex: 1;
}
.label {
  width: 40px;
  flex-shrink: 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.label.req::after {
  content: '*';
  color: var(--el-color-danger);
  margin-left: 2px;
}
.grow { flex: 1; min-width: 160px; }
.actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.path {
  max-width: min(360px, 50vw);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
}
.metrics {
  gap: 14px 18px;
  padding-top: 4px;
  border-top: 1px solid var(--el-border-color-lighter);
}
.metric {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--el-text-color-regular);
  margin: 0;
}
.metric.switch { gap: 8px; }
.unit { color: var(--el-text-color-secondary); font-size: 12px; }
.run-btn { margin-left: auto; }
.muted { color: var(--el-text-color-secondary); font-size: 12px; }
.auto-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-top: 4px;
}
.auto-row {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  font-size: 12px;
}
.mono {
  font-family: var(--mono, ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace);
}
</style>

<style>
/* append-to-body 的弹窗需非 scoped 才能吃到 class */
.backup-export-dlg.el-dialog {
  border-radius: 14px;
  overflow: hidden;
}
.backup-export-dlg .el-dialog__header {
  margin: 0;
  padding: 18px 20px 8px;
}
.backup-export-dlg .el-dialog__body {
  padding: 8px 20px 6px;
}
.backup-export-dlg .el-dialog__footer {
  padding: 12px 20px 18px;
}
.backup-export-dlg .ex-head {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.backup-export-dlg .ex-head strong {
  font-size: 16px;
  font-weight: 650;
  letter-spacing: -0.01em;
  color: var(--el-text-color-primary);
}
.backup-export-dlg .ex-head span {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  font-weight: 400;
}
.backup-export-dlg .ex-label-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 14px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.backup-export-dlg .ex-label-field em {
  color: var(--el-color-danger);
  font-style: normal;
}
.backup-export-dlg .ex-label-preview {
  font-family: var(--mono, ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace);
  font-size: 11px;
  color: var(--el-text-color-regular);
  word-break: break-all;
}
.backup-export-dlg .ex-options {
  display: grid;
  gap: 10px;
}
.backup-export-dlg .ex-opt {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  width: 100%;
  padding: 12px 14px;
  border-radius: 10px;
  border: 1px solid var(--el-border-color);
  background: var(--el-fill-color-blank);
  text-align: left;
  cursor: pointer;
  transition:
    border-color var(--dur-fast) var(--ease-out),
    background var(--dur-fast) var(--ease-out),
    box-shadow var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.backup-export-dlg .ex-opt:hover {
  border-color: color-mix(in srgb, var(--el-color-primary) 45%, var(--el-border-color));
}
.backup-export-dlg .ex-opt:active { transform: scale(0.99); }
.backup-export-dlg .ex-opt.on {
  border-color: var(--el-color-primary);
  background: color-mix(in srgb, var(--el-color-primary) 8%, transparent);
  box-shadow: 0 0 0 1px color-mix(in srgb, var(--el-color-primary) 35%, transparent);
}
.backup-export-dlg .ex-opt-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.backup-export-dlg .ex-opt-desc {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  line-height: 1.4;
}
</style>

