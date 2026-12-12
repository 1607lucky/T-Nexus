import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import * as App from '@/api/app'
import { friendlyError } from '../utils/errorMessage'

// 消息级操作：编辑重发、重新生成、重试、继续。
//
// 这四个动作的流程几乎一样（标记新世代 → 调后端 → 重新取详情），差别只在调哪个接口、
// 失败文案，以及要不要按服务端状态重同步运行态。抽出来以后页面不必再各抄一遍，
// 「编辑中」的表单状态也归这里，不和会话、队列混在一个作用域。

/**
 * 消息级操作
 * @param {object} deps 依赖
 * @param {() => string} deps.activeId 当前会话
 * @param {(list: Array<object>) => void} deps.setMessages 换消息列表
 * @param {() => Promise<object|null>} deps.fetchSession 取会话详情
 * @param {() => void} deps.beginFreshRun 标记新一代生成开始
 * @param {(s: object) => void} deps.restoreForSession 按详情恢复运行态
 * @param {() => void} deps.setRunning 直接改运行态（失败时回退）
 * @returns {object}
 */
export function useBuiltinAIMessageActions(deps) {
  /** 正在编辑的消息 id，空串表示没有在编辑 */
  const editingId = ref('')
  const editDraft = ref('')
  /** 编辑提交进行中（按钮 loading） */
  const savingEdit = ref(false)

  /**
   * 进入编辑
   * @param {object} m 消息
   * @returns {void}
   */
  function startEdit(m) {
    editingId.value = m.id
    editDraft.value = m.content || ''
  }

  /** 退出编辑 */
  function cancelEdit() {
    editingId.value = ''
    editDraft.value = ''
  }

  /**
   * 重新拉取当前会话消息
   * @param {boolean} syncRunning 是否按服务端状态同步运行态
   * @returns {Promise<void>}
   */
  async function reloadActiveMessages(syncRunning) {
    const s = await deps.fetchSession(deps.activeId())
    if (!s) return
    deps.setMessages(s.messages || [])
    if (syncRunning) deps.restoreForSession(s)
  }

  /**
   * 保存编辑并重发
   * @param {object} m 消息
   * @returns {Promise<void>}
   */
  async function commitEdit(m) {
    const text = editDraft.value.trim()
    if (!text) {
      ElMessage.warning('请输入内容')
      return
    }
    savingEdit.value = true
    try {
      editingId.value = ''
      await App.EditAndResendBuiltinAIChat(deps.activeId(), m.id, text)
      deps.beginFreshRun()
      await reloadActiveMessages(true)
    } catch (e) {
      ElMessage.error(friendlyError(e, '编辑发送失败'))
    } finally {
      savingEdit.value = false
    }
  }

  /**
   * 重新生成某条回答
   * @param {object} m 消息
   * @returns {Promise<void>}
   */
  async function regenerate(m) {
    try {
      deps.beginFreshRun()
      await App.RegenerateBuiltinAIChat(deps.activeId(), m.id)
      await reloadActiveMessages(false)
    } catch (e) {
      deps.setRunning(false)
      ElMessage.error(friendlyError(e, '重新生成失败'))
    }
  }

  /** 重试最后一条（丢掉本轮） */
  async function retryLast() {
    try {
      deps.beginFreshRun()
      await App.RetryBuiltinAIChat(deps.activeId())
      await reloadActiveMessages(false)
    } catch (e) {
      deps.setRunning(false)
      ElMessage.error(friendlyError(e, '重试失败'))
    }
  }

  /**
   * 继续（保留已有工具结果）
   * @param {string} note 追加说明，可为空
   * @returns {Promise<void>}
   */
  async function continueChat(note) {
    try {
      deps.beginFreshRun()
      await App.ContinueBuiltinAIChat(deps.activeId(), String(note || '').trim())
      await reloadActiveMessages(false)
    } catch (e) {
      deps.setRunning(false)
      ElMessage.error(friendlyError(e, '继续失败'))
    }
  }

  return {
    editingId, editDraft, savingEdit,
    startEdit, cancelEdit, commitEdit, regenerate, retryLast, continueChat,
    reloadActiveMessages,
  }
}
