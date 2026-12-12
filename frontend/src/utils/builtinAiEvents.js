// 内置 AI 流式事件的纯决策层。
//
// 原先这些判断埋在 187 行的 onAIEvent 里：世代校验、终态识别、后台/前台分流、
// 以及「每个事件该改哪块状态」全靠 if/else 串联，顺序耦合且没有测试兜底。
// 现在只留「事件 → 决策」的纯函数，视图侧按决策执行副作用（写响应式、滚动、提示）。
// 这样加一个新事件类型只改这里，且能在 node 环境直接单测。

/** 终态事件：这些事件代表本轮结束，之后不会再推 delta */
export const TERMINAL_EVENT_TYPES = ['done', 'cancelled', 'error', 'paused']

/**
 * 事件是否代表本轮结束
 * @param {string} type 事件类型
 * @returns {boolean}
 */
export function isTerminalEvent(type) {
  return TERMINAL_EVENT_TYPES.includes(type)
}

/**
 * 世代校验：只接受「当前这一轮」的事件，防止上一轮的迟到事件窜进新回复。
 *
 * 刚发出请求时视图还不知道新世代号（awaitingFresh），此时：
 * - 无世代号的取消事件直接丢（那是上一轮的残留）；
 * - 无世代号的其它事件也丢（等后端给出世代号再认）。
 * @param {{awaitingFresh: boolean, runGen: number}} state 当前世代状态
 * @param {object} ev 事件
 * @returns {{accept: boolean, awaitingFresh: boolean, runGen: number}}
 */
export function acceptEventGen(state, ev) {
  const g = Number(ev?.gen || 0)
  if (state.awaitingFresh) {
    if (ev?.type === 'cancelled') return { accept: false, awaitingFresh: true, runGen: state.runGen }
    if (!g) return { accept: false, awaitingFresh: true, runGen: state.runGen }
    return { accept: true, awaitingFresh: false, runGen: g }
  }
  if (!g) return { accept: true, awaitingFresh: false, runGen: state.runGen }
  if (!state.runGen) return { accept: true, awaitingFresh: false, runGen: g }
  return { accept: g === state.runGen, awaitingFresh: false, runGen: state.runGen }
}

/**
 * 事件是否应当被整条忽略。
 * @param {{activeId: string, awaitingFresh: boolean}} ctx 视图上下文
 * @param {object} ev 事件
 * @returns {boolean}
 */
export function isIgnorableEvent(ctx, ev) {
  if (!ev?.sessionId) return true
  const isActive = ev.sessionId === ctx.activeId
  // 后台会话 + 我方刚发起新轮：上一轮的取消是迟到的，不该影响当前状态
  if (!isActive && ctx.awaitingFresh && ev.type === 'cancelled') return true
  return false
}

/**
 * 事件对「会话实时状态」的补丁（liveBySession 里那一份）。
 * 后台会话也要更新这里，切回去才知道它跑到哪一步了。
 * @param {object} ev 事件
 * @param {object} prev 该会话此前的 live 状态
 * @returns {object|null} null 表示不需要更新
 */
export function livePatchOf(ev, prev) {
  const live = prev || {}
  const gen = ev.gen || live.gen
  switch (ev.type) {
    case 'reasoning':
      return { running: true, gen, phase: 'reasoning', tool: '' }
    case 'delta':
      return { running: true, gen, phase: 'streaming', tool: '' }
    case 'approval':
      return { running: true, gen: ev.gen, phase: 'tool', tool: ev.tool || '' }
    case 'tool': {
      const pending = (ev.content || '') === '调用中'
      return { running: true, gen, phase: pending ? 'tool' : 'thinking', tool: pending ? (ev.tool || '') : '' }
    }
    default:
      return null
  }
}

/**
 * 事件在「当前会话视图」上的效果。
 * 只描述要做什么，不直接改状态，便于视图按需在 nextTick 里执行。
 * @param {object} ev 事件
 * @returns {{stream: string|null, phase: string|null, tool: string|null, toolPending: boolean|null,
 *   notice: {level: string, text: string}|null, settle: {lastError?: string}|null, pump: boolean}}
 */
export function activeEffectsOf(ev) {
  const none = { stream: null, phase: null, tool: null, toolPending: null, notice: null, settle: null, pump: false }
  switch (ev.type) {
    case 'reasoning':
      return { ...none, stream: 'reasoning', phase: 'reasoning', tool: '' }
    case 'delta':
      return { ...none, stream: 'text', phase: 'streaming', tool: '' }
    case 'approval':
      return { ...none, phase: 'tool', tool: ev.tool || '', toolPending: true }
    case 'tool': {
      const pending = (ev.content || '') === '调用中'
      return { ...none, phase: pending ? 'tool' : 'thinking', tool: pending ? (ev.tool || '') : '', toolPending: pending }
    }
    case 'done':
      return { ...none, settle: { lastError: '' }, pump: true }
    case 'cancelled':
      return { ...none, settle: {}, pump: true }
    case 'error':
      return {
        ...none,
        notice: { level: 'error', text: ev.error || '生成失败' },
        settle: { lastError: ev.error || '生成失败' },
        pump: true,
      }
    case 'paused':
      return {
        ...none,
        notice: { level: 'warning', text: ev.error || '工具轮次已用尽，可继续或重试' },
        settle: { lastError: ev.error || '工具轮次已用尽' },
        pump: false,
      }
    default:
      return none
  }
}

/**
 * 事件是否为「增量」（reasoning / delta），这类事件走节拍合并上屏
 * @param {string} type 事件类型
 * @returns {boolean}
 */
export function isIncrementalEvent(type) {
  return type === 'reasoning' || type === 'delta'
}
