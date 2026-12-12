import { ref } from 'vue'

// 流式正文的缓冲与上屏节拍。
//
// 模型快时每秒能推几十上百条增量。如果每条都写响应式变量，整页（含历史消息的
// v-html）会每帧重渲染多次，表现就是「切会话卡住」。所以：
// - 正文原文只进非响应式的 Map（按会话隔离，后台会话也能留尾巴）；
// - 界面值按固定节拍合并读取；
// - 正文越长重解析越贵，节拍随之放宽。

/** 常规节拍：人眼已看不出停顿 */
const STREAM_FLUSH_MS = 90
/** 长正文节拍：半成品每拍都要重跑 marked + DOMPurify，正文越长越要拉开 */
const STREAM_FLUSH_MS_LONG = 220
/** 超过该长度视为长正文 */
const STREAM_LONG_TEXT = 12000

/**
 * 流式正文缓冲 + 节拍上屏
 * @param {{ currentText: () => string, onFlush: (buf: {text: string, reasoning: string}) => void }} hooks
 *   currentText 取当前会话正文长度（决定节拍）；onFlush 把合并后的整段交给视图
 * @returns {object}
 */
export function useBuiltinAIChatStream(hooks) {
  /** 每个会话尚未落盘的流式正文（纯文本，不进响应式） */
  const bySession = new Map()
  const streamingText = ref('')
  const streamingReasoning = ref('')
  let timer = 0

  /**
   * 累积增量
   * @param {string} sessionId 会话 id
   * @param {'text'|'reasoning'} kind 字段
   * @param {string} delta 增量
   * @returns {void}
   */
  function accumulate(sessionId, kind, delta) {
    if (!sessionId || !delta) return
    const cur = bySession.get(sessionId) || { text: '', reasoning: '' }
    cur[kind] = (cur[kind] || '') + delta
    bySession.set(sessionId, cur)
  }

  /**
   * 取会话缓冲
   * @param {string} sessionId 会话 id
   * @returns {{text: string, reasoning: string}}
   */
  function textOf(sessionId) {
    return bySession.get(sessionId) || { text: '', reasoning: '' }
  }

  /**
   * 丢弃会话缓冲（内容已写成消息时调用）
   * @param {string} sessionId 会话 id
   * @returns {void}
   */
  function reset(sessionId) {
    if (sessionId) bySession.delete(sessionId)
  }

  /**
   * 按节拍合并上屏；重复调用不会叠加定时器
   * @returns {void}
   */
  function scheduleFlush() {
    if (timer) return
    const len = hooks.currentText?.() ?? 0
    const wait = len > STREAM_LONG_TEXT ? STREAM_FLUSH_MS_LONG : STREAM_FLUSH_MS
    timer = setTimeout(() => {
      timer = 0
      hooks.onFlush?.({ text: streamingText.value, reasoning: streamingReasoning.value })
    }, wait)
  }

  /**
   * 清空界面上的流式气泡（不动会话缓冲）
   * @returns {void}
   */
  function clearBubble() {
    if (timer) {
      clearTimeout(timer)
      timer = 0
    }
    streamingText.value = ''
    streamingReasoning.value = ''
  }

  return { streamingText, streamingReasoning, accumulate, textOf, reset, scheduleFlush, clearBubble }
}
