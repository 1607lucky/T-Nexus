<template>
  <section class="app-card bk-auto-card">
    <div class="bk-row">
      <div class="bk-row-main">
        <strong>自动备份</strong>
        <span class="bk-muted">到期自动写出一份</span>
      </div>
      <el-switch :model-value="form.autoBackupEnabled" size="small" @update:model-value="(v) => emit('set', { autoBackupEnabled: v }, 'toggle-auto')" />
    </div>

    <div class="bk-row">
      <span class="bk-label">目标</span>
      <el-radio-group
        :model-value="form.autoBackupTarget"
        size="small"
        @update:model-value="(v) => emit('set', { autoBackupTarget: v }, true)"
      >
        <el-radio-button value="local">本机</el-radio-button>
        <el-radio-button value="s3">对象存储</el-radio-button>
      </el-radio-group>
    </div>

    <div v-if="form.autoBackupTarget !== 's3'" class="bk-row">
      <span class="bk-label">目录</span>
      <div class="bk-grow bk-actions">
        <code class="bk-mono bk-path" :title="form.autoBackupDir || ''">{{ form.autoBackupDir || '未选择' }}</code>
        <el-button size="small" @click="emit('pick-dir')">选择</el-button>
      </div>
    </div>
    <template v-else>
      <div class="bk-row">
        <span class="bk-label">存储</span>
        <div class="bk-grow bk-actions">
          <el-select
            :model-value="form.autoBackupS3Alias"
            size="small"
            filterable
            clearable
            placeholder="别名"
            style="width: 200px"
            @change="(v) => emit('set', { autoBackupS3Alias: v }, true)"
          >
            <el-option v-for="it in s3List" :key="it.alias" :label="s3OptionLabel(it)" :value="it.alias" />
          </el-select>
          <el-button link type="primary" size="small" @click="emit('go-s3')">去登记</el-button>
        </div>
      </div>
      <div class="bk-row">
        <span class="bk-label">路径</span>
        <el-input
          :model-value="form.autoBackupS3Prefix"
          size="small"
          clearable
          placeholder="backups/tnexus/"
          class="bk-grow"
          @change="(v) => emit('set', { autoBackupS3Prefix: v }, true)"
        />
      </div>
    </template>

    <div class="bk-row">
      <span class="bk-label bk-req">标识</span>
      <el-input
        :model-value="form.backupLabel"
        size="small"
        maxlength="64"
        clearable
        placeholder="必填，拼进文件名"
        class="bk-grow"
        @change="(v) => emit('set', { backupLabel: v }, true)"
      />
    </div>

    <div class="bk-row bk-metrics">
      <label class="bk-metric">
        <span>间隔</span>
        <el-input-number
          :model-value="form.autoBackupIntervalDays"
          :min="0"
          :max="365"
          size="small"
          controls-position="right"
          @change="(v) => emit('set', { autoBackupIntervalDays: v }, true)"
        />
        <span class="bk-unit">天</span>
      </label>
      <label class="bk-metric">
        <span>保留</span>
        <el-input-number
          :model-value="form.autoBackupKeep"
          :min="0"
          :max="100"
          size="small"
          controls-position="right"
          @change="(v) => emit('set', { autoBackupKeep: v }, true)"
        />
        <span class="bk-unit">份</span>
      </label>
      <label class="bk-metric bk-switch">
        <span>含审计</span>
        <el-switch
          :model-value="form.autoBackupIncludeAudit"
          size="small"
          @update:model-value="(v) => emit('set', { autoBackupIncludeAudit: v }, true)"
        />
      </label>
      <el-button size="small" type="primary" plain :loading="autoRunning" class="bk-run-btn" @click="emit('run-now')">
        立即备份
      </el-button>
    </div>

    <div v-if="autoFiles.length" class="bk-auto-list">
      <div v-for="f in autoFiles.slice(0, 5)" :key="f.path" class="bk-auto-row">
        <span class="bk-mono">{{ f.name }}</span>
        <span class="bk-row-right">
          <span class="bk-muted">{{ locationLabel(f.location) }} · {{ formatSize(f.size) }}</span>
          <el-button
            v-if="f.location === 's3'"
            link
            type="primary"
            size="small"
            :loading="restoringPath === f.path"
            @click="emit('restore-s3', f)"
          >恢复</el-button>
        </span>
      </div>
    </div>
  </section>
</template>

<script setup>
import { formatSize, locationLabel, s3OptionLabel } from '../../utils/backupDigest'

// 自动备份卡片：目标（本机/对象存储）、目录或桶、标识、节奏与产物清单。
// 所有改动回抛 'set'（第三个参数表示「随后立即保存」），组件不直接落盘。
defineProps({
  form: { type: Object, required: true },
  s3List: { type: Array, default: () => [] },
  autoFiles: { type: Array, default: () => [] },
  autoRunning: { type: Boolean, default: false },
  restoringPath: { type: String, default: '' },
})
const emit = defineEmits(['set', 'pick-dir', 'go-s3', 'run-now', 'restore-s3'])
</script>
