<template>
  <div class="view-page mcp-page">
    <header class="page-head">
      <div class="head-row">
        <div class="head-title">
          <h2 class="hub-main-title">MCP 接入</h2>
          <p class="page-desc">先接客户端，再按需管令牌与策略 · 与「内置 AI」可同时用</p>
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
          <el-switch :model-value="settings.enabled" active-text="启用 HTTP" @update:model-value="(v) => setSetting('enabled', v)" />
          <el-switch
            :model-value="settings.autoStart"
            active-text="启动时自动开启"
            @update:model-value="(v) => setSetting('autoStart', v)"
          />
          <span class="vdivider" />
          <span class="system-setting-hint">端口</span>
          <el-input-number
            :model-value="settings.httpPort"
            :min="1024"
            :max="65535"
            size="small"
            controls-position="right"
            @change="(v) => setSetting('httpPort', v)"
          />
          <span class="vdivider" />
          <span class="svc-meta">{{ toolCatalog.length }} 个工具</span>
          <span class="svc-meta">{{ tokens.length }} 个 Token</span>
          <span v-if="status.pendingCount" class="svc-meta warn">{{ status.pendingCount }} 条待审批</span>
        </div>
      </section>

      <el-tabs v-model="activeTab" class="mcp-tabs">
        <!-- 客户端接入：一键写入配置 + 手动片段 -->
        <el-tab-pane label="一键接入" name="clients">
          <McpClientGrid
            :clients="clients"
            :busy="busy"
            @install="installClient"
            @uninstall="uninstallClient"
            @guidance="onGuidance"
          />
          <McpSnippetPanel
            :snippets="snippets"
            :token="manualToken"
            :token-name="manualTokenName"
            :issuing="manualIssuing"
            :online="!!status.online"
            @update:token-name="(v) => (manualTokenName = v)"
            @issue-token="issueManualToken"
            @one-click-prompt="oneClickCopyPrompt"
            @clear-token="clearManualToken"
            @copy="copy"
          />
        </el-tab-pane>

        <!-- Token：签发与用量 -->
        <el-tab-pane name="tokens">
          <template #label>
            Scoped Token
            <span v-if="tokens.length" class="tab-badge">{{ tokens.length }}</span>
          </template>
          <McpTokenTable
            :tokens="tokens"
            :usage-today="usageToday"
            @issue="issueToken"
            @denied-tools="openDeniedTools"
            @revoke="revoke"
          />
        </el-tab-pane>

        <!-- 工具目录：只读浏览，单独一页 -->
        <el-tab-pane name="tools">
          <template #label>
            工具目录
            <span v-if="toolCatalog.length" class="tab-badge">{{ toolCatalog.length }}</span>
          </template>
          <McpToolCatalogPanel
            v-model:keyword="toolKeyword"
            v-model:kind="toolKind"
            :filtered="filteredTools"
            :total="toolCatalog.length"
            :prompts="promptCatalog"
          />
        </el-tab-pane>

        <!-- 策略与护栏：按「策略 / 限制」分卡片 -->
        <el-tab-pane label="策略与配额" name="guardrails">
          <McpGuardrailPanel :settings="settings" @set="setSetting" />
        </el-tab-pane>
      </el-tabs>
    </div>

    <McpPlainTokenDialog v-model:open="plainOpen" :token="plainToken" @copy="copy(plainToken)" />

    <McpDeniedToolsDialog
      v-model:open="deniedOpen"
      :saving="deniedSaving"
      :form="deniedForm"
      :options="deniedToolOptions"
      :keyword="deniedKw"
      @update:keyword="(v) => (deniedKw = v)"
      @update:denied="(v) => (deniedForm.deniedTools = v)"
      @save="saveDeniedTools"
    />

    <McpRuleDialog
      v-model:open="ruleOpen"
      :client-name="ruleClientName"
      :text="ruleText"
      @copy="copy(ruleText)"
    />
  </div>
</template>

<script setup>
import { ref, watch } from 'vue'
import { Refresh, Document } from '@element-plus/icons-vue'
import { useMcpAccessData, useMcpActions } from '../composables/useMcpAccess'
import McpClientGrid from '../components/mcp/McpClientGrid.vue'
import McpSnippetPanel from '../components/mcp/McpSnippetPanel.vue'
import McpTokenTable from '../components/mcp/McpTokenTable.vue'
import McpToolCatalogPanel from '../components/mcp/McpToolCatalogPanel.vue'
import McpGuardrailPanel from '../components/mcp/McpGuardrailPanel.vue'
import McpPlainTokenDialog from '../components/mcp/McpPlainTokenDialog.vue'
import McpDeniedToolsDialog from '../components/mcp/McpDeniedToolsDialog.vue'
import McpRuleDialog from '../components/mcp/McpRuleDialog.vue'

// MCP 接入页只做装配：数据面（useMcpAccessData）与动作面（useMcpActions）分开，
// 四个页签各一个面板组件，三个对话框各一个组件。
const props = defineProps({ active: { type: Boolean, default: false } })

// 页签：客户端接入 / Token / 工具目录 / 策略与护栏
const activeTab = ref('clients')

const data = useMcpAccessData()
const {
  status,
  settings,
  snippets,
  tokens,
  usageToday,
  toolCatalog,
  promptCatalog,
  clients,
  toolKeyword,
  toolKind,
  filteredTools,
  refresh,
  saveSettings,
} = data

const actions = useMcpActions({ refresh, toolCatalog, snippets })
const {
  busy,
  diagLoading,
  plainOpen,
  plainToken,
  manualToken,
  manualTokenName,
  manualIssuing,
  deniedOpen,
  deniedSaving,
  deniedKw,
  deniedForm,
  deniedToolOptions,
  ruleOpen,
  ruleText,
  ruleClientName,
  copy,
  installClient,
  uninstallClient,
  onGuidance,
  issueToken,
  issueManualToken,
  oneClickCopyPrompt,
  clearManualToken,
  revoke,
  openDeniedTools,
  saveDeniedTools,
  exportDiagnostics,
} = actions

/**
 * 设置项改动：先写本地再整体保存（一次变更一次写回，避免逐字段请求）
 * @param {string} key 字段名
 * @param {*} value 新值
 */
function setSetting(key, value) {
  settings[key] = value
  saveSettings()
}

/**
 * 供外部（如概览页卡片）跳到指定页签
 * @param {string} tab 页签名
 */
function openTab(tab) {
  if (tab) activeTab.value = tab
}

watch(
  () => props.active,
  (v) => {
    if (v) refresh()
  },
  { immediate: true },
)

defineExpose({ refresh, openTab })
</script>
