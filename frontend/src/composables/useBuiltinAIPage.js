import { computed, nextTick, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { codeTextFromCopyButton } from '../utils/markdown'
import { displayBlocksOf } from '../utils/builtinAiMessages'
import {
  canQueue,
  canSend,
  composerPlaceholder,
  connChip,
  contextUsageLabel,
  effectiveSystemPrompt,
  isQuotaExhausted,
  modelSummary,
  modelSwitchNotice,
  quotaLabel,
  runStatusLabel,
  showContinueBar,
  thinkingHint,
} from '../utils/builtinAiPage'

/**
 * 内置 AI 页面的派生状态与输入动作。
 *
 * 页面模板只该「摆位置」，所以凡是「根据状态算出该显示什么」以及
 * 「按当前状态决定发送还是入队」的判断都收在这里；判断本身是
 * utils/builtinAiPage.js 里的纯函数，有单测。
 *
 * @param {object} deps 各 composable 的返回值
 * @param {object} deps.settings 设置状态
 * @param {object} deps.form 设置表单（自定义提示词）
 * @param {object} deps.connState 测连结果
 * @param {object} deps.stream 流式缓冲
 * @param {object} deps.run 一轮生成的返回值
 * @param {object} deps.sessions 会话的返回值
 * @param {object} deps.queue 队列的返回值
 * @param {object} deps.shell 页面外壳
 * @param {object} deps.actions 跨模块动作（新建会话、继续、重试等）
 * @returns {object} 派生值 + 输入处理
 */
export function useBuiltinAIPage({ settings, form, connState, stream, run, sessions, queue, shell, actions }) {
  const panel = ref('chat')
  const promptPreviewOpen = ref(false)
  const draft = ref('')
  const streamReasonOpen = ref(false)
  const lastModelSeen = ref('')
  const modelToastAt = ref(0)

  const { activeId, messages, activeSession } = sessions
  const { running, dispatching, sendingQueueId, runPhase, activeToolName, runElapsedSec, formatElapsed } = run

  // ---- 派生：头部与连接 ----
  const quota = computed(() => quotaLabel(settings))
  const quotaExhausted = computed(() => isQuotaExhausted(settings))
  const conn = computed(() => connChip(connState.value))
  const summary = computed(() => modelSummary(settings))
  const systemPrompt = computed(() => effectiveSystemPrompt(form.systemPrompt, settings.defaultSystemPrompt))
  const contextUsage = computed(() => contextUsageLabel(activeSession.value, messages.value.length, settings))

  // ---- 派生：运行态势 ----
  const elapsed = computed(() => formatElapsed(runElapsedSec.value))
  const runStatus = computed(() =>
    runStatusLabel({
      running: running.value,
      phase: runPhase.value,
      toolName: activeToolName.value,
      streamingText: stream.streamingText.value,
    }),
  )
  const hint = computed(() =>
    thinkingHint({
      phase: runPhase.value,
      toolName: activeToolName.value,
      streamingReasoning: stream.streamingReasoning.value,
      elapsedSec: runElapsedSec.value,
    }),
  )
  const showContinue = computed(() => showContinueBar(messages.value, running.value, panel.value))

  // ---- 派生：输入区可用性 ----
  const sendable = computed(() =>
    canSend(settings, activeId.value, draft.value, running.value, dispatching.value),
  )
  const queueable = computed(() => canQueue(settings, activeId.value, draft.value, sendingQueueId.value))
  const placeholder = computed(() => composerPlaceholder(settings, running.value))

  // ---- 派生：消息与队列 ----
  const blocks = computed(() => displayBlocksOf(messages.value))
  const activeQueue = computed(() => queue.queueOf(activeId.value))

  /** 清空气泡与思考展开态（不动会话缓冲） */
  function clearStream() {
    stream.clearBubble()
    streamReasonOpen.value = false
  }

  /** 草稿入队 */
  function enqueueDraft() {
    if (!queueable.value) return
    const text = draft.value.trim()
    if (!text) return
    draft.value = ''
    queue.enqueue(activeId.value, text)
    ElMessage.success('已加入队列，当前回复结束后自动发送')
  }

  /** 发送输入框内容（没有会话时先建一个） */
  async function send() {
    if (!sendable.value && !(settings.enabled && draft.value.trim() && !running.value)) return
    if (!activeId.value) await actions.newSession()
    const text = draft.value.trim()
    if (!text) return
    draft.value = ''
    await run.dispatchChat(text, { interrupt: false })
  }

  /** 继续：把输入框当补充说明一起送 */
  function onContinue() {
    const note = draft.value.trim()
    if (note) draft.value = ''
    actions.continueChat(note)
  }

  /**
   * 输入框按键：交给外壳按「是否在跑」分流发送 / 入队
   * @param {KeyboardEvent} e 键盘事件
   */
  function onComposerKeydown(e) {
    shell.onKeydown(e, { send, enqueue: enqueueDraft })
  }

  /**
   * 代码块复制按钮（消息区事件委托）
   * @param {HTMLElement} btn 按钮
   */
  function onCodeCopy(btn) {
    shell.copyText(codeTextFromCopyButton(btn))
  }

  /**
   * 点建议问句即发
   * @param {string} q 问句
   */
  function useSuggest(q) {
    draft.value = q
    nextTick(() => send())
  }

  /** 设置面板改一个字段（面板不直接改 props） */
  function patchForm(patch) {
    Object.assign(form, patch)
  }

  /**
   * 模型切换提示：首次见到只记住，之后切换且不密集时提示一次
   * @param {string} next 新模型名
   */
  function noticeModelSwitch(next) {
    const r = modelSwitchNotice(next, lastModelSeen.value, Date.now(), modelToastAt.value, panel.value)
    if (r.toast) {
      modelToastAt.value = Date.now()
      ElMessage.success(`已切换到 ${next}`)
    }
    lastModelSeen.value = r.remember
  }

  return {
    panel,
    promptPreviewOpen,
    draft,
    streamReasonOpen,
    quota,
    quotaExhausted,
    conn,
    summary,
    systemPrompt,
    contextUsage,
    elapsed,
    runStatus,
    hint,
    showContinue,
    sendable,
    queueable,
    placeholder,
    blocks,
    activeQueue,
    clearStream,
    enqueueDraft,
    send,
    onContinue,
    onComposerKeydown,
    onCodeCopy,
    useSuggest,
    patchForm,
    noticeModelSwitch,
  }
}
