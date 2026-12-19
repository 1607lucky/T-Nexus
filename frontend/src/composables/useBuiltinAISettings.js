import { reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '@/api/app'

// 模型设置的读取 / 保存 / 测连，以及 API Key 的「掩码不为空即保留」语义。
//
// Key 的处理是有坑的：界面上显示的是掩码，用户没动它就不能把掩码当密钥存进去，
// 也不能用空串把已存密钥冲掉。这段判断原先和会话、流式逻辑混在一个文件里，
// 抽出来后「提交什么」只有一处定义。
//
// 设置面板的交互（Key 确认、测连、恢复默认提示）也一并收在这里：
// 它们都围绕「表单里这份值能不能落盘」，放在页面里会变成第二处真相。

const API_KEY_MASK = '********'
// 测连结论放在 sessionStorage：刷新后仍能显示上次结果，退出应用即清
const CONN_KEY = 't-nexus-builtin-ai-conn'

/**
 * 内置 AI 设置的读写
 * @param {{ onError?: (msg: string) => void }} [opts] onError 用于把失败抛给页面提示
 * @returns {object}
 */
export function useBuiltinAISettings(opts = {}) {
  const settings = reactive(blankSettings())
  const form = reactive({ ...settings })
  const saving = ref(false)
  const testing = ref(false)
  const apiKeyDirty = ref(false)
  const connState = ref(null)

  /** 表单初值：字段顺序与后端保持一致 */
  function blankSettings() {
    return {
      enabled: false,
      baseUrl: '',
      model: '',
      apiKey: '',
      hasApiKey: false,
      activeProfileId: '',
      profiles: [],
      allowTools: true,
      allowMutating: false,
      maxRounds: 8,
      roundTimeoutSecs: 120,
      totalTimeoutSecs: 600,
      dailyChatQuota: 0,
      dailyChatUsed: 0,
      systemPrompt: '',
      maxMessages: 200,
      maxSessions: 40,
      defaultSystemPrompt: '',
    }
  }

  /**
   * 把后端返回值写进 settings（做了缺省归一，避免表单出现 undefined）
   * @param {object} s 后端设置
   * @returns {void}
   */
  function applySettings(s) {
    Object.assign(settings, {
      enabled: !!s.enabled,
      baseUrl: s.baseUrl || '',
      model: s.model || '',
      apiKey: '',
      hasApiKey: !!s.hasApiKey,
      activeProfileId: s.activeProfileId || '',
      profiles: Array.isArray(s.profiles) ? s.profiles.map((p) => ({ ...p })) : [],
      allowTools: s.allowTools !== false,
      allowMutating: !!s.allowMutating,
      maxRounds: s.maxRounds || 8,
      roundTimeoutSecs: s.roundTimeoutSecs || 120,
      totalTimeoutSecs: s.totalTimeoutSecs ?? 600,
      dailyChatQuota: Number(s.dailyChatQuota) || 0,
      dailyChatUsed: Number(s.dailyChatUsed) || 0,
      systemPrompt: s.systemPrompt || '',
      maxMessages: Number(s.maxMessages) || 200,
      maxSessions: Number(s.maxSessions) || 40,
      defaultSystemPrompt: s.defaultSystemPrompt || '',
    })
  }

  /** 表单回到「已存状态」：有密钥就显示掩码，没有就留空 */
  function syncApiKeyField() {
    apiKeyDirty.value = false
    form.apiKey = settings.hasApiKey ? API_KEY_MASK : ''
  }

  /**
   * 提交给后端的密钥：未改动或仍是掩码时传空串（后端据此保留原值）
   * @returns {string}
   */
  function apiKeyForSave() {
    const v = String(form.apiKey || '').trim()
    if (!apiKeyDirty.value || v === '' || v === API_KEY_MASK) return ''
    return v
  }

  /**
   * 读设置并同步表单
   * @param {{ errorLabel?: string }} [o]
   * @returns {Promise<boolean>}
   */
  async function loadSettings(o = {}) {
    try {
      const s = (await App.GetBuiltinAISettings()) || {}
      applySettings(s)
      Object.assign(form, { ...settings })
      syncApiKeyField()
      return true
    } catch (e) {
      opts.onError?.(o.errorLabel || '读取设置失败')
      return false
    }
  }

  /**
   * 保存设置
   * @returns {Promise<boolean>} 是否保存成功
   */
  async function saveSettings({ includeApiKey = true } = {}) {
    if (saving.value) return false
    saving.value = true
    try {
      const saved = await App.SaveBuiltinAISettings({
        enabled: !!form.enabled,
        baseUrl: form.baseUrl.trim(),
        model: form.model.trim(),
        apiKey: includeApiKey ? apiKeyForSave() : '',
        activeProfileId: form.activeProfileId || '',
        profiles: Array.isArray(form.profiles) ? form.profiles : [],
        allowTools: !!form.allowTools,
        allowMutating: !!form.allowMutating,
        maxRounds: form.maxRounds,
        roundTimeoutSecs: form.roundTimeoutSecs || 120,
        totalTimeoutSecs: form.totalTimeoutSecs || 0,
        dailyChatQuota: form.dailyChatQuota || 0,
        systemPrompt: form.systemPrompt,
      })
      applySettings(saved)
      Object.assign(form, { ...settings })
      syncApiKeyField()
      return true
    } catch (e) {
      opts.onError?.('保存失败')
      return false
    } finally {
      saving.value = false
    }
  }

  /**
   * 探测连通性：先落盘再测，避免测的是旧配置
   * @returns {Promise<void>}
   */
  async function probe() {
    testing.value = true
    try {
      const ok = await saveSettings({ includeApiKey: false })
      if (!ok) return
      const res = await App.TestBuiltinAI()
      const at = new Date().toISOString()
      connState.value = res?.ok
        ? { ok: true, message: `${res.message || '连通正常'} · ${res.model || ''} · ${res.latencyMs || 0}ms`, at }
        : { ok: false, message: res?.message || '测连失败', at }
    } catch {
      connState.value = { ok: false, message: '测连失败', at: new Date().toISOString() }
    } finally {
      testing.value = false
    }
  }

  /**
   * 其它项变更即落盘（不动 Key，避免把掩码当密钥存）
   * @returns {Promise<void>}
   */
  async function persistOther() {
    await saveSettings({ includeApiKey: false })
  }

  /**
   * 恢复默认系统提示：只填回默认值，离开输入框后由面板统一落盘
   * @returns {void}
   */
  function restoreDefaultPrompt() {
    form.systemPrompt = settings.defaultSystemPrompt || ''
    persistOther()
    ElMessage.success('已填入默认提示，离开输入框会保存')
  }

  /** Key 输入框获得焦点：清掉掩码，方便直接粘贴 */
  function onApiKeyFocus() {
    if (!apiKeyDirty.value && form.apiKey === API_KEY_MASK) form.apiKey = ''
  }

  /** 标记 Key 已改动（失焦时才确认保存） */
  function onApiKeyInput() {
    apiKeyDirty.value = true
  }

  /**
   * Key 失焦：确认后才保存；取消或非法值一律回到已存状态
   * @returns {Promise<void>}
   */
  async function onApiKeyBlur() {
    const v = String(form.apiKey || '').trim()
    if (!apiKeyDirty.value || v === '' || v === API_KEY_MASK) {
      syncApiKeyField()
      return
    }
    const clearing = v === '-'
    try {
      await ElMessageBox.confirm(
        clearing ? '确定清空已保存的 API Key？' : '是否保存新的 API Key？',
        clearing ? '清空密钥' : '保存密钥',
        { type: 'warning', confirmButtonText: clearing ? '清空' : '保存', cancelButtonText: '取消' },
      )
    } catch {
      syncApiKeyField()
      return
    }
    if (await saveSettings()) persistConn()
  }

  /**
   * 测连：先确认 Key 已保存，再探测并把结论提示给用户
   * @returns {Promise<void>}
   */
  async function testConn() {
    if (apiKeyDirty.value) {
      const v = String(form.apiKey || '').trim()
      if (v && v !== API_KEY_MASK) {
        ElMessage.warning('API Key 尚未确认保存，请先离开输入框并确认')
        return
      }
    }
    await probe()
    const c = connState.value
    if (!c) return
    persistConn()
    if (c.ok) ElMessage.success(c.message)
    else ElMessage.warning(c.message)
  }

  /** 把测连结论存进 sessionStorage（刷新后还能看到上次结果） */
  function persistConn() {
    try {
      if (connState.value) sessionStorage.setItem(CONN_KEY, JSON.stringify(connState.value))
      else sessionStorage.removeItem(CONN_KEY)
    } catch { /* 存储不可用时只影响本次展示 */ }
  }

  /** 从 sessionStorage 恢复测连结论 */
  function loadConnState() {
    try {
      const raw = sessionStorage.getItem(CONN_KEY)
      if (raw) connState.value = JSON.parse(raw)
    } catch {
      connState.value = null
    }
  }

  /** 切换已保存的模型档案 */
  async function selectProfile(id) {
    const pid = String(id || '').trim()
    const hit = (form.profiles || []).find((p) => p.id === pid)
    if (!hit) {
      form.activeProfileId = ''
      await saveSettings({ includeApiKey: false })
      return
    }
    form.activeProfileId = hit.id
    form.baseUrl = hit.baseUrl || form.baseUrl
    form.model = hit.model || form.model
    const ok = await saveSettings({ includeApiKey: false })
    if (ok) ElMessage.success(`已切换至「${hit.name || hit.model}」`)
  }

  /** 将当前配置另存为模型档案 */
  async function saveCurrentAsProfile() {
    let name = ''
    try {
      const { value } = await ElMessageBox.prompt('输入档案名称（用于快速切换）', '另存为模型档案', {
        inputValue: form.model || '',
        confirmButtonText: '保存',
        cancelButtonText: '取消',
      })
      name = String(value || '').trim()
    } catch {
      return
    }
    if (!name) return
    const id = `p_${Date.now().toString(36)}`
    form.profiles = [
      ...(form.profiles || []),
      {
        id,
        name,
        baseUrl: form.baseUrl.trim(),
        model: form.model.trim(),
        apiKey: apiKeyForSave(),
      },
    ]
    form.activeProfileId = id
    const ok = await saveSettings({ includeApiKey: true })
    if (ok) ElMessage.success(`已保存档案「${name}」`)
  }

  /** 删除当前选中的模型档案 */
  async function deleteActiveProfile() {
    const pid = form.activeProfileId
    if (!pid) return
    form.profiles = (form.profiles || []).filter((p) => p.id !== pid)
    form.activeProfileId = ''
    const ok = await saveSettings({ includeApiKey: false })
    if (ok) ElMessage.success('已删除模型档案')
  }

  return {
    API_KEY_MASK,
    settings, form, saving, testing, apiKeyDirty, connState,
    applySettings, syncApiKeyField, apiKeyForSave, loadSettings, saveSettings,
    persistOther, restoreDefaultPrompt,
    onApiKeyFocus, onApiKeyInput, onApiKeyBlur, testConn, persistConn, loadConnState,
    selectProfile, saveCurrentAsProfile, deleteActiveProfile,
  }
}
