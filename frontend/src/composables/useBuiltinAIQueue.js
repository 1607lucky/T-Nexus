import { ref } from 'vue'

// 待发送队列的持久化与增删改序。
//
// 队列一直是「每个会话一份、落在 localStorage」，原先散在页面里十几个函数中，
// 和发送、流式状态机混在一起看不出边界。这里只处理「队列是什么」，
// 「什么时候发下一条」仍由页面决定（那需要知道是否在跑）。

const QUEUE_KEY = 't-nexus-builtin-ai-queue'

/**
 * 队列读写与编辑
 * @param {{ onPersist?: Function }} [opts] onPersist 用于失败时的提示
 * @returns {object} 队列状态与操作
 */
export function useBuiltinAIQueue(opts = {}) {
  const queueBySession = ref({})
  const editId = ref('')
  const editText = ref('')

  /** 从 localStorage 恢复；损坏数据按空队列处理，不让页面打不开 */
  function load() {
    try {
      const raw = localStorage.getItem(QUEUE_KEY)
      queueBySession.value = raw ? JSON.parse(raw) : {}
    } catch {
      queueBySession.value = {}
    }
  }

  /** 落盘（失败静默：队列是体验优化，不该阻断对话） */
  function persist() {
    try {
      localStorage.setItem(QUEUE_KEY, JSON.stringify(queueBySession.value || {}))
      opts.onPersist?.()
    } catch { /* ignore */ }
  }

  /**
   * 取某会话的队列
   * @param {string} sessionId 会话 id
   * @returns {Array<{id: string, text: string}>}
   */
  function queueOf(sessionId) {
    return queueBySession.value[sessionId] || []
  }

  /**
   * 覆盖某会话的队列并落盘
   * @param {string} sessionId 会话 id
   * @param {Array<object>} list 新队列
   * @returns {void}
   */
  function setQueue(sessionId, list) {
    queueBySession.value = { ...queueBySession.value, [sessionId]: list }
    persist()
  }

  /**
   * 追加一条
   * @param {string} sessionId 会话 id
   * @param {string} text 文案
   * @returns {{id: string, text: string}|null} 入队项；文案为空返回 null
   */
  function enqueue(sessionId, text) {
    const t = String(text || '').trim()
    if (!sessionId || !t) return null
    const item = { id: `q-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`, text: t }
    setQueue(sessionId, [...queueOf(sessionId), item])
    return item
  }

  /**
   * 移除一条
   * @param {string} sessionId 会话 id
   * @param {string} id 队列项 id
   * @returns {void}
   */
  function removeQueued(sessionId, id) {
    if (!sessionId) return
    setQueue(sessionId, queueOf(sessionId).filter((x) => x.id !== id))
  }

  /**
   * 清空某会话队列
   * @param {string} sessionId 会话 id
   * @returns {void}
   */
  function clearQueue(sessionId) {
    if (!sessionId) return
    setQueue(sessionId, [])
  }

  /**
   * 取出第一条并把它从队列移除（发送时用）
   * @param {string} sessionId 会话 id
   * @returns {{id: string, text: string}|null}
   */
  function takeFirst(sessionId) {
    const list = queueOf(sessionId)
    if (!list.length) return null
    const [first, ...rest] = list
    setQueue(sessionId, rest)
    return first
  }

  /**
   * 交换相邻位置
   * @param {string} sessionId 会话 id
   * @param {number} idx 当前位置
   * @param {number} delta 位移（-1 上移 / 1 下移）
   * @returns {void}
   */
  function moveQueue(sessionId, idx, delta) {
    if (!sessionId) return
    const list = [...queueOf(sessionId)]
    const j = idx + delta
    if (j < 0 || j >= list.length) return
    const tmp = list[idx]
    list[idx] = list[j]
    list[j] = tmp
    setQueue(sessionId, list)
  }

  /**
   * 进入行内编辑
   * @param {{id: string, text: string}} item 队列项
   * @returns {void}
   */
  function startEdit(item) {
    editId.value = item.id
    editText.value = item.text
  }

  /**
   * 提交行内编辑（失焦或回车都会走这里，重复调用安全）
   * @param {string} sessionId 会话 id
   * @param {string} id 队列项 id
   * @returns {void}
   */
  function commitEdit(sessionId, id) {
    if (editId.value !== id) return
    const text = editText.value.trim()
    editId.value = ''
    if (!text || !sessionId) return
    setQueue(sessionId, queueOf(sessionId).map((x) => (x.id === id ? { ...x, text } : x)))
  }

  return {
    queueBySession, editId, editText,
    load, persist, queueOf, setQueue, enqueue, removeQueued, clearQueue,
    takeFirst, moveQueue, startEdit, commitEdit,
  }
}
