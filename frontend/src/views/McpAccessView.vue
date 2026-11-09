<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div class="head-title">
          <h2 class="hub-main-title">MCP 接入</h2>
          <p class="page-desc">启用本机 MCP、接入 AI 客户端、签发 Scoped Token</p>
        </div>
        <div class="head-status">
          <span class="status-pill" :class="{ on: status.online }">
            <span class="dot" :class="status.online ? 'on' : 'off'" />
            {{ status.online ? '在线' : '离线' }}
          </span>
          <code v-if="status.httpUrl" class="mono head-url">{{ status.httpUrl }}</code>
          <el-tooltip content="刷新" placement="top">
            <el-button circle size="small" @click="refresh"><el-icon><Refresh /></el-icon></el-button>
          </el-tooltip>
          <el-tooltip content="导出加密配置备份" placement="top">
            <el-button circle size="small" @click="exportBackup"><el-icon><Download /></el-icon></el-button>
          </el-tooltip>
          <el-tooltip content="导入加密配置备份" placement="top">
            <el-button circle size="small" @click="importBackup"><el-icon><Upload /></el-icon></el-button>
          </el-tooltip>
          <el-tooltip content="导出诊断包（日志/堆栈，不含凭据）" placement="top">
            <el-button circle size="small" :loading="diagLoading" @click="exportDiagnostics">
              <el-icon><Document /></el-icon>
            </el-button>
          </el-tooltip>
        </div>
      </div>
    </header>
    <div class="page-scroll">
      <!-- 顶部只留服务开关与运行概览，具体内容按用途分 Tab -->
      <section class="app-card svc-card">
        <div class="svc-line">
          <el-switch v-model="settings.enabled" active-text="启用 HTTP" @change="saveSettings" />
          <el-switch v-model="settings.autoStart" active-text="启动时自动开启" @change="saveSettings" />
          <span class="vdivider" />
          <span class="system-setting-hint">端口</span>
          <el-input-number
            v-model="settings.httpPort"
            :min="1024"
            :max="65535"
            size="small"
            controls-position="right"
            @change="saveSettings"
          />
          <span class="vdivider" />
          <span class="svc-meta">{{ toolCatalog.length }} 个工具</span>
          <span class="svc-meta">{{ tokens.length }} 个 Token</span>
          <span v-if="status.pendingCount" class="svc-meta warn">{{ status.pendingCount }} 条待审批</span>
        </div>
      </section>

      <el-tabs v-model="activeTab" class="mcp-tabs">
        <!-- 客户端接入：一键写入配置 + 手动片段 -->
        <el-tab-pane label="客户端接入" name="clients">
          <section class="app-card">
            <div class="section-bar">
              <div>
                <h3 class="block-label" style="margin:0">一键接入 AI 客户端</h3>
                <p class="section-hint" style="margin:4px 0 0">检测到已安装的客户端会优先推荐；接入时自动签发 scoped token 并写入配置。</p>
              </div>
            </div>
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
              <el-tab-pane label="Cursor / Qoder (HTTP)">
                <pre class="mono pre">{{ snippets.httpJson }}</pre>
                <el-button size="small" @click="copy(snippets.httpJson)">复制</el-button>
                <p class="system-setting-hint" style="margin-top:8px">Qoder 全线产品：IDE 合并进 ~/.qoder/mcp.json，CLI/Agent 合并进 ~/.qoder/settings.json（国内版为 ~/.qoder-cn，一键接入会自动全部写入）</p>
              </el-tab-pane>
              <el-tab-pane label="Claude Code">
                <pre class="mono pre">{{ snippets.claudeJson }}</pre>
                <el-button size="small" @click="copy(snippets.claudeJson)">复制</el-button>
                <p class="system-setting-hint" style="margin-top:8px">合并进 ~/.claude.json 的 mcpServers</p>
              </el-tab-pane>
              <el-tab-pane label="通用 stdio">
                <pre class="mono pre">{{ snippets.stdioJson }}</pre>
                <el-button size="small" @click="copy(snippets.stdioJson)">复制</el-button>
                <p class="system-setting-hint" style="margin-top:8px">仅 Claude Code / Codex 等只支持 stdio 的客户端使用；不建议改成本机 HTTP 已覆盖的客户端</p>
              </el-tab-pane>
            </el-tabs>
          </section>
        </el-tab-pane>

        <!-- Token：签发与用量 -->
        <el-tab-pane name="tokens">
          <template #label>
            Scoped Token
            <span v-if="tokens.length" class="tab-badge">{{ tokens.length }}</span>
          </template>
          <section class="app-card">
            <div class="section-bar">
              <div>
                <h3 class="block-label" style="margin:0">Scoped Token</h3>
                <p class="section-hint" style="margin:4px 0 0">
                  Token 只存 SHA256，明文仅在签发时展示一次；调用次数与今日用量按自然日统计。
                </p>
              </div>
              <el-button size="small" type="primary" plain @click="issueToken">+ 手动生成</el-button>
            </div>
            <el-table :data="tokens" size="small" style="width:100%;margin-top:4px" empty-text="暂无 scoped token">
              <el-table-column prop="name" label="名称" />
              <el-table-column prop="client" label="客户端" width="110" />
              <el-table-column label="禁用工具" min-width="120" show-overflow-tooltip>
                <template #default="{ row }">
                  <span class="tool-desc">{{ (row.deniedTools || []).length ? (row.deniedTools || []).join(', ') : '无' }}</span>
                </template>
              </el-table-column>
              <el-table-column label="累计调用" width="94">
                <template #default="{ row }">{{ Number(row.calls || 0).toLocaleString() }}</template>
              </el-table-column>
              <el-table-column label="今日" width="80">
                <template #default="{ row }">{{ usageToday[row.id] ?? 0 }}</template>
              </el-table-column>
              <el-table-column label="最后使用" width="150">
                <template #default="{ row }">{{ row.lastUsedAt ? formatTime(row.lastUsedAt) : '从未' }}</template>
              </el-table-column>
              <el-table-column label="创建时间" width="170">
                <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
              </el-table-column>
              <el-table-column label="操作" width="140">
                <template #default="{ row }">
                  <el-button link type="primary" @click="openDeniedTools(row)">工具</el-button>
                  <el-button link type="danger" @click="revoke(row.id)">撤销</el-button>
                </template>
              </el-table-column>
            </el-table>
          </section>
        </el-tab-pane>

        <!-- 工具目录：只读浏览，单独一页 -->
        <el-tab-pane name="tools">
          <template #label>
            工具目录
            <span v-if="toolCatalog.length" class="tab-badge">{{ toolCatalog.length }}</span>
          </template>
          <section class="app-card">
            <div class="section-bar">
              <div>
                <h3 class="block-label" style="margin:0">AI 可用工具</h3>
                <p class="section-hint" style="margin:4px 0 0">
                  风险档与 MCP tool annotations 同源：只读可自动放行；改动型一律人工审批且必须填 intent。
                </p>
              </div>
              <div class="row" style="gap:8px">
                <el-input v-model="toolKeyword" size="small" clearable placeholder="搜索工具" style="width:150px" />
                <el-select v-model="toolKind" size="small" style="width:110px">
                  <el-option label="全部" value="" />
                  <el-option label="只读" value="readonly" />
                  <el-option label="改动" value="mutating" />
                  <el-option label="元工具" value="meta" />
                </el-select>
                <span class="size-pill">{{ filteredTools.length }} / {{ toolCatalog.length }}</span>
              </div>
            </div>
            <el-table :data="filteredTools" size="small" style="width:100%" max-height="460" empty-text="暂无工具">
              <el-table-column label="工具" min-width="200">
                <template #default="{ row }">
                  <div class="tool-cell">
                    <code class="mono">{{ row.name }}</code>
                    <span class="tool-title">{{ row.title }}</span>
                  </div>
                </template>
              </el-table-column>
              <el-table-column label="风险档" width="96">
                <template #default="{ row }">
                  <span class="kbadge" :class="row.kind">{{ kindLabel(row.kind) }}</span>
                </template>
              </el-table-column>
              <el-table-column label="作用域" width="92">
                <template #default="{ row }">{{ scopeLabel(row.scope) }}</template>
              </el-table-column>
              <el-table-column label="说明" min-width="260" show-overflow-tooltip>
                <template #default="{ row }"><span class="tool-desc">{{ row.description }}</span></template>
              </el-table-column>
            </el-table>
          </section>

          <section class="app-card" style="margin-top:12px">
            <div class="section-bar">
              <div>
                <h3 class="block-label" style="margin:0">提示词模板</h3>
                <p class="section-hint" style="margin:4px 0 0">
                  MCP Prompts：客户端「提示词」面板里可直接选用；模板只负责把任务说清楚，命令仍按当前策略走工具与审批。
                </p>
              </div>
              <span class="size-pill">{{ promptCatalog.length }} 个</span>
            </div>
            <el-table :data="promptCatalog" size="small" style="width:100%" empty-text="暂无提示词">
              <el-table-column label="提示词" min-width="200">
                <template #default="{ row }">
                  <div class="tool-cell">
                    <code class="mono">{{ row.name }}</code>
                    <span class="tool-title">{{ row.title }}</span>
                  </div>
                </template>
              </el-table-column>
              <el-table-column label="参数" width="200">
                <template #default="{ row }">
                  <span class="tool-desc">{{ (row.arguments || []).join(' / ') || '—' }}</span>
                </template>
              </el-table-column>
              <el-table-column label="说明" min-width="260" show-overflow-tooltip>
                <template #default="{ row }"><span class="tool-desc">{{ row.description }}</span></template>
              </el-table-column>
            </el-table>
          </section>
        </el-tab-pane>

        <!-- 策略与护栏：按「策略 / 限制」分卡片 -->
        <el-tab-pane label="策略与护栏" name="guardrails">
          <section class="app-card">
            <h3 class="block-label">AI 全局策略</h3>
            <div class="setting-item">
              <div class="setting-head">
                <span class="setting-label">策略模式</span>
                <div class="setting-control">
                  <el-select v-model="settings.aiMode" size="small" style="width:280px" @change="saveSettings">
                    <el-option label="normal 正常" value="normal" />
                    <el-option label="armed 限时放行只读（改动仍审批）" value="armed" />
                    <el-option label="emergency 紧急停止" value="emergency" />
                  </el-select>
                </div>
              </div>
              <p class="setting-desc">normal 正常；armed 只放宽只读工具，改动仍逐次审批；emergency 拒绝全部调用。</p>
            </div>
            <div class="setting-item">
              <div class="setting-head">
                <span class="setting-label">紧急停止</span>
                <div class="setting-control">
                  <el-switch v-model="settings.emergencyStop" @change="saveSettings" />
                </div>
              </div>
              <p class="setting-desc">立即切断所有 MCP 工具调用（含只读），直到手动关闭。</p>
            </div>
            <div class="setting-item">
              <div class="setting-head">
                <span class="setting-label">审批超时</span>
                <div class="setting-control">
                  <el-input-number
                    v-model="settings.approvalTimeoutSecs"
                    :min="30"
                    :max="3600"
                    :step="30"
                    size="small"
                    controls-position="right"
                    @change="saveSettings"
                  />
                  <span class="unit">秒</span>
                </div>
              </div>
              <p class="setting-desc">审批无人处理时按拒绝计算，默认 300 秒。</p>
            </div>
          </section>

          <section class="app-card">
            <h3 class="block-label">调用限制</h3>
            <div class="setting-item">
              <div class="setting-head">
                <span class="setting-label">每分钟上限</span>
                <div class="setting-control">
                  <el-input-number v-model="settings.rateLimitPerMin" :min="0" :max="6000" :step="10" size="small" controls-position="right" @change="saveSettings" />
                  <span class="unit">次 / Token</span>
                </div>
              </div>
              <p class="setting-desc">0 表示不限；超限调用直接拒绝，并记入审计。</p>
            </div>
            <div class="setting-item">
              <div class="setting-head">
                <span class="setting-label">每日配额</span>
                <div class="setting-control">
                  <el-input-number v-model="settings.dailyCallQuota" :min="0" :max="1000000" :step="100" size="small" controls-position="right" @change="saveSettings" />
                  <span class="unit">次 / Token</span>
                </div>
              </div>
              <p class="setting-desc">0 表示不限；按自然日重置，看板里的「今日」用量与这里同源。</p>
            </div>
            <div class="setting-item">
              <div class="setting-head">
                <span class="setting-label">同类审批免问</span>
                <div class="setting-control">
                  <el-input-number v-model="settings.approvalRememberMins" :min="0" :max="240" :step="5" size="small" controls-position="right" @change="saveSettings" />
                  <span class="unit">分钟</span>
                </div>
              </div>
              <p class="setting-desc">
                批准后有效期内，工具、目标与操作内容完全相同的调用免问；0 表示逐次审批。sudo、无 WHERE 的 DML 与流水线不记忆。
              </p>
            </div>
            <div class="setting-item">
              <div class="setting-head">
                <span class="setting-label">流水线并发上限</span>
                <div class="setting-control">
                  <el-input-number v-model="settings.pipelineMaxConcurrent" :min="1" :max="20" size="small" controls-position="right" @change="saveSettings" />
                  <span class="unit">条</span>
                </div>
              </div>
              <p class="setting-desc">同时运行的流水线数量上限；同一条流水线始终互斥，不会并发堆叠。</p>
            </div>
            <div class="setting-item">
              <div class="setting-head">
                <span class="setting-label">备份提醒周期</span>
                <div class="setting-control">
                  <el-input-number v-model="settings.backupRemindDays" :min="0" :max="365" size="small" controls-position="right" @change="saveSettings" />
                  <span class="unit">天</span>
                </div>
              </div>
              <p class="setting-desc">超过该天数未导出加密配置备份时，概览会提醒。0 表示按 14 天。</p>
            </div>
          </section>
        </el-tab-pane>
      </el-tabs>
    </div>

    <el-dialog v-model="deniedOpen" title="Token 工具级禁用" width="560px" append-to-body destroy-on-close>
      <p class="system-setting-hint" style="margin-bottom:10px">
        勾选后该 Token 调用对应工具会直接拒绝（比整档策略更细）。当前：{{ deniedForm.name || '—' }}
      </p>
      <el-input v-model="deniedKw" size="small" clearable placeholder="筛选工具名" style="margin-bottom:10px" />
      <el-checkbox-group v-model="deniedForm.deniedTools" class="denied-tools">
        <el-checkbox
          v-for="t in deniedToolOptions"
          :key="t.name"
          :label="t.name"
        >
          <code class="mono">{{ t.name }}</code>
          <span class="tool-desc">{{ t.title }}</span>
        </el-checkbox>
      </el-checkbox-group>
      <template #footer>
        <el-button @click="deniedOpen = false">取消</el-button>
        <el-button type="primary" :loading="deniedSaving" @click="saveDeniedTools">保存</el-button>
      </template>
    </el-dialog>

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

    <el-dialog v-model="cursorRuleOpen" :title="`${ruleClientName} 规则（复制粘贴）`" width="640px" append-to-body>
      <p class="system-setting-hint" style="margin-bottom:8px">复制后粘贴到 {{ ruleClientName }} 的 User Rules / 项目 Rules。正文不含文件标记，可直接用。</p>
      <el-input v-model="cursorRuleText" type="textarea" :rows="14" readonly class="rule-preview" />
      <template #footer>
        <el-button type="primary" @click="copy(cursorRuleText)">复制</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { Refresh, Download, Upload, Delete, Document } from '@element-plus/icons-vue'
import * as App from '@/api/app'
import { formatTime } from '../utils/formatTime'

const props = defineProps({ active: { type: Boolean, default: false } })
// 页签：客户端接入 / Token / 工具目录 / 策略与护栏
const activeTab = ref('clients')
const status = ref({})
const settings = reactive({
  enabled: false,
  autoStart: false,
  httpPort: 18766,
  aiMode: 'normal',
  emergencyStop: false,
  approvalTimeoutSecs: 300,
  rateLimitPerMin: 0,
  dailyCallQuota: 0,
  approvalRememberMins: 0,
  pipelineMaxConcurrent: 3,
  backupRemindDays: 14,
  // 前端已无通知入口，这两个字段仅随设置原样往返，避免保存时把后端通知开关置零
  notifyBlocked: true,
  notifyPipelineFail: true,
})
const snippets = ref({ httpJson: '', stdioJson: '', claudeJson: '' })
const tokens = ref([])
// 今日用量：tokenId → 次数（本机直连记为 local）
const usageToday = ref({})
const toolCatalog = ref([])
const promptCatalog = ref([])
const toolKeyword = ref('')
const toolKind = ref('')
const clients = ref([])
const busy = ref('')
const plainOpen = ref(false)
const plainToken = ref('')
const cursorRuleOpen = ref(false)
const cursorRuleText = ref('')
const ruleClientName = ref('Cursor')
const deniedOpen = ref(false)
const deniedSaving = ref(false)
const deniedKw = ref('')
const deniedForm = reactive({ id: '', name: '', deniedTools: [], servers: [], databases: [], cidrs: [] })
const deniedToolOptions = computed(() => {
  const kw = deniedKw.value.trim().toLowerCase()
  return (toolCatalog.value || []).filter((t) => {
    if (!kw) return true
    return String(t.name || '').toLowerCase().includes(kw) || String(t.title || '').toLowerCase().includes(kw)
  })
})

function avatarLetter(name) {
  const s = String(name || '?').trim()
  return (s[0] || '?').toUpperCase()
}

function needsGuidance(c) {
  // 仅已接入且需落盘规则的客户端显示红点；复制型客户端由用户自己粘贴，不提示
  return !!(c && c.linked && c.guidanceMode === 'file' && !c.guidanceOk)
}
function guidanceTip(c) {
  if (!c) return ''
  if (c.guidanceMode === 'copy') return `复制规则到 ${c.name}（User Rules / 项目 Rules）`
  if (!c.linked) return '接入后再写规则'
  if (c.guidanceOk) return `规则已写入${c.guidancePath ? '：' + c.guidancePath : ''}`
  return '写规则（红点=未写，或规则内容已过时）'
}
async function onGuidance(c) {
  if (c.guidanceMode === 'copy') {
    ruleClientName.value = c.name || 'Cursor'
    cursorRuleText.value = (await App.GetMCPGuidancePreview(c.id)) || ''
    cursorRuleOpen.value = true
    return
  }
  try {
    await App.WriteMCPGuidance(c.id)
    ElMessage.success('已写入规则（仅替换标记区间，写前已备份 .tnexus.bak）')
    await refresh()
  } catch (e) {
    ElMessage.error(friendlyError(e, '写规则失败'))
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
  usageToday.value = (await App.GetMCPUsageToday()) || {}
  toolCatalog.value = (await App.GetMCPToolCatalog()) || []
  promptCatalog.value = (await App.GetMCPPromptCatalog()) || []
}

// 工具目录按关键字与风险档过滤；描述里也搜一遍，方便找「能传文件」这类能力
const filteredTools = computed(() => {
  const kw = toolKeyword.value.trim().toLowerCase()
  const kind = toolKind.value
  return (toolCatalog.value || []).filter((t) => {
    if (kind && t.kind !== kind) return false
    if (!kw) return true
    return `${t.name} ${t.title} ${t.description}`.toLowerCase().includes(kw)
  })
})

function kindLabel(kind) {
  if (kind === 'meta') return '元工具'
  if (kind === 'readonly') return '只读'
  return '改动'
}

function scopeLabel(scope) {
  return ({ none: '无', server: '服务器', database: '数据库', pipeline: '流水线', s3: '对象存储' })[scope] || scope || '无'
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
    rateLimitPerMin: Number(settings.rateLimitPerMin) || 0,
    dailyCallQuota: Number(settings.dailyCallQuota) || 0,
    approvalRememberMins: Number(settings.approvalRememberMins) || 0,
    pipelineMaxConcurrent: Number(settings.pipelineMaxConcurrent) || 1,
    backupRemindDays: Number(settings.backupRemindDays) || 0,
    notifyBlocked: !!settings.notifyBlocked,
    notifyPipelineFail: !!settings.notifyPipelineFail,
  })
  await refresh()
  ElMessage.success('设置已保存')
}

function openDeniedTools(row) {
  deniedForm.id = row.id
  deniedForm.name = row.name || ''
  deniedForm.deniedTools = [...(row.deniedTools || [])]
  deniedForm.servers = [...(row.servers || [])]
  deniedForm.databases = [...(row.databases || [])]
  deniedForm.cidrs = [...(row.cidrs || [])]
  deniedKw.value = ''
  deniedOpen.value = true
}

async function saveDeniedTools() {
  if (!deniedForm.id) return
  deniedSaving.value = true
  try {
    await App.UpdateMCPToken({
      id: deniedForm.id,
      name: deniedForm.name,
      servers: deniedForm.servers,
      databases: deniedForm.databases,
      cidrs: deniedForm.cidrs,
      deniedTools: deniedForm.deniedTools,
    })
    ElMessage.success('已更新工具禁用')
    deniedOpen.value = false
    await refresh()
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  } finally {
    deniedSaving.value = false
  }
}

function openTab(tab) {
  if (tab) activeTab.value = tab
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
    ElMessage.error(friendlyError(e, '接入失败'))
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
    ElMessage.error(friendlyError(e, '移除失败'))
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
    ElMessage.error(friendlyError(e, '导出失败'))
  }
}

const diagLoading = ref(false)

async function exportDiagnostics() {
  diagLoading.value = true
  try {
    const res = await App.ExportDiagnostics()
    if (res?.path) ElMessage.success(`诊断包已生成：${res.path}`)
  } catch (e) {
    ElMessage.error(friendlyError(e, '导出诊断包失败'))
  } finally {
    diagLoading.value = false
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
    ElMessage.error(friendlyError(e, '导入失败'))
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
defineExpose({ refresh, openTab })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: transparent; color: var(--app-text); }
.head-url { color: var(--app-text-muted); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); }
.section-bar { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 8px; }
.row { display: flex; gap: 12px; align-items: center; flex-wrap: wrap; }
.system-setting-hint { font-size: 12px; color: var(--app-text-muted); }
.svc-card { padding: 12px 16px; margin-bottom: 12px; }
.svc-line { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.svc-meta { font-size: 12px; color: var(--app-text-muted); }
.svc-meta.warn { color: var(--warning); }
.mcp-tabs :deep(.el-tabs__header) { margin: 0 0 14px; }
.mcp-tabs :deep(.el-tabs__content) { padding: 0; }
.tab-badge {
  display: inline-flex; align-items: center; height: 16px; min-width: 16px; padding: 0 5px; margin-left: 6px;
  border-radius: 999px; font-size: 10.5px; font-weight: 600;
  color: var(--app-text-muted); background: var(--app-inset-bg); border: 1px solid var(--app-border);
}
.setting-item { padding: 14px 0; border-bottom: 1px solid var(--app-border); }
.setting-item:last-child { border-bottom: none; padding-bottom: 4px; }
.setting-head { display: flex; align-items: center; justify-content: space-between; gap: 24px; }
.setting-label { font-size: 13px; font-weight: 600; color: var(--app-text); }
.setting-control { display: flex; align-items: center; justify-content: flex-end; gap: 8px; flex-shrink: 0; }
.setting-desc { margin: 8px 0 0; max-width: 76%; font-size: 12px; line-height: 1.5; color: var(--app-text-muted); }
.unit { font-size: 12px; color: var(--app-text-muted); }
.mono { font-family: var(--app-font-mono, ui-monospace, Menlo, monospace); font-size: 12px; }
.pre { background: var(--surface-2); padding: 12px; border-radius: var(--r-md); border: 1px solid var(--hairline); max-height: 220px; overflow: auto; white-space: pre-wrap; word-break: break-all; }
.client-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
.client-card {
  background: var(--surface);
  border: 1px solid var(--hairline);
  border-radius: var(--r-lg);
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
.client-avatar[data-id='qoder'] { background: #4338ca; }
.client-name-line { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.client-desc { margin: 4px 0 0; font-size: 12px; color: var(--app-text-muted); }
.client-path-row { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.path-input { flex: 1; min-width: 120px; }
.import-btn { flex-shrink: 0; }
.tag {
  display: inline-flex; align-items: center; height: 20px; padding: 0 8px; border-radius: var(--r-full);
  font-size: 10px; font-weight: 700; background: var(--surface-2); color: var(--muted); border: 1px solid var(--hairline);
}
.tag.host, .tag.linked { color: var(--accent); border-color: color-mix(in oklch, var(--accent) 35%, var(--hairline)); background: color-mix(in oklch, var(--accent) 12%, transparent); }
.tag.off { color: var(--muted); }
.icon-btn {
  display: inline-flex; align-items: center; justify-content: center; min-width: 28px; height: 28px; padding: 0 8px;
  border-radius: var(--r-sm); border: 1px solid var(--hairline); background: var(--surface);
  color: var(--muted); cursor: pointer; flex-shrink: 0;
}
.icon-btn:hover { color: var(--fg); border-color: var(--border-strong); }
.icon-btn.danger:hover { color: var(--danger); border-color: color-mix(in oklch, var(--danger) 45%, var(--hairline)); }
.icon-btn:disabled { opacity: 0.5; cursor: not-allowed; }
.icon-btn.stale { border-color: color-mix(in oklch, var(--danger) 40%, var(--hairline)); }
.icon-btn.ok { border-color: color-mix(in oklch, var(--accent) 40%, var(--hairline)); }
.guidance-btn { min-width: 56px; gap: 4px; white-space: nowrap; }
.status-dot { width: 6px; height: 6px; border-radius: 50%; flex-shrink: 0; }
.status-dot.warn { background: var(--danger); }
.status-dot.ok { background: var(--accent); }
.rule-preview :deep(textarea) {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
}
.plain-box {
  margin-top: 12px; padding: 12px; border-radius: var(--r-md); background: var(--surface-2);
  border: 1px solid var(--hairline); word-break: break-all; font-family: ui-monospace, monospace; font-size: 12px;
}
@media (max-width: 900px) {
  .client-grid { grid-template-columns: 1fr; }
  .head-row { flex-direction: column; }
  .head-status { justify-content: flex-start; }
  .setting-desc { max-width: 100%; }
}
.tool-cell { display: flex; flex-direction: column; gap: 1px; min-width: 0; }
.tool-title { font-size: 11px; color: var(--app-text-muted); }
.tool-desc { font-size: 12px; color: var(--app-text-muted); }
.kbadge {
  display: inline-flex; align-items: center; height: 18px; padding: 0 7px;
  border-radius: 4px; font-size: 10.5px; font-weight: 600;
}
.kbadge.readonly { color: var(--accent); background: color-mix(in oklch, var(--accent) 16%, transparent); }
.kbadge.mutating { color: var(--danger); background: color-mix(in oklch, var(--danger) 16%, transparent); }
.kbadge.meta { color: var(--info); background: color-mix(in oklch, var(--info) 16%, transparent); }
.denied-tools {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 360px;
  overflow: auto;
  padding: 4px 2px;
}
.denied-tools :deep(.el-checkbox) {
  margin-right: 0;
  height: auto;
  align-items: flex-start;
  white-space: normal;
}
.denied-tools .tool-desc { margin-left: 6px; }
</style>
