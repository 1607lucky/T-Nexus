// 内置 AI 消息的纯函数层：判型、分块、局部更新。
//
// 这些逻辑原先都耦合在 BuiltinAIView 的模板与事件分支里，导致「展示规则」和
// 「流式状态机」互相牵连，既没法单测，也没法单独改。抽成无副作用的函数后，
// 视图只负责画，事件只负责编排。

/**
 * 工具调用是否仍在进行中
 * @param {object} m 消息
 * @returns {boolean}
 */
export function isToolPending(m) {
  return !!m && (m.content === '调用中' || m.pending === true)
}

/**
 * 是否是「生成失败」的系统消息
 * @param {object} m 消息
 * @returns {boolean}
 */
export function isErrorMsg(m) {
  return m?.role === 'system' && String(m.content || '').startsWith('生成失败')
}

/**
 * 是否是「已暂停」的系统消息（工具轮次用尽）
 * @param {object} m 消息
 * @returns {boolean}
 */
export function isPausedMsg(m) {
  return m?.role === 'system' && String(m.content || '').startsWith('已暂停')
}

/**
 * 该角色是否按 Markdown 渲染
 * @param {string} role 角色
 * @returns {boolean}
 */
export function isMarkdownRole(role) {
  return role === 'assistant' || role === 'system'
}

/**
 * 这条工具消息是否在等人工审批
 * @param {object} m 消息
 * @returns {boolean}
 */
export function toolNeedsApproval(m) {
  if (m?.approvalId) return true
  const t = String(m?.content || '')
  return t.includes('[approval]') || t.includes('需人工审批') || t.includes('等待审批') || t.includes('审批超时')
}

/**
 * 工具入参压成单行短摘要（悬停看全文）
 * @param {string} text 原始入参
 * @returns {string}
 */
export function clipArgs(text) {
  const t = String(text || '').replace(/\s+/g, ' ').trim()
  if (!t) return ''
  return t.length > 96 ? `${t.slice(0, 96)}…` : t
}

/**
 * 把消息流分组成「单条消息」与「连续工具调用组」。
 * 连续 2 条以上的工具消息折叠成一组，避免一轮里十几条工具把对话冲散。
 * @param {Array<object>} messages 消息列表
 * @returns {Array<{type: string, id: string, msg?: object, items?: Array<object>}>}
 */
export function displayBlocksOf(messages) {
  const out = []
  const msgs = messages || []
  let i = 0
  while (i < msgs.length) {
    if (msgs[i].role === 'tool') {
      const items = []
      while (i < msgs.length && msgs[i].role === 'tool') {
        items.push(msgs[i])
        i += 1
      }
      if (items.length >= 2) {
        out.push({ type: 'tools', id: `tg-${items[0].id}`, items })
      } else {
        out.push({ type: 'msg', id: items[0].id, msg: items[0] })
      }
    } else {
      out.push({ type: 'msg', id: msgs[i].id, msg: msgs[i] })
      i += 1
    }
  }
  return out
}

/**
 * 找到事件对应的工具消息下标。
 * 优先用 toolCallId 精确定位（同一工具可能被调用多次）；退化为「同工具且仍在调用中」。
 * @param {Array<object>} messages 消息列表
 * @param {object} ev 事件
 * @returns {number} 找不到返回 -1
 */
export function findToolMsgIndex(messages, ev) {
  const list = messages || []
  if (ev?.toolCallId) {
    const byCall = list.findIndex((m) => m.role === 'tool' && m.toolCallId === ev.toolCallId)
    if (byCall >= 0) return byCall
  }
  return list.findIndex((m) => m.role === 'tool' && m.tool === ev?.tool && isToolPending(m))
}

/**
 * 审批事件落到已有工具消息上：只补审批标识，不动正文
 * @param {Array<object>} messages 消息列表
 * @param {number} idx 目标下标
 * @param {object} ev 事件
 * @returns {Array<object>} 新数组；idx 无效时原样返回
 */
export function patchApprovalMsg(messages, idx, ev) {
  if (idx < 0 || idx >= (messages || []).length) return messages
  const next = [...messages]
  const cur = next[idx]
  next[idx] = {
    ...cur,
    approvalId: ev.approvalId || cur.approvalId,
    pending: true,
  }
  return next
}

/**
 * 工具事件（发起 / 回结果）落到消息列表。
 * 发起时把「已有行」改成调用中，没有再新建；回结果时同理会把行补全。
 * @param {Array<object>} messages 消息列表
 * @param {object} ev 事件
 * @param {{pending: boolean, now?: number}} opts pending 为真表示工具刚发起
 * @returns {Array<object>} 新数组
 */
export function upsertToolMsg(messages, ev, { pending, now = Date.now() }) {
  const list = messages || []
  const idx = findToolMsgIndex(list, ev)
  const statePatch = pending ? { content: '调用中', pending: true } : { content: ev.content || '', pending: false }
  if (idx >= 0) {
    const next = [...list]
    const cur = next[idx]
    next[idx] = {
      ...cur,
      id: ev.messageId || cur.id,
      toolCallId: ev.toolCallId || cur.toolCallId,
      toolArgs: ev.toolArgs || cur.toolArgs,
      approvalId: ev.approvalId || cur.approvalId,
      ...statePatch,
    }
    return next
  }
  const row = {
    id: ev.messageId || `tool-${now}`,
    role: 'tool',
    tool: ev.tool,
    toolCallId: ev.toolCallId,
    toolArgs: ev.toolArgs || '',
    approvalId: ev.approvalId || '',
    content: statePatch.content,
    pending: statePatch.pending,
    at: new Date(now).toISOString(),
  }
  return [...list, row]
}
