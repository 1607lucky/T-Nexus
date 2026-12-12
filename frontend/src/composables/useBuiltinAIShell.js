import { ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

// 列表折叠、批量删除确认、复制、全局快捷键。
//
// 这些是「页面外壳」层面的交互：不涉及会话内容本身，也不涉及生成状态，
// 只是把散在页面里的 ElMessageBox.confirm / clipboard / keydown 收成一束。

/**
 * 页面外壳交互
 * @param {object} deps 依赖
 * @param {() => boolean} deps.isActive 本页是否是当前页（决定是否响应全局按键）
 * @param {object} deps.ui 视图状态（sessCollapsed / expanded* / showJumpBottom 等）
 * @param {() => Array<string>} deps.selectedIds 批量选中
 * @param {() => Promise<{deleted: number, activeRemoved: boolean}>} deps.removeSessions 删除
 * @param {() => void} deps.onActiveRemoved 当前会话被删后的复位
 * @param {(follow: boolean) => void} deps.setFollowing 跟随底部
 * @param {() => void} deps.scrollBottom 滚到底
 * @param {() => number} deps.messageCount 消息条数
 * @param {() => boolean} deps.isRunning 是否在生成
 * @param {() => void} deps.onStop Esc 停止
 * @param {() => void} deps.onSearchFocus ⌘F 聚焦搜索
 * @returns {object}
 */
export function useBuiltinAIShell(deps) {
  const sessCollapsed = ref(false)
  const showJumpBottom = ref(false)
  const stickToBottom = ref(true)
  const expandedTools = ref({})
  const expandedReasons = ref({})
  const expandedToolGroups = ref({})

  /**
   * 滚动位置变化：距底 48px 内视为跟随
   * @param {number} dist 距底部像素
   * @returns {void}
   */
  function onScrollState(dist) {
    stickToBottom.value = dist < 48
    showJumpBottom.value = !stickToBottom.value && (deps.isRunning() || deps.messageCount() > 4)
  }

  /**
   * 滚到底（未跟随底部时改为显示「回到底部」）
   * @returns {void}
   */
  function scrollBottom() {
    if (!stickToBottom.value) {
      showJumpBottom.value = true
      return
    }
    deps.scrollBottom()
    showJumpBottom.value = false
  }

  /** 用户主动回到底部 */
  function forceScrollBottom() {
    stickToBottom.value = true
    showJumpBottom.value = false
    scrollBottom()
  }

  /**
   * 设置跟随底部（收尾时要把「生成前是否跟随」还原）
   * @param {boolean} v 是否跟随
   * @returns {void}
   */
  function setFollowing(v) {
    stickToBottom.value = !!v
  }

  /** 清空所有折叠态（切会话时调，避免上一个会话的展开状态带过来） */
  function resetExpanded() {
    expandedTools.value = {}
    expandedReasons.value = {}
    expandedToolGroups.value = {}
  }

  /** @param {string} id @returns {boolean} */
  function isToolExpanded(id) {
    return !!expandedTools.value[id]
  }

  /** @param {string} id @returns {void} */
  function toggleToolExpand(id) {
    expandedTools.value = { ...expandedTools.value, [id]: !expandedTools.value[id] }
  }

  /** @param {string} id @returns {boolean} */
  function isReasonExpanded(id) {
    return !!expandedReasons.value[id]
  }

  /** @param {string} id @returns {void} */
  function toggleReasonExpand(id) {
    expandedReasons.value = { ...expandedReasons.value, [id]: !expandedReasons.value[id] }
  }

  /**
   * 展开时把该条的思考默认折叠
   * @param {string} id 消息 id
   * @returns {void}
   */
  function collapseReasonOf(id) {
    expandedReasons.value = { ...expandedReasons.value, [id]: false }
  }

  /** @param {string} id @returns {boolean} */
  function isToolGroupOpen(id) {
    return !!expandedToolGroups.value[id]
  }

  /** @param {string} id @returns {void} */
  function toggleToolGroup(id) {
    expandedToolGroups.value = { ...expandedToolGroups.value, [id]: !expandedToolGroups.value[id] }
  }

  /**
   * 复制文本并提示
   * @param {string} text 文本
   * @returns {Promise<void>}
   */
  async function copyText(text) {
    const v = String(text || '')
    if (!v) {
      ElMessage.warning('没有可复制的内容')
      return
    }
    try {
      await navigator.clipboard.writeText(v)
      ElMessage.success('已复制')
    } catch {
      ElMessage.error('复制失败')
    }
  }

  /**
   * 删除选中的会话（带二次确认）
   * @returns {Promise<void>}
   */
  async function removeSelected() {
    const ids = deps.selectedIds()
    if (!ids.length) return
    try {
      await ElMessageBox.confirm(`删除选中的 ${ids.length} 个对话？不可恢复。`, '确认删除', { type: 'warning' })
    } catch {
      return
    }
    const r = await deps.removeSessions()
    if (!r.deleted) return
    if (r.activeRemoved) deps.onActiveRemoved()
    ElMessage.success(`已删除 ${r.deleted} 个对话`)
  }

  /**
   * 输入框按键：⌘/Ctrl+Enter 或 Enter 发送；生成中改为入队
   * @param {KeyboardEvent} e 键盘事件
   * @param {{send: Function, enqueue: Function}} actions 发送 / 入队
   * @returns {void}
   */
  function onKeydown(e, actions) {
    // 中文等输入法选词确认时也会触发 Enter，此时不应发送
    if (e.isComposing || e.keyCode === 229) return
    const meta = e.metaKey || e.ctrlKey
    if (e.key === 'Enter' && meta) {
      e.preventDefault()
      if (deps.isRunning()) actions.enqueue()
      else actions.send()
      return
    }
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      if (deps.isRunning()) actions.enqueue()
      else actions.send()
    }
  }

  /**
   * 全局按键：Esc 停止、⌘F 搜会话
   * @param {KeyboardEvent} e 键盘事件
   * @returns {void}
   */
  function onGlobalKeydown(e) {
    if (e.isComposing || e.keyCode === 229) return
    if (!deps.isActive()) return
    const meta = e.metaKey || e.ctrlKey
    if (e.key === 'Escape' && deps.isRunning()) {
      e.preventDefault()
      deps.onStop()
      return
    }
    if (meta && (e.key === 'f' || e.key === 'F')) {
      e.preventDefault()
      sessCollapsed.value = false
      deps.onSearchFocus()
    }
  }

  return {
    sessCollapsed, showJumpBottom, stickToBottom,
    expandedTools, expandedReasons, expandedToolGroups,
    onScrollState, scrollBottom, forceScrollBottom, setFollowing, resetExpanded,
    isToolExpanded, toggleToolExpand, isReasonExpanded, toggleReasonExpand,
    collapseReasonOf, isToolGroupOpen, toggleToolGroup,
    copyText, removeSelected, onKeydown, onGlobalKeydown,
  }
}
