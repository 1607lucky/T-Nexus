import { computed, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { buildSettingsPayload, filterDeniedTools, filterTools, snippetTabs, MCP_SETTINGS_DEFAULTS } from '../utils/mcpCatalog'
import { buildAISelfConfigPrompt, resolveManualSource } from '../utils/mcpManualAccess'
import * as App from '@/api/app'

/**
 * MCP 接入页的数据面：状态、设置、令牌、工具目录、客户端，以及一次拉齐。
 *
 * 页签里的四块内容共用这一份快照——它们互相引用（设置里要显示工具数、
 * 令牌表要显示今日用量、客户端卡片要显示令牌状态），各自去拉会反复打后端。
 *
 * @returns {object} 快照、派生列表与保存动作
 */
export function useMcpAccessData() {
  const status = ref({})
  const settings = reactive({ ...MCP_SETTINGS_DEFAULTS })
  const snippets = ref({ httpJson: '', stdioJson: '', claudeJson: '', httpUrl: '', httpAuth: '', execPath: '', httpPort: 0 })
  const tokens = ref([])
  const usageToday = ref({})
  const toolCatalog = ref([])
  const promptCatalog = ref([])
  const clients = ref([])
  const loading = ref(false)

  const toolKeyword = ref('')
  const toolKind = ref('')

  const filteredTools = computed(() => filterTools(toolCatalog.value, { keyword: toolKeyword.value, kind: toolKind.value }))
  const tabs = computed(() => snippetTabs(snippets.value))

  /** 拉齐本页全部数据；单个接口失败不阻断其它块 */
  async function refresh() {
    loading.value = true
    const results = await Promise.allSettled([
      App.GetMCPStatus(),
      App.GetMCPSettings(),
      App.GetMCPSnippets(),
      App.ListMCPTokens(),
      App.ListMCPClients(),
      App.GetMCPUsageToday(),
      App.GetMCPToolCatalog(),
      App.GetMCPPromptCatalog(),
    ])
    const [st, cfg, sn, tk, cl, usage, tools, prompts] = results
    if (st.status === 'fulfilled') status.value = st.value || {}
    if (cfg.status === 'fulfilled') Object.assign(settings, { ...MCP_SETTINGS_DEFAULTS, ...(cfg.value || {}) })
    if (sn.status === 'fulfilled') snippets.value = sn.value || snippets.value
    if (tk.status === 'fulfilled') tokens.value = tk.value || []
    if (cl.status === 'fulfilled') clients.value = cl.value || []
    if (usage.status === 'fulfilled') usageToday.value = usage.value || {}
    if (tools.status === 'fulfilled') toolCatalog.value = tools.value || []
    if (prompts.status === 'fulfilled') promptCatalog.value = prompts.value || []
    const failed = results.filter((r) => r.status === 'rejected')
    if (failed.length) ElMessage.error(friendlyError(failed[0].reason, '部分数据读取失败'))
    loading.value = false
  }

  /** 保存设置：先读现值再整体写回，保住本页没有编辑器的字段 */
  async function saveSettings() {
    try {
      const cur = await App.GetMCPSettings()
      await App.SaveMCPSettings(buildSettingsPayload(cur, settings))
      await refresh()
      ElMessage.success('设置已保存')
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    }
  }

  return {
    status,
    settings,
    snippets,
    tokens,
    usageToday,
    toolCatalog,
    promptCatalog,
    clients,
    loading,
    toolKeyword,
    toolKind,
    filteredTools,
    tabs,
    refresh,
    saveSettings,
  }
}

/**
 * MCP 接入页的动作面：客户端接入/移除、令牌签发/撤销/工具禁用、
 * 规则写入、诊断包导出，以及三个对话框（一次可见明文 / 工具禁用 / 规则预览）。
 *
 * 与数据面分开：动作关心「点了之后做什么 + 提示什么」，数据面关心「现在是什么状态」。
 *
 * @param {{refresh: Function, toolCatalog: import('vue').Ref<Array<object>>}} deps 数据面依赖
 * @returns {object} 动作与对话框状态
 */
export function useMcpActions({ refresh, toolCatalog, snippets }) {
  const busy = ref('')
  const diagLoading = ref(false)

  // 明文令牌：只在签发后展示一次
  const plainOpen = ref(false)
  const plainToken = ref('')

  // 通用接入（其它编辑器/客户端）内存明文令牌：不落本地存储，可一键填充全部格式
  const manualToken = ref('')
  const manualTokenName = ref('')
  const manualIssuing = ref(false)

  // 工具级禁用
  const deniedOpen = ref(false)
  const deniedSaving = ref(false)
  const deniedKw = ref('')
  const deniedForm = reactive({ id: '', name: '', deniedTools: [], servers: [], databases: [], cidrs: [] })
  const deniedToolOptions = computed(() => filterDeniedTools(toolCatalog.value, deniedKw.value))

  // 规则预览（复制型客户端）
  const ruleOpen = ref(false)
  const ruleText = ref('')
  const ruleClientName = ref('Cursor')

  /**
   * 展示一次明文令牌
   * @param {string} token 明文
   */
  function showPlain(token) {
    if (!token) return
    plainToken.value = token
    plainOpen.value = true
  }

  /**
   * 复制文本并提示
   * @param {string} text 文本
   */
  async function copy(text) {
    try {
      await navigator.clipboard.writeText(text || '')
      ElMessage.success('已复制')
    } catch {
      ElMessage.warning('复制失败，请手动选择文本')
    }
  }

  /**
   * 接入客户端：签发专属令牌并写配置
   * @param {object} client 客户端
   */
  async function installClient(client) {
    busy.value = client.id
    try {
      const issued = await App.InstallMCPClient(client.id, { tokenName: client.name, servers: [], cidrs: ['127.0.0.1/32'] })
      showPlain(issued?.token)
      await refresh()
      ElMessage.success(`已接入 ${client.name}`)
    } catch (e) {
      ElMessage.error(friendlyError(e, '接入失败'))
    } finally {
      busy.value = ''
    }
  }

  /**
   * 移除客户端接入（同时删除专属令牌）
   * @param {object} client 客户端
   */
  async function uninstallClient(client) {
    try {
      await ElMessageBox.confirm(`移除 ${client.name} 接入并删除专属 Token？`, '确认移除', { type: 'warning' })
    } catch {
      return
    }
    busy.value = client.id
    try {
      await App.UninstallMCPClient(client.id)
      await refresh()
      ElMessage.success('已移除接入')
    } catch (e) {
      ElMessage.error(friendlyError(e, '移除失败'))
    } finally {
      busy.value = ''
    }
  }

  /**
   * 写规则或打开复制预览
   * @param {object} client 客户端
   */
  async function onGuidance(client) {
    if (client.guidanceMode === 'copy') {
      ruleClientName.value = client.name || 'Cursor'
      try {
        ruleText.value = (await App.GetMCPGuidancePreview(client.id)) || ''
        ruleOpen.value = true
      } catch (e) {
        ElMessage.error(friendlyError(e, '读取规则失败'))
      }
      return
    }
    try {
      await App.WriteMCPGuidance(client.id)
      ElMessage.success('已写入规则（仅替换标记区间，写前已备份 .tnexus.bak）')
      await refresh()
    } catch (e) {
      ElMessage.error(friendlyError(e, '写规则失败'))
    }
  }

  /** 手动签发一个令牌 */
  async function issueToken() {
    try {
      const issued = await App.IssueMCPToken({ name: 'manual', client: 'manual' })
      showPlain(issued?.token)
      await refresh()
      ElMessage.success('已签发')
    } catch (e) {
      ElMessage.error(friendlyError(e, '签发失败'))
    }
  }

  /** 为通用接入面板签发专属令牌并立即填充全部格式 */
  async function issueManualToken({ silent = false } = {}) {
    manualIssuing.value = true
    try {
      const name = String(manualTokenName.value || '').trim() || '自定义客户端'
      const issued = await App.IssueMCPToken({ name, client: 'manual', cidrs: ['127.0.0.1/32'] })
      if (issued?.token) {
        manualToken.value = issued.token
      }
      await refresh()
      if (!silent) ElMessage.success('已生成专属令牌（界面已打码展示，复制时自动填入真实值）')
      return issued?.token || ''
    } catch (e) {
      ElMessage.error(friendlyError(e, '生成令牌失败'))
      return ''
    } finally {
      manualIssuing.value = false
    }
  }

  /**
   * 一键接入提示词：若尚未生成专属令牌则自动签发，随后直接复制提示词到剪贴板。
   * 默认带入真实令牌（界面预览保持打码，提示词禁止助手回显明文）；
   * 当 placeholderOnly=true 时改用 <TNEXUS_TOKEN> 占位符。
   * @param {{transport?: 'http'|'stdio', placeholderOnly?: boolean}} opts
   */
  async function oneClickCopyPrompt({ transport = 'http', placeholderOnly = false } = {}) {
    let freshlyIssued = false
    if (!manualToken.value) {
      const issued = await issueManualToken({ silent: true })
      if (!issued) return
      freshlyIssued = true
    }
    const src = resolveManualSource(snippets?.value, manualToken.value)
    const text = buildAISelfConfigPrompt(src, transport, { placeholderOnly })
    try {
      await navigator.clipboard.writeText(text)
      if (placeholderOnly) {
        ElMessage.success(
          freshlyIssued
            ? '已生成专属令牌并复制占位符提示词，助手写完配置后再点「复制专属令牌」替换'
            : '已复制占位符提示词，助手写完配置后再点「复制专属令牌」替换',
        )
      } else {
        ElMessage.success(
          freshlyIssued
            ? '已生成专属令牌并复制接入提示词（已带入令牌，界面保持打码）'
            : '已复制接入提示词（已带入令牌，界面保持打码）',
        )
      }
    } catch {
      ElMessage.warning('复制失败，请手动选择提示词文本')
    }
  }

  /** 清空通用接入面板中的明文令牌 */
  function clearManualToken() {
    manualToken.value = ''
  }

  /**
   * 撤销令牌
   * @param {string} id 令牌 id
   */
  async function revoke(id) {
    try {
      await App.RevokeMCPToken(id)
      await refresh()
      ElMessage.success('已撤销')
    } catch (e) {
      ElMessage.error(friendlyError(e, '撤销失败'))
    }
  }

  /**
   * 打开工具禁用对话框
   * @param {object} row 令牌行
   */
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

  /** 保存工具级禁用 */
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
      deniedOpen.value = false
      await refresh()
      ElMessage.success('已更新工具禁用')
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    } finally {
      deniedSaving.value = false
    }
  }

  /** 导出诊断包 */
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

  return {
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
    showPlain,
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
  }
}
