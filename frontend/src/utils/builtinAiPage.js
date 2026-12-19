// 内置 AI 页面外壳的纯函数：所有「按状态决定显示什么」的判断都在这里。
//
// 这一页的状态来源太多（设置、会话、队列、一轮生成阶段、流式缓冲），
// 判断如果散在模板里，只能靠「跑一遍对话」验证。抽出来后：
// 配额是否耗尽、能否发送、是否显示「继续」都成了可单测的输入输出。

/** 上下文用量分母兜底：后端未给上限时按 200 条算（与设置页默认一致） */
export const DEFAULT_MAX_MESSAGES = 200

/**
 * 今日配额胶囊：未配置配额时不出胶囊
 * @param {{dailyChatQuota?: number, dailyChatUsed?: number}} settings 设置
 * @returns {string} 如「今日 3/50」，未配额给空串
 */
export function quotaLabel(settings) {
  const quota = Number(settings?.dailyChatQuota) || 0
  if (quota <= 0) return ''
  return `今日 ${Number(settings?.dailyChatUsed) || 0}/${quota}`
}

/**
 * 配额是否已耗尽
 * @param {{dailyChatQuota?: number, dailyChatUsed?: number}} settings 设置
 * @returns {boolean}
 */
export function isQuotaExhausted(settings) {
  const quota = Number(settings?.dailyChatQuota) || 0
  if (quota <= 0) return false
  return (Number(settings?.dailyChatUsed) || 0) >= quota
}

/**
 * 上下文用量文案：已用/上限
 * @param {{msgCount?: number}|null} session 当前会话
 * @param {number} messageCount 内存里的消息条数（会话未回填时兜底）
 * @param {{maxMessages?: number}} settings 设置
 * @returns {string} 如「12/200」
 */
export function contextUsageLabel(session, messageCount, settings) {
  const used = Number(session?.msgCount) || Number(messageCount) || 0
  const max = Number(settings?.maxMessages) || DEFAULT_MAX_MESSAGES
  return `${used}/${max}`
}

/**
 * 模型概况：模型名 · 工具口径（与连接状态无关）
 * @param {{model?: string, allowTools?: boolean, allowMutating?: boolean}} settings 设置
 * @returns {string} 如「gpt-x · 仅只读工具」
 */
export function modelSummary(settings) {
  const model = settings?.model || '未配置模型'
  let tools = '无工具'
  if (settings?.allowTools) tools = settings.allowMutating ? '工具含改动' : '仅只读工具'
  return `${model} · ${tools}`
}

/**
 * 连通状态胶囊：没有测连结果时不出胶囊
 * @param {{ok?: boolean, message?: string}|null} connState 测连结果
 * @returns {{ok: boolean, label: string, detail: string}|null}
 */
export function connChip(connState) {
  if (!connState) return null
  if (connState.ok) return { ok: true, label: '连通正常', detail: connState.message || '' }
  return { ok: false, label: '连通异常', detail: connState.message || '测连失败' }
}

/**
 * 能否直接发送：启用 + 有会话 + 有草稿 + 未在生成 + 未在派发队列
 * @param {{enabled?: boolean}} settings 设置
 * @param {string|null} activeId 当前会话
 * @param {string} draft 草稿
 * @param {boolean} running 是否生成中
 * @param {boolean} dispatching 是否在派发队列
 * @returns {boolean}
 */
export function canSend(settings, activeId, draft, running, dispatching) {
  return !!settings?.enabled && !!activeId && !!String(draft || '').trim() && !running && !dispatching
}

/**
 * 能否入队：不要求空闲（生成中也能排队），但不能正在派发队列项
 * @param {{enabled?: boolean}} settings 设置
 * @param {string|null} activeId 当前会话
 * @param {string} draft 草稿
 * @param {string|null} sendingQueueId 正在发送的队列项
 * @returns {boolean}
 */
export function canQueue(settings, activeId, draft, sendingQueueId) {
  return !!settings?.enabled && !!activeId && !!String(draft || '').trim() && !sendingQueueId
}

/**
 * 输入框占位提示：优先说明「现在能做什么」
 * @param {{enabled?: boolean}} settings 设置
 * @param {boolean} running 是否生成中
 * @returns {string}
 */
export function composerPlaceholder(settings, running) {
  if (!settings?.enabled) return '请先启用内置 AI'
  if (running) return '生成中也可输入，Enter 入队 · Esc 停止'
  return 'Enter 发送 · Shift+Enter 换行 · ⌘/Ctrl+Enter 也可 · ⌘/Ctrl+F 搜会话'
}

/**
 * 运行状态标签：工具阶段优先显示工具名
 * @param {{running: boolean, phase?: string, toolName?: string, streamingText?: string}} ctx 运行状态
 * @returns {string} 空串表示不在运行
 */
export function runStatusLabel({ running, phase = '', toolName = '', streamingText = '' }) {
  if (!running) return ''
  if (phase === 'tool' && toolName) return `正在调用工具 · ${toolName}`
  if (phase === 'streaming' || streamingText) return '正在生成回复'
  return '正在思考'
}

/**
 * 思考中的提示语：工具阶段直说工具，久等给安抚
 * @param {{phase?: string, toolName?: string, streamingReasoning?: string, elapsedSec?: number}} ctx 运行状态
 * @returns {string}
 */
export function thinkingHint({ phase = '', toolName = '', streamingReasoning = '', elapsedSec = 0 }) {
  if (phase === 'tool' && toolName) return `正在调用 ${toolName}`
  if (streamingReasoning) return '正在思考'
  if (Number(elapsedSec) >= 20) return '仍在处理，请稍候'
  return '正在思考'
}

/**
 * 是否显示「继续」条：暂停后没在跑，且最后一条是「已暂停」系统消息
 * @param {Array<{role?: string, content?: string}>} messages 消息
 * @param {boolean} running 是否生成中
 * @param {string} panel 当前面板（chat / settings）
 * @returns {boolean}
 */
export function showContinueBar(messages, running, panel) {
  if (running || panel !== 'chat') return false
  const list = Array.isArray(messages) ? messages : []
  if (!list.length) return false
  const last = list[list.length - 1]
  return last?.role === 'system' && String(last.content || '').startsWith('已暂停')
}

/**
 * 有效系统提示词：自定义优先，其次内置默认
 * @param {string} custom 设置面板里编辑中的自定义提示
 * @param {string} fallback 内置默认提示
 * @returns {string}
 */
export function effectiveSystemPrompt(custom, fallback) {
  const text = String(custom || '').trim()
  return text || fallback || '（内置默认提示）'
}

/**
 * 模型切换提示是否需要弹：同一次切页内不重复弹
 * @param {string} next 新模型名
 * @param {string} lastSeen 上次看到的模型名
 * @param {number} nowMs 当前时间戳
 * @param {number} lastToastAt 上次弹提示的时间戳
 * @param {string} panel 当前面板
 * @returns {{toast: boolean, remember: string}}
 */
export function modelSwitchNotice(next, lastSeen, nowMs, lastToastAt, panel) {
  if (!next) return { toast: false, remember: lastSeen }
  if (!lastSeen) return { toast: false, remember: next }
  const changed = next !== lastSeen
  const quiet = nowMs - Number(lastToastAt || 0) <= 800
  return { toast: changed && panel === 'chat' && !quiet, remember: next }
}

/**
 * 格式化 Token 数量（例如 1250 → "1.3k"）
 * @param {number} n Token 数
 * @returns {string}
 */
export function formatTokenCount(n) {
  const v = Number(n) || 0
  if (v <= 0) return ''
  if (v >= 1000000) return `${(v / 1000000).toFixed(1)}M`
  if (v >= 1000) return `${(v / 1000).toFixed(1)}k`
  return String(v)
}

/**
 * 将对话会话导出为干净的 Markdown 文本
 * @param {{title?: string, createdAt?: string, totalTokens?: number, messages?: Array<object>}} session 会话对象
 * @returns {string}
 */
export function exportSessionMarkdown(session) {
  if (!session) return ''
  const title = String(session.title || '未命名对话').trim()
  const lines = [`# ${title}`, '']
  const meta = []
  if (session.createdAt) meta.push(`创建时间：${session.createdAt}`)
  if (session.totalTokens > 0) meta.push(`Token 用量：${formatTokenCount(session.totalTokens)}`)
  if (meta.length) {
    lines.push(`> ${meta.join(' · ')}`, '')
  }
  const msgs = Array.isArray(session.messages) ? session.messages : []
  for (const m of msgs) {
    if (!m) continue
    if (m.role === 'user') {
      lines.push('## 用户', '', String(m.content || '').trim(), '')
    } else if (m.role === 'assistant') {
      lines.push('## 助手', '')
      if (m.reasoning) {
        lines.push('<details><summary>思考过程</summary>', '', String(m.reasoning).trim(), '', '</details>', '')
      }
      if (m.content) {
        lines.push(String(m.content).trim(), '')
      }
    } else if (m.role === 'tool') {
      const name = m.tool || 'tool'
      lines.push(`### 工具调用：\`${name}\``, '')
      if (m.toolArgs) {
        lines.push('```json', String(m.toolArgs).trim(), '```', '')
      }
      if (m.content) {
        lines.push('```text', String(m.content).trim(), '```', '')
      }
    }
  }
  return lines.join('\n').trim() + '\n'
}
