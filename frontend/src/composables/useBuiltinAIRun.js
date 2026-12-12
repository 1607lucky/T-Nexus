import { nextTick, ref } from 'vue'
import { ElMessage } from 'element-plus'
import * as App from '@/api/app'
import { friendlyError } from '../utils/errorMessage'
import {
  acceptEventGen,
  activeEffectsOf,
  isIgnorableEvent,
  livePatchOf,
  isTerminalEvent,
} from '../utils/builtinAiEvents'
import {
  findToolMsgIndex,
  patchApprovalMsg,
  upsertToolMsg,
} from '../utils/builtinAiMessages'

// 「一轮生成」的编排：运行态、计时、发起、停止、事件状态机、收尾。
//
// 这是原先 onAIEvent 那 187 行加上发送/队列/收尾后最大的一块，
// 拆出来后页面只剩布局；纯判断（世代、终态、效果）仍放在 utils 里可单测，
// 这里只负责把判断结果落成对会话、消息、流式缓冲的调用。

/**
 * 一轮生成的编排
 * @param {object} deps 依赖
 * @param {() => string} deps.activeId 取当前会话
 * @param {() => Array<object>} deps.messages 取当前消息列表
 * @param {(list: Array<object>) => void} deps.setMessages 换消息列表
 * @param {(id: string, patch: object) => void} deps.patchSession 改单条会话字段
 * @param {(id: string, on: boolean) => void} deps.markRunning 标记会话在跑
 * @param {() => Promise<void>} deps.refreshSessions 刷新列表
 * @param {(id: string) => Promise<object|null>} deps.fetchSession 取会话详情
 * @param {() => boolean} deps.isEnabled 内置 AI 是否启用
 * @param {object} deps.stream 流式缓冲 API（useBuiltinAIChatStream 的返回）
 * @param {object} deps.queue 待发队列 API（useBuiltinAIQueue 的返回）
 * @param {() => void} deps.scrollBottom 滚到底
 * @param {() => boolean} deps.isFollowing 当前是否跟随底部
 * @param {(follow: boolean) => void} deps.setFollowing 设置跟随底部
 * @param {() => void} deps.syncBubble 把缓冲刷到气泡
 * @param {(id: string, hasReasoning: boolean) => void} deps.onAssistantFlushed 落成助手消息后的回调
 * @param {() => void} deps.reloadSettings 重新拉设置（刷新配额）
 * @returns {object}
 */
export function useBuiltinAIRun(deps) {
  const running = ref(false)
  const runPhase = ref('') // thinking | streaming | reasoning | tool
  const activeToolName = ref('')
  const runElapsedSec = ref(0)
  const runGen = ref(0)
  const dispatching = ref(false)
  const sendingQueueId = ref('')
  /** 每个会话的实时状态：后台会话也要记，切回去才知道跑到哪一步 */
  const liveBySession = ref({})

  let awaitingFreshGen = false
  let runTimer = null
  let pumping = false

  /**
   * 秒数转中文时长
   * @param {number} sec 秒
   * @returns {string}
   */
  function formatElapsed(sec) {
    const n = Math.max(0, Number(sec) || 0)
    const m = Math.floor(n / 60)
    const s = n % 60
    if (m <= 0) return `${s} 秒`
    return `${m} 分 ${String(s).padStart(2, '0')} 秒`
  }

  /** 开表 */
  function startRunClock() {
    stopRunClock()
    runElapsedSec.value = 0
    runTimer = setInterval(() => { runElapsedSec.value += 1 }, 1000)
  }

  /** 停表 */
  function stopRunClock() {
    if (runTimer) {
      clearInterval(runTimer)
      runTimer = null
    }
  }

  /**
   * 切换运行态并管理计时器
   * @param {boolean} on 是否在跑
   * @param {{resume?: boolean}} [o] resume 为真时即使已在跑也重置计时
   * @returns {void}
   */
  function setRunning(on, { resume = false } = {}) {
    const next = !!on
    if (next === running.value && !(next && resume)) {
      if (!next) stopRunClock()
      return
    }
    running.value = next
    if (next) startRunClock()
    else stopRunClock()
  }

  /**
   * 更新会话实时状态；字段没变就不造新对象（流式期间高频调用）
   * @param {string} sessionId 会话 id
   * @param {object} patch 补丁
   * @returns {void}
   */
  function patchLive(sessionId, patch) {
    if (!sessionId) return
    const prev = liveBySession.value[sessionId] || {}
    let changed = false
    for (const key of Object.keys(patch)) {
      if (prev[key] !== patch[key]) {
        changed = true
        break
      }
    }
    if (!changed) return
    liveBySession.value = { ...liveBySession.value, [sessionId]: { ...prev, ...patch } }
  }

  /**
   * 清掉会话实时状态与流式缓冲
   * @param {string} sessionId 会话 id
   * @returns {void}
   */
  function clearLive(sessionId) {
    if (!sessionId) return
    deps.stream.reset(sessionId)
    if (!liveBySession.value[sessionId]) return
    const next = { ...liveBySession.value }
    delete next[sessionId]
    liveBySession.value = next
  }

  /**
   * 选中会话后按它是否仍在生成恢复界面状态
   * @param {object|null} s 会话详情；空值表示详情取不到，按未在生成处理
   * @returns {void}
   */
  function restoreForSession(s) {
    if (!s) {
      setRunning(false)
      runGen.value = 0
      return
    }
    const id = s.id || deps.activeId()
    const live = liveBySession.value[id]
    const stillRunning = !!(s?.running || live?.running)
    setRunning(stillRunning, { resume: true })
    if (stillRunning) {
      // 后台期间攒下的流式正文在这里一次性回填
      const pending = deps.stream.textOf(id)
      deps.stream.streamingText.value = pending.text
      deps.stream.streamingReasoning.value = pending.reasoning
      runPhase.value = live?.phase || 'thinking'
      activeToolName.value = live?.tool || ''
      if (live?.gen) runGen.value = live.gen
    } else {
      runGen.value = 0
    }
    deps.markRunning(id, stillRunning)
    const patch = {}
    if (typeof s?.msgCount === 'number') patch.msgCount = s.msgCount
    if (s?.truncated !== undefined) patch.truncated = s.truncated
    if (s?.lastError !== undefined) patch.lastError = s.lastError
    if (Object.keys(patch).length) deps.patchSession(id, patch)
  }

  /**
   * 发起一轮对话
   * @param {string} text 发送内容
   * @param {{interrupt?: boolean}} [o] interrupt 为真时打断当前生成
   * @returns {Promise<void>}
   */
  async function dispatchChat(text, { interrupt = false } = {}) {
    const sid = deps.activeId()
    if (!sid || !text) return
    dispatching.value = true
    deps.clearBubble()
    deps.stream.reset(sid)
    runGen.value = 0
    awaitingFreshGen = true
    setRunning(true)
    // 自己刚发出去，理应看到后续回复：把跟随底部重新拉回开启态
    deps.setFollowing(true)
    deps.setMessages([...deps.messages(), {
      id: `local-${Date.now()}`,
      role: 'user',
      content: text,
      at: new Date().toISOString(),
    }])
    deps.markRunning(sid, true)
    await nextTick()
    deps.scrollBottom()
    try {
      if (interrupt) await App.StartBuiltinAIChatNow(sid, text)
      else await App.StartBuiltinAIChat(sid, text)
    } catch (e) {
      awaitingFreshGen = false
      setRunning(false)
      deps.markRunning(sid, false)
      ElMessage.error(friendlyError(e, '发送失败'))
    } finally {
      dispatching.value = false
    }
  }

  /**
   * 本轮结束自动发下一条排队消息
   * @returns {Promise<void>}
   */
  async function pumpQueue() {
    if (pumping || running.value || dispatching.value || sendingQueueId.value) return
    const sid = deps.activeId()
    if (!sid || !deps.isEnabled()) return
    if (!deps.queue.queueOf(sid).length) return
    pumping = true
    try {
      const next = deps.queue.takeFirst(sid)
      if (next) await dispatchChat(next.text, { interrupt: false })
    } finally {
      pumping = false
    }
  }

  /**
   * 队列全部马上发（生成中则打断当前轮）
   * @returns {Promise<void>}
   */
  async function sendAllQueuedNow() {
    const sid = deps.activeId()
    if (!sid || !deps.isEnabled() || !deps.queue.queueOf(sid).length) return
    if (running.value) {
      const first = deps.queue.takeFirst(sid)
      if (!first) return
      sendingQueueId.value = first.id
      try {
        await dispatchChat(first.text, { interrupt: true })
      } finally {
        sendingQueueId.value = ''
      }
      return
    }
    await pumpQueue()
  }

  /**
   * 马上发某一条排队消息
   * @param {string} queueId 队列项 id
   * @returns {Promise<void>}
   */
  async function sendQueuedNow(queueId) {
    const sid = deps.activeId()
    if (!sid || !deps.isEnabled() || sendingQueueId.value) return
    const item = deps.queue.queueOf(sid).find((x) => x.id === queueId)
    if (!item) return
    deps.queue.removeQueued(sid, queueId)
    sendingQueueId.value = queueId
    try {
      await dispatchChat(item.text, { interrupt: running.value })
    } finally {
      sendingQueueId.value = ''
    }
  }

  /** 停止当前生成 */
  async function stop() {
    const sid = deps.activeId()
    if (!sid) return
    try {
      await App.CancelBuiltinAIChat(sid)
    } catch (_) { /* 取消失败不影响本地收尾 */ }
    deps.clearBubble()
    deps.stream.reset(sid)
    setRunning(false)
    deps.markRunning(sid, false)
    const s = await deps.fetchSession(sid)
    if (s) deps.setMessages(s.messages || [])
    await nextTick()
    pumpQueue()
  }

  /**
   * 世代校验（状态在闭包里，判断在纯函数里）
   * @param {object} ev 事件
   * @returns {boolean} 是否接收
   */
  function gateGen(ev) {
    const r = acceptEventGen({ awaitingFresh: awaitingFreshGen, runGen: runGen.value }, ev)
    awaitingFreshGen = r.awaitingFresh
    runGen.value = r.runGen
    return r.accept
  }

  /**
   * 一轮结束后的收尾：先取回持久化消息再清气泡，避免回答凭空消失
   * @param {string} sessionId 会话 id
   * @param {object} ev 终态事件
   * @param {{lastError?: string}} [o]
   * @returns {void}
   */
  function settleRun(sessionId, ev, { lastError } = {}) {
    const applyError = (err) => {
      if (err === undefined) return
      deps.patchSession(sessionId, { lastError: err })
    }
    // 后台会话：正文后端已落盘，前端只把失败标记记到列表上，不碰当前视图
    if (sessionId !== deps.activeId()) {
      applyError(lastError)
      return
    }
    // 先记下是否在跟随底部：消息整体替换会突增 scrollHeight，
    // 由此触发的 scroll 事件会被误判成「用户上滚了」。
    const follow = deps.isFollowing()
    const settle = () => {
      if (sessionId !== deps.activeId()) return
      deps.clearBubble()
      nextTick(() => {
        deps.setFollowing(follow)
        deps.scrollBottom()
      })
    }
    const applySession = (s) => {
      if (!s) return false
      deps.setMessages(s.messages || [])
      const patch = {}
      if (typeof s.msgCount === 'number') patch.msgCount = s.msgCount
      if (s.truncated !== undefined) patch.truncated = s.truncated
      if (Object.keys(patch).length) deps.patchSession(s.id, patch)
      applyError(lastError === undefined ? undefined : (s.lastError || lastError))
      return true
    }
    // 详情拉取失败时用事件带回的正文补齐
    const appendFromEvent = () => {
      const text = String(ev?.content || '')
      if (!text) return
      if (ev?.messageId && deps.messages().some((m) => m.id === ev.messageId)) return
      deps.setMessages([...deps.messages(), {
        id: ev.messageId || `ai-${Date.now()}`,
        role: 'assistant',
        content: text,
        reasoning: ev.reasoning || '',
        at: new Date().toISOString(),
      }])
    }
    App.GetBuiltinAISession(sessionId)
      .then((s) => { if (!applySession(s)) appendFromEvent() })
      .catch(appendFromEvent)
      .finally(settle)
  }

  /**
   * 一轮结束：清实时状态、刷新列表、必要时继续发队列
   * @param {string} sessionId 会话 id
   * @param {{pump?: boolean, keepStream?: boolean}} [o]
   * @returns {void}
   */
  function finishRun(sessionId, { pump = true, keepStream = false } = {}) {
    clearLive(sessionId)
    deps.markRunning(sessionId, false)
    const isActive = sessionId === deps.activeId()
    if (isActive) {
      awaitingFreshGen = false
      // 流式缓冲交给 settleRun 在持久化消息到位后再清，否则会有一段只剩自己那句话
      if (!keepStream) deps.clearBubble()
      setRunning(false)
    }
    deps.refreshSessions()
    // 只有当前会话结束才刷新配额：后台会话结束也拉一次会白白多一次整页重渲染
    if (isActive) deps.reloadSettings()
    nextTick(() => {
      if (isActive) {
        deps.scrollBottom()
        if (pump) pumpQueue()
      }
    })
  }

  /**
   * 把本轮已攒下的正文落成一条助手消息（工具切换时用）
   * @returns {void}
   */
  function flushAssistant() {
    const sid = deps.activeId()
    if (!sid) return
    const cur = deps.stream.textOf(sid)
    const text = cur.text
    const reasoning = cur.reasoning
    deps.stream.reset(sid)
    deps.clearBubble()
    if (!text && !reasoning) return
    const id = `as-${Date.now()}`
    deps.setMessages([...deps.messages(), {
      id, role: 'assistant', content: text, reasoning, at: new Date().toISOString(),
    }])
    if (reasoning) deps.onAssistantFlushed?.(id)
  }

  /**
   * 流式事件入口：把事件翻译成对会话、消息、缓冲的调用
   * @param {object} ev 事件
   * @returns {void}
   */
  function onAIEvent(ev) {
    if (isIgnorableEvent({ activeId: deps.activeId(), awaitingFresh: awaitingFreshGen }, ev)) return
    const isActive = ev.sessionId === deps.activeId()
    if (isActive && !gateGen(ev)) return

    deps.markRunning(ev.sessionId, !isTerminalEvent(ev.type))

    const livePatch = livePatchOf(ev, liveBySession.value[ev.sessionId])
    if (livePatch) patchLive(ev.sessionId, livePatch)

    const fx = activeEffectsOf(ev)
    if (fx.stream === 'reasoning') deps.stream.accumulate(ev.sessionId, 'reasoning', ev.reasoning || '')
    if (fx.stream === 'text') deps.stream.accumulate(ev.sessionId, 'text', ev.content || '')

    // 后台会话只更新列表上的运行点：正文由后端自己落盘，切回去再取。
    // 但终态事件必须照常收尾，否则列表上「生成中」的点会一直亮着。
    if (!isActive && !fx.settle) {
      if (ev.type === 'tool') deps.stream.reset(ev.sessionId)
      return
    }

    if (isActive) {
      if (fx.stream) {
        if (!running.value) setRunning(true)
        // 思考阶段若正文还是空的，阶段名保持 reasoning；一旦有正文就跟着正文走
        if (fx.stream === 'reasoning' && !deps.stream.streamingText.value) runPhase.value = 'reasoning'
        else runPhase.value = fx.phase
        activeToolName.value = fx.tool || ''
        deps.stream.scheduleFlush()
        return
      }
      if (fx.phase) {
        if (!running.value) setRunning(true)
        runPhase.value = fx.phase
        activeToolName.value = fx.tool || ''
      }
      if (ev.type === 'approval') {
        const idx = findToolMsgIndex(deps.messages(), ev)
        if (idx >= 0) deps.setMessages(patchApprovalMsg(deps.messages(), idx, ev))
        nextTick(() => deps.scrollBottom())
        return
      }
      if (ev.type === 'tool') {
        if (!running.value) setRunning(true)
        if (fx.toolPending) flushAssistant()
        deps.setMessages(upsertToolMsg(deps.messages(), ev, { pending: fx.toolPending }))
        nextTick(() => deps.scrollBottom())
        return
      }
      // 只有当前会话的失败/暂停才打断用户；后台会话留在列表上用错误点标记
      if (fx.notice) {
        if (fx.notice.level === 'error') ElMessage.error(fx.notice.text)
        else ElMessage.warning(fx.notice.text)
      }
    }

    if (fx.settle) settleRun(ev.sessionId, ev, fx.settle)
    finishRun(ev.sessionId, { pump: isActive && fx.pump, keepStream: true })
  }

  /**
   * 视图侧的流式气泡同步：把缓冲里的整段刷到界面并保持跟随
   * @returns {void}
   */
  function applyStreamBuffers() {
    const sid = deps.activeId()
    if (!sid) return
    const cur = deps.stream.textOf(sid)
    if (deps.stream.streamingText.value !== cur.text) deps.stream.streamingText.value = cur.text
    if (deps.stream.streamingReasoning.value !== cur.reasoning) deps.stream.streamingReasoning.value = cur.reasoning
    deps.scrollBottom()
  }

  /**
   * 会话被删或切换时复位运行态
   * @returns {void}
   */
  function resetRunState() {
    deps.clearBubble()
    setRunning(false)
    runGen.value = 0
    awaitingFreshGen = false
  }

  /**
   * 重发类操作的共同前奏：标记新世代、开跑
   * @returns {void}
   */
  function beginFreshRun() {
    deps.setFollowing(true)
    awaitingFreshGen = true
    runGen.value = 0
    setRunning(true)
  }

  return {
    running, runPhase, activeToolName, runElapsedSec, runGen, liveBySession,
    dispatching, sendingQueueId,
    formatElapsed, setRunning, stopRunClock, onAIEvent, restoreForSession,
    dispatchChat, pumpQueue, sendAllQueuedNow, sendQueuedNow, stop,
    applyStreamBuffers, resetRunState, beginFreshRun,
  }
}
