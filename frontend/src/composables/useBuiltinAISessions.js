import { computed, ref } from 'vue'
import * as App from '@/api/app'

// 对话会话的列表与生命周期：刷新、新建、选中、重命名、置顶、批量删除。
//
// 「选中」会把消息列表一起换掉，因此这里持有 messages 与运行态。
// 但流式增量怎么合并（节拍）、事件怎么归因（世代）不在这里，
// 那是 useBuiltinAIChatStream 与页面编排的事。

/**
 * 会话管理
 * @param {{
 *   onError?: (msg: string) => void,
 *   onBeforeSelect?: () => void,
 *   onAfterMessages?: (session: object) => void,
 * }} hooks
 *   onBeforeSelect 切会话前清气泡；onAfterMessages 消息换完后处理运行态
 * @returns {object}
 */
export function useBuiltinAISessions(hooks = {}) {
  const sessions = ref([])
  const activeId = ref('')
  const messages = ref([])
  const selectMode = ref(false)
  const selectedIds = ref([])
  const deleting = ref(false)

  const activeSession = computed(() => sessions.value.find((s) => s.id === activeId.value) || null)
  const allSelected = computed(() => sessions.value.length > 0 && selectedIds.value.length === sessions.value.length)
  const someSelected = computed(() => selectedIds.value.length > 0)

  /**
   * 只更新单个会话字段：状态没变就不造新数组，
   * 否则流式期间每次事件都会让整页重渲染。
   * @param {string} id 会话 id
   * @param {object} patch 字段补丁
   * @returns {void}
   */
  function patchSession(id, patch) {
    if (!id) return
    const cur = sessions.value.find((s) => s.id === id)
    if (!cur) return
    let changed = false
    for (const k of Object.keys(patch)) {
      if (cur[k] !== patch[k]) {
        changed = true
        break
      }
    }
    if (!changed) return
    sessions.value = sessions.value.map((s) => (s.id === id ? { ...s, ...patch } : s))
  }

  /**
   * 标记会话是否在生成中
   * @param {string} id 会话 id
   * @param {boolean} on 是否在跑
   * @returns {void}
   */
  function markRunning(id, on) {
    const cur = sessions.value.find((s) => s.id === id)
    if (cur && !!cur.running === !!on) return
    patchSession(id, { running: !!on })
  }

  /**
   * 刷新列表；当前没有选中且已有会话时自动选第一个
   * @returns {Promise<void>}
   */
  async function refresh() {
    try {
      sessions.value = (await App.ListBuiltinAISessions()) || []
      if (!activeId.value && sessions.value.length) await select(sessions.value[0].id)
    } catch {
      sessions.value = []
    }
  }

  /**
   * 拉取会话详情并替换消息列表
   * @param {string} id 会话 id
   * @returns {Promise<object|null>} 会话详情，失败返回 null
   */
  async function fetchSession(id) {
    try {
      return await App.GetBuiltinAISession(id)
    } catch {
      return null
    }
  }

  /**
   * 切换会话
   * @param {string} id 会话 id
   * @returns {Promise<void>}
   */
  async function select(id) {
    hooks.onBeforeSelect?.()
    activeId.value = id
    const s = await fetchSession(id)
    if (!s) {
      messages.value = []
      // 取不到详情就当作未在生成：否则界面会一直停在「生成中」等一个不会来的事件
      hooks.onAfterMessages?.(null)
      hooks.onError?.('读取对话失败')
      return
    }
    messages.value = s.messages || []
    hooks.onAfterMessages?.(s)
  }

  /**
   * 新建会话并选中
   * @returns {Promise<void>}
   */
  async function create() {
    try {
      const s = await App.NewBuiltinAISession()
      await refresh()
      await select(s.id)
    } catch {
      hooks.onError?.('新建失败')
    }
  }

  /**
   * 重命名当前会话
   * @param {string} id 会话 id
   * @param {string} title 新标题
   * @returns {Promise<boolean>} 是否成功（无变化视为成功）
   */
  async function rename(id, title) {
    const t = String(title || '').trim()
    if (!id || !t) return false
    try {
      const s = await App.RenameBuiltinAISession(id, t)
      sessions.value = sessions.value.map((x) => (x.id === s.id ? { ...x, ...s } : x))
      return true
    } catch {
      hooks.onError?.('重命名失败')
      return false
    }
  }

  /**
   * 切换置顶
   * @param {object} s 会话
   * @returns {Promise<void>}
   */
  async function togglePin(s) {
    try {
      await App.SetBuiltinAISessionPinned(s.id, !s.pinned)
      await refresh()
    } catch {
      hooks.onError?.('置顶失败')
    }
  }

  /** 进入批量管理 */
  function enterSelect() {
    selectMode.value = true
    selectedIds.value = []
  }

  /** 退出批量管理 */
  function exitSelect() {
    selectMode.value = false
    selectedIds.value = []
  }

  /**
   * 勾选 / 取消勾选
   * @param {string} id 会话 id
   * @param {boolean} on 是否选中
   * @returns {void}
   */
  function toggleSelect(id, on) {
    const set = new Set(selectedIds.value)
    if (on) set.add(id)
    else set.delete(id)
    selectedIds.value = [...set]
  }

  /**
   * 全选 / 全不选
   * @param {boolean} on 是否全选
   * @returns {void}
   */
  function toggleSelectAll(on) {
    selectedIds.value = on ? sessions.value.map((s) => s.id) : []
  }

  /**
   * 删除选中的会话
   * @returns {Promise<{deleted: number, activeRemoved: boolean}>}
   */
  async function removeSelected() {
    const ids = [...selectedIds.value]
    if (!ids.length) return { deleted: 0, activeRemoved: false }
    deleting.value = true
    try {
      await App.DeleteBuiltinAISessions(ids)
      const activeRemoved = ids.includes(activeId.value)
      if (activeRemoved) {
        activeId.value = ''
        messages.value = []
      }
      selectedIds.value = []
      selectMode.value = false
      await refresh()
      if (!activeId.value && sessions.value.length) await select(sessions.value[0].id)
      return { deleted: ids.length, activeRemoved }
    } catch {
      hooks.onError?.('删除失败')
      return { deleted: 0, activeRemoved: false }
    } finally {
      deleting.value = false
    }
  }

  return {
    sessions, activeId, messages, selectMode, selectedIds, deleting,
    activeSession, allSelected, someSelected,
    patchSession, markRunning, refresh, fetchSession, select, create, rename, togglePin,
    enterSelect, exitSelect, toggleSelect, toggleSelectAll, removeSelected,
  }
}
