<template>
  <div class="view-page">
    <header class="page-head">
      <h2 class="hub-main-title">MCP 接入</h2>
      <p class="page-desc">启用本机 MCP、一键接入 AI 客户端、签发 Scoped Token</p>
    </header>
    <div class="page-scroll">
      <section class="app-card">
        <h3 class="block-label">服务</h3>
        <div class="row">
          <el-switch v-model="settings.enabled" active-text="启用 HTTP" @change="saveSettings" />
          <el-switch v-model="settings.autoStart" active-text="启动时自动开启" @change="saveSettings" />
          <el-input-number v-model="settings.httpPort" :min="1024" :max="65535" size="small" controls-position="right" @change="saveSettings" />
          <span class="system-setting-hint">默认 18766</span>
        </div>
        <div class="status-line" :class="{ on: status.online }">
          <span class="dot" :class="status.online ? 'on' : 'off'" />
          {{ status.online ? '在线' : '离线' }}
          <code v-if="status.httpUrl" class="mono">{{ status.httpUrl }}</code>
          <el-tooltip content="刷新" placement="top">
            <el-button circle size="small" @click="refresh"><el-icon><Refresh /></el-icon></el-button>
          </el-tooltip>
          <el-tooltip content="导出加密配置备份" placement="top">
            <el-button circle size="small" @click="exportBackup"><el-icon><Download /></el-icon></el-button>
          </el-tooltip>
          <el-tooltip content="导入加密配置备份" placement="top">
            <el-button circle size="small" @click="importBackup"><el-icon><Upload /></el-icon></el-button>
          </el-tooltip>
        </div>
      </section>

      <section class="app-card">
        <h3 class="block-label">AI 全局策略</h3>
        <div class="row">
          <el-select v-model="settings.aiMode" size="small" style="width:140px" @change="saveSettings">
            <el-option label="normal 正常" value="normal" />
            <el-option label="armed 限时放行只读（改动仍审批）" value="armed" />
            <el-option label="emergency 紧急停止" value="emergency" />
          </el-select>
          <el-switch v-model="settings.emergencyStop" active-text="紧急停止" @change="saveSettings" />
          <span class="system-setting-hint">审批超时</span>
          <el-input-number
            v-model="settings.approvalTimeoutSecs"
            :min="30"
            :max="3600"
            :step="30"
            size="small"
            controls-position="right"
            @change="saveSettings"
          />
          <span class="system-setting-hint">秒（默认 300）</span>
        </div>
      </section>

      <section class="app-card">
        <div class="section-bar">
          <h3 class="block-label" style="margin:0">一键接入 AI 客户端</h3>
        </div>
        <p class="section-hint">检测到已安装的客户端会优先推荐；接入时自动签发 scoped token 并写入配置。</p>
        <div class="client-grid">
          <div v-for="c in clients" :key="c.id" class="client-card" :class="{ dim: !c.installed && !c.linked }">
            <div class="client-top">
              <div class="client-name-row">
                <span class="client-avatar" :data-id="c.id">{{ avatarLetter(c.name) }}</span>
                <div>
                  <div class="client-name-line">
                    <strong>{{ c.name }}</strong>
                    <span v-if="c.linked" class="tag linked">已接入</span>
                    <span v-else-if="c.installed" class="tag host">已安装</span>
                    <span v-else class="tag off">未检测到</span>
                  </div>
                  <p class="client-desc">{{ c.desc }}</p>
                </div>
              </div>
            </div>
            <div class="client-path-row">
              <el-input :model-value="c.configPath || c.config" readonly size="small" class="path-input" />
              <el-tooltip :content="guidanceTip(c)" placement="top">
                <button
                  type="button"
                  class="icon-btn guidance-btn"
                  :class="{ stale: needsGuidance(c), ok: c.guidanceOk }"
                  @click="onGuidance(c)"
                >
                  规则
                  <span v-if="needsGuidance(c)" class="status-dot warn" aria-hidden="true" />
                  <span v-else-if="c.guidanceOk" class="status-dot ok" aria-hidden="true" />
                </button>
              </el-tooltip>
              <template v-if="c.linked">
                <el-tooltip content="重新签发 Token 并刷新配置" placement="top">
                  <button type="button" class="icon-btn" :disabled="!!busy" @click="installClient(c)">
                    <el-icon><Refresh /></el-icon>
                  </button>
                </el-tooltip>
                <el-tooltip content="移除接入并删除专属 Token" placement="top">
                  <button type="button" class="icon-btn danger" :disabled="!!busy" @click="uninstallClient(c)">
                    <el-icon><Delete /></el-icon>
                  </button>
                </el-tooltip>
              </template>
              <el-button v-else type="primary" size="small" class="import-btn" :loading="busy === c.id" @click="installClient(c)">
                + 接入
              </el-button>
            </div>
          </div>
        </div>
      </section>

      <section class="app-card">
        <h3 class="block-label">手动配置片段</h3>
        <el-tabs>
          <el-tab-pane label="Cursor HTTP">
            <pre class="mono pre">{{ snippets.httpJson }}</pre>
            <el-button size="small" @click="copy(snippets.httpJson)">复制</el-button>
          </el-tab-pane>
          <el-tab-pane label="Claude Code">
            <pre class="mono pre">{{ snippets.claudeJson }}</pre>
            <el-button size="small" @click="copy(snippets.claudeJson)">复制</el-button>
            <p class="system-setting-hint" style="margin-top:8px">合并进 ~/.claude.json 的 mcpServers</p>
          </el-tab-pane>
          <el-tab-pane label="CLI stdio">
            <pre class="mono pre">{{ snippets.stdioJson }}</pre>
            <el-button size="small" @click="copy(snippets.stdioJson)">复制</el-button>
          </el-tab-pane>
        </el-tabs>
      </section>

      <section class="app-card">
        <div class="section-bar">
          <h3 class="block-label" style="margin:0">Scoped Token</h3>
          <el-button size="small" type="primary" plain @click="issueToken">+ 手动生成</el-button>
        </div>
        <el-table :data="tokens" size="small" style="width:100%;margin-top:12px" empty-text="暂无 scoped token">
          <el-table-column prop="name" label="名称" />
          <el-table-column prop="client" label="客户端" width="110" />
          <el-table-column label="创建时间" width="170">
            <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
          </el-table-column>
          <el-table-column label="操作" width="90">
            <template #default="{ row }">
              <el-button link type="danger" @click="revoke(row.id)">撤销</el-button>
            </template>
          </el-table-column>
        </el-table>
        <p class="system-setting-hint" style="margin-top:8px">Token 只存 SHA256；明文仅在签发时展示一次。</p>
      </section>
    </div>

    <el-dialog v-model="plainOpen" title="Token 已签发（仅此一次）" width="560px" append-to-body :close-on-click-modal="false">
      <el-alert type="warning" :closable="false" show-icon title="关闭后无法再查看明文。请立即复制并妥善保存。" />
      <div class="plain-box">
        <code>{{ plainToken }}</code>
      </div>
      <template #footer>
        <el-button type="primary" @click="copy(plainToken)">复制 Token</el-button>
        <el-button @click="plainOpen = false">我已保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="cursorRuleOpen" title="Cursor 规则（复制粘贴）" width="640px" append-to-body>
      <p class="system-setting-hint" style="margin-bottom:8px">复制后粘贴到 Cursor 的 User Rules / 项目 Rules。正文不含文件标记，可直接用。</p>
      <el-input v-model="cursorRuleText" type="textarea" :rows="14" readonly class="rule-preview" />
      <template #footer>
        <el-button type="primary" @click="copy(cursorRuleText)">复制</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Download, Upload, Delete } from '@element-plus/icons-vue'
import * as App from '../../wailsjs/go/app/App'
import { formatTime } from '../utils/formatTime'

const props = defineProps({ active: { type: Boolean, default: false } })
const status = ref({})
const settings = reactive({
  enabled: false,
  autoStart: false,
  httpPort: 18766,
  aiMode: 'normal',
  emergencyStop: false,
  approvalTimeoutSecs: 300,
})
const snippets = ref({ httpJson: '', stdioJson: '', claudeJson: '' })
const tokens = ref([])
const clients = ref([])
const busy = ref('')
const plainOpen = ref(false)
const plainToken = ref('')
const cursorRuleOpen = ref(false)
const cursorRuleText = ref('')

function avatarLetter(name) {
  const s = String(name || '?').trim()
  return (s[0] || '?').toUpperCase()
}

function needsGuidance(c) {
  // 仅已接入且需落盘规则的客户端显示红点；Cursor 走复制弹窗，未接入不提示
  return !!(c && c.linked && c.id !== 'cursor' && !c.guidanceOk)
}
function guidanceTip(c) {
  if (!c) return ''
  if (c.id === 'cursor') return '复制规则到 Cursor（User Rules / 项目 Rules）'
  if (!c.linked) return '接入后再写规则'
  if (c.guidanceOk) return `规则已写入${c.guidancePath ? '：' + c.guidancePath : ''}`
  return '写规则（红点=未写或版本过时）'
}
async function onGuidance(c) {
  if (c.id === 'cursor') {
    cursorRuleText.value = (await App.GetMCPGuidancePreview('cursor')) || ''
    cursorRuleOpen.value = true
    return
  }
  try {
    await App.WriteMCPGuidance(c.id)
    ElMessage.success('已写入规则（仅替换标记区间，写前已备份 .tnexus.bak）')
    await refresh()
  } catch (e) {
    ElMessage.error(`写规则失败: ${e?.message || e}`)
  }
}

function showPlain(token) {
  if (!token) return
  plainToken.value = token
  plainOpen.value = true
}

async function refresh() {
  status.value = await App.GetMCPStatus()
  Object.assign(settings, await App.GetMCPSettings())
  snippets.value = await App.GetMCPSnippets()
  tokens.value = await App.ListMCPTokens() || []
  clients.value = await App.ListMCPClients() || []
}

async function saveSettings() {
  const cur = await App.GetMCPSettings()
  await App.SaveMCPSettings({
    ...cur,
    enabled: settings.enabled,
    autoStart: settings.autoStart,
    httpPort: settings.httpPort,
    aiMode: settings.aiMode || 'normal',
    emergencyStop: !!settings.emergencyStop,
    approvalTimeoutSecs: settings.approvalTimeoutSecs || 300,
  })
  await refresh()
  ElMessage.success('设置已保存')
}

async function installClient(c) {
  busy.value = c.id
  try {
    const issued = await App.InstallMCPClient(c.id, {
      tokenName: c.name,
      servers: [],
      cidrs: ['127.0.0.1/32'],
    })
    showPlain(issued?.token)
    await refresh()
    ElMessage.success(`已接入 ${c.name}`)
  } catch (e) {
    ElMessage.error(String(e?.message || e || '接入失败'))
  } finally {
    busy.value = ''
  }
}

async function uninstallClient(c) {
  try {
    await ElMessageBox.confirm(`移除 ${c.name} 接入并删除专属 Token？`, '确认移除', { type: 'warning' })
  } catch {
    return
  }
  busy.value = c.id
  try {
    await App.UninstallMCPClient(c.id)
    await refresh()
    ElMessage.success('已移除接入')
  } catch (e) {
    ElMessage.error(String(e?.message || e || '移除失败'))
  } finally {
    busy.value = ''
  }
}

async function issueToken() {
  const issued = await App.IssueMCPToken({ name: 'manual', client: 'manual' })
  showPlain(issued?.token)
  await refresh()
  ElMessage.success('已签发')
}

async function exportBackup() {
  try {
    const path = await App.ExportConfigBackup(false)
    if (path) ElMessage.success(`已导出：${path}`)
  } catch (e) {
    if (String(e?.message || e).includes('取消')) return
    ElMessage.error(String(e?.message || e || '导出失败'))
  }
}

async function importBackup() {
  try {
    await ElMessageBox.confirm(
      '将用备份覆盖当前 MCP 配置（服务器/库/Token/设置等）。导入前会把现有目录另存为 mcp.pre-import-*。',
      '导入配置备份',
      { type: 'warning', confirmButtonText: '选择 zip 并导入', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  try {
    const bak = await App.ImportConfigBackup()
    await refresh()
    ElMessage.success(bak ? `已导入；原配置备份在：${bak}` : '已导入')
  } catch (e) {
    if (String(e?.message || e).includes('取消')) return
    ElMessage.error(String(e?.message || e || '导入失败'))
  }
}

async function revoke(id) {
  await App.RevokeMCPToken(id)
  await refresh()
}

function copy(text) {
  navigator.clipboard.writeText(text || '')
  ElMessage.success('已复制')
}

watch(() => props.active, (v) => { if (v) refresh() }, { immediate: true })
defineExpose({ refresh })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: var(--app-bg); color: var(--app-text); }
.page-head { padding: var(--app-space-panel-head); border-bottom: 1px solid var(--app-border); background: var(--app-panel-bg); }
.hub-main-title { margin: 0; font-size: 15px; font-weight: 600; }
.page-desc { margin: 6px 0 0; font-size: 12px; color: var(--app-text-muted); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); }
.app-card { background: var(--app-panel-bg); border: 1px solid var(--app-border); border-radius: var(--app-radius-panel); padding: 14px 16px; margin-bottom: 14px; box-shadow: var(--app-surface-shadow); }
.block-label { margin: 0 0 12px; font-size: 13px; font-weight: 600; }
.section-bar { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 8px; }
.section-hint { margin: 0 0 12px; font-size: 12px; color: var(--app-text-muted); line-height: 1.45; }
.row { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; }
.system-setting-hint { font-size: 12px; color: var(--app-text-muted); }
.status-line { display: flex; align-items: center; gap: 8px; margin-top: 12px; font-size: 13px; flex-wrap: wrap; }
.status-line.on { color: var(--app-accent-color); }
.dot { width: 8px; height: 8px; border-radius: 50%; background: #94a3b8; }
.dot.on { background: var(--app-accent-color, #22c55e); }
.mono { font-family: var(--app-font-mono, ui-monospace, Menlo, monospace); font-size: 12px; }
.pre { background: var(--app-inset-bg); padding: 12px; border-radius: var(--app-radius-md); max-height: 220px; overflow: auto; white-space: pre-wrap; word-break: break-all; }
.client-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.client-card {
  background: var(--app-card-bg, var(--app-inset-bg));
  border: 1px solid var(--app-card-border, var(--app-border));
  border-radius: 10px;
  padding: 14px 16px;
}
.client-card.dim { opacity: 0.72; }
.client-top { margin-bottom: 12px; }
.client-name-row { display: flex; align-items: flex-start; gap: 10px; }
.client-avatar {
  width: 32px; height: 32px; border-radius: 8px; display: inline-flex; align-items: center; justify-content: center;
  font-size: 13px; font-weight: 700; color: #fff; background: #64748b; flex-shrink: 0;
}
.client-avatar[data-id='claude-code'] { background: #d97706; }
.client-avatar[data-id='cursor'] { background: #0f766e; }
.client-name-line { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.client-desc { margin: 4px 0 0; font-size: 12px; color: var(--app-text-muted); }
.client-path-row { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.path-input { flex: 1; min-width: 120px; }
.import-btn { flex-shrink: 0; }
.tag {
  display: inline-flex; align-items: center; height: 20px; padding: 0 8px; border-radius: 999px;
  font-size: 10px; font-weight: 700; background: var(--app-bg); color: var(--app-text-muted); border: 1px solid var(--app-border);
}
.tag.host, .tag.linked { color: #16a34a; border-color: color-mix(in srgb, #22c55e 35%, var(--app-border)); background: color-mix(in srgb, #22c55e 12%, transparent); }
.tag.off { color: var(--app-text-muted); }
.icon-btn {
  display: inline-flex; align-items: center; justify-content: center; min-width: 28px; height: 28px; padding: 0 8px;
  border-radius: 6px; border: 1px solid var(--app-border); background: var(--app-card-bg, var(--app-panel-bg));
  color: var(--app-text-muted); cursor: pointer; flex-shrink: 0;
}
.icon-btn:hover { color: var(--app-text); }
.icon-btn.danger:hover { color: #ef4444; }
.icon-btn:disabled { opacity: 0.5; cursor: not-allowed; }
.icon-btn.stale { border-color: color-mix(in srgb, #ef4444 40%, var(--app-border)); }
.icon-btn.ok { border-color: color-mix(in srgb, #22c55e 40%, var(--app-border)); }
.guidance-btn { min-width: 52px; gap: 4px; }
.status-dot { width: 6px; height: 6px; border-radius: 50%; flex-shrink: 0; }
.status-dot.warn { background: #ef4444; }
.status-dot.ok { background: #22c55e; }
.rule-preview :deep(textarea) {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
}
.plain-box {
  margin-top: 12px; padding: 12px; border-radius: 8px; background: var(--app-bg);
  border: 1px solid var(--app-border); word-break: break-all; font-family: ui-monospace, monospace; font-size: 12px;
}
@media (max-width: 900px) {
  .client-grid { grid-template-columns: 1fr; }
}
</style>
