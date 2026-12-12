<template>
  <SettingRow :label="`当前版本 ${appVersion}`" desc="检查新版本并下载安装包覆盖更新；配置与凭据目录 ~/.t-nexus 不会被删除。">
    <el-button size="small" :loading="checking" :disabled="busy" @click="emit('check')">检查更新</el-button>
  </SettingRow>

  <div class="update-auto-check">
    <el-switch
      :model-value="settings.autoCheck"
      size="small"
      active-text="启动时自动检查新版本"
      @change="(v) => emit('toggle-auto-check', v)"
    />
  </div>

  <div class="update-source-row">
    <span class="update-source-label">下载源</span>
    <el-select
      :model-value="selectedSource"
      size="small"
      class="update-source-select"
      :disabled="busy"
      placeholder="下载源"
      @change="(v) => emit('change-source', v)"
    >
      <el-option v-for="src in sources" :key="src.label" :label="src.label" :value="src.label" />
    </el-select>
  </div>

  <div class="update-source-row">
    <span class="update-source-label">自定义代理</span>
    <el-input
      :model-value="customProxy"
      size="small"
      class="update-proxy-input"
      clearable
      placeholder="https://mirror.example.com"
      :disabled="busy"
      @update:model-value="(v) => emit('input-custom-proxy', v)"
      @change="emit('save-prefs')"
    />
  </div>
  <p class="setting-desc update-proxy-hint">可选。填写后会出现「自定义」下载源，按「代理前缀 + 资源地址」拼装下载链接。</p>

  <!-- 面板状态由 updatePanel() 判定，模板只按结果渲染对应一块 -->
  <div v-if="panel === 'downloading'" class="update-panel">
    <div class="update-line">
      <span>{{ progressLabel }}</span>
      <el-button link size="small" @click="emit('cancel')">取消</el-button>
    </div>
    <el-progress :percentage="progress.percent || 0" :stroke-width="6" :show-text="false" />
  </div>

  <div v-else-if="panel === 'ready'" class="update-panel">
    <div class="update-line">
      <span>安装包已下载完成，安装时应用会退出并自动重启。</span>
      <div class="update-actions">
        <el-button size="small" type="primary" :loading="installing" @click="emit('install')">立即安装并重启</el-button>
      </div>
    </div>
  </div>

  <div v-else-if="panel === 'update'" class="update-panel">
    <div class="update-line">
      <span class="update-version">发现新版本 v{{ result.latestVersion }}</span>
      <span v-if="assetMeta" class="update-muted">{{ assetMeta }}</span>
      <div class="update-actions">
        <el-button size="small" type="primary" @click="emit('download')">下载并安装</el-button>
        <el-button link size="small" @click="emit('skip', result.latestVersion)">跳过此版本</el-button>
      </div>
    </div>
    <p v-if="result.notes" class="update-notes">{{ result.notes }}</p>
  </div>

  <div v-else-if="panel === 'skipped'" class="update-panel">
    <div class="update-line">
      <span class="update-muted">v{{ result.latestVersion }} 已被跳过</span>
      <div class="update-actions">
        <el-button link size="small" @click="emit('clear-skip')">仍然更新</el-button>
      </div>
    </div>
  </div>

  <div v-else-if="panel === 'latest'" class="update-panel">
    <span class="update-muted">已是最新版本{{ checkedAtLabel }}</span>
  </div>

  <div v-else-if="panel === 'error'" class="update-panel">
    <span class="update-muted">检查失败：{{ error }}</span>
  </div>
</template>

<script setup>
import SettingRow from './SettingRow.vue'

// 升级区块：检查结果、下载进度、安装包元信息都从页面传下来；
// 「该显示哪块面板」已经由 useUpdateSettings 用纯函数算好（panel prop）。
defineProps({
  appVersion: { type: String, default: 'v0.0.0' },
  checking: { type: Boolean, default: false },
  installing: { type: Boolean, default: false },
  busy: { type: Boolean, default: false },
  panel: { type: String, default: 'idle' },
  result: { type: Object, default: () => ({}) },
  error: { type: String, default: '' },
  settings: { type: Object, required: true },
  sources: { type: Array, default: () => [] },
  selectedSource: { type: String, default: '' },
  customProxy: { type: String, default: '' },
  progress: { type: Object, default: () => ({}) },
  progressLabel: { type: String, default: '' },
  checkedAtLabel: { type: String, default: '' },
  assetMeta: { type: String, default: '' },
})
const emit = defineEmits([
  'check',
  'toggle-auto-check',
  'change-source',
  'input-custom-proxy',
  'save-prefs',
  'cancel',
  'install',
  'download',
  'skip',
  'clear-skip',
])
</script>
