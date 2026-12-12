import { describe, expect, it } from 'vitest'
import {
  clipArgs,
  displayBlocksOf,
  findToolMsgIndex,
  isErrorMsg,
  isMarkdownRole,
  isPausedMsg,
  isToolPending,
  patchApprovalMsg,
  toolNeedsApproval,
  upsertToolMsg,
} from './builtinAiMessages'

const now = 1700000000000

describe('isToolPending', () => {
  it('content 为调用中或 pending 标记都算进行中', () => {
    expect(isToolPending({ content: '调用中' })).toBe(true)
    expect(isToolPending({ pending: true })).toBe(true)
    expect(isToolPending({ content: 'ok', pending: false })).toBe(false)
    expect(isToolPending(null)).toBe(false)
  })
})

describe('isErrorMsg / isPausedMsg', () => {
  it('只有 system 角色且文案前缀匹配才算', () => {
    expect(isErrorMsg({ role: 'system', content: '生成失败：超时' })).toBe(true)
    expect(isErrorMsg({ role: 'assistant', content: '生成失败：超时' })).toBe(false)
    expect(isPausedMsg({ role: 'system', content: '已暂停：工具轮次已用尽' })).toBe(true)
    expect(isPausedMsg({ role: 'system', content: '别的' })).toBe(false)
  })
})

describe('isMarkdownRole', () => {
  it('助手与系统消息走 Markdown，其余走纯文本', () => {
    expect(isMarkdownRole('assistant')).toBe(true)
    expect(isMarkdownRole('system')).toBe(true)
    expect(isMarkdownRole('user')).toBe(false)
    expect(isMarkdownRole('tool')).toBe(false)
  })
})

describe('toolNeedsApproval', () => {
  it('带审批号或文案含审批标记都要提示', () => {
    expect(toolNeedsApproval({ approvalId: 'ap-1' })).toBe(true)
    expect(toolNeedsApproval({ content: '[approval] 等待中' })).toBe(true)
    expect(toolNeedsApproval({ content: '需人工审批' })).toBe(true)
    expect(toolNeedsApproval({ content: '执行成功' })).toBe(false)
  })
})

describe('clipArgs', () => {
  it('压成单行并限长', () => {
    expect(clipArgs('  a\n\n  b  ')).toBe('a b')
    expect(clipArgs('')).toBe('')
    const long = 'x'.repeat(200)
    expect(clipArgs(long)).toHaveLength(97)
    expect(clipArgs(long).endsWith('…')).toBe(true)
  })
})

describe('displayBlocksOf', () => {
  it('连续两条以上工具折叠成一组', () => {
    const blocks = displayBlocksOf([
      { id: 'u1', role: 'user' },
      { id: 't1', role: 'tool' },
      { id: 't2', role: 'tool' },
      { id: 'a1', role: 'assistant' },
    ])
    expect(blocks.map((b) => b.type)).toEqual(['msg', 'tools', 'msg'])
    expect(blocks[1].items).toHaveLength(2)
    expect(blocks[1].id).toBe('tg-t1')
  })

  it('单条工具不折叠', () => {
    const blocks = displayBlocksOf([{ id: 't1', role: 'tool' }])
    expect(blocks).toEqual([{ type: 'msg', id: 't1', msg: { id: 't1', role: 'tool' } }])
  })

  it('空列表与未定义都安全', () => {
    expect(displayBlocksOf([])).toEqual([])
    expect(displayBlocksOf(undefined)).toEqual([])
  })
})

describe('findToolMsgIndex', () => {
  it('优先按 toolCallId 精确定位', () => {
    const msgs = [
      { id: 't1', role: 'tool', tool: 'ssh_exec', toolCallId: 'c1', pending: true },
      { id: 't2', role: 'tool', tool: 'ssh_exec', toolCallId: 'c2', pending: true },
    ]
    expect(findToolMsgIndex(msgs, { tool: 'ssh_exec', toolCallId: 'c2' })).toBe(1)
  })

  it('没有 toolCallId 时退化为同工具且仍在调用中', () => {
    const msgs = [
      { id: 't1', role: 'tool', tool: 'ssh_exec', content: 'ok', pending: false },
      { id: 't2', role: 'tool', tool: 'ssh_exec', content: '调用中', pending: true },
    ]
    expect(findToolMsgIndex(msgs, { tool: 'ssh_exec' })).toBe(1)
  })

  it('找不到返回 -1', () => {
    expect(findToolMsgIndex([], { tool: 'x' })).toBe(-1)
  })
})

describe('patchApprovalMsg', () => {
  it('只补审批号并标记进行中，正文不动', () => {
    const msgs = [{ id: 't1', role: 'tool', content: '调用中', pending: true }]
    const next = patchApprovalMsg(msgs, 0, { approvalId: 'ap-9' })
    expect(next[0]).toMatchObject({ content: '调用中', pending: true, approvalId: 'ap-9' })
    expect(msgs[0].approvalId).toBeUndefined()
  })

  it('下标无效时原样返回', () => {
    const msgs = [{ id: 't1' }]
    expect(patchApprovalMsg(msgs, -1, {})).toBe(msgs)
    expect(patchApprovalMsg(msgs, 5, {})).toBe(msgs)
  })
})

describe('upsertToolMsg', () => {
  it('发起时新建「调用中」行', () => {
    const next = upsertToolMsg([], { tool: 'ssh_exec', toolCallId: 'c1', toolArgs: '{"a":1}' }, { pending: true, now })
    expect(next).toHaveLength(1)
    expect(next[0]).toMatchObject({
      role: 'tool', tool: 'ssh_exec', toolCallId: 'c1', content: '调用中', pending: true,
    })
    expect(next[0].at).toBe(new Date(now).toISOString())
  })

  it('回结果时补到同一行，不新增', () => {
    const first = upsertToolMsg([], { tool: 'ssh_exec', toolCallId: 'c1' }, { pending: true, now })
    const second = upsertToolMsg(first, { tool: 'ssh_exec', toolCallId: 'c1', content: 'ok', messageId: 'm1' }, { pending: false, now })
    expect(second).toHaveLength(1)
    expect(second[0]).toMatchObject({ id: 'm1', content: 'ok', pending: false })
  })

  it('不改动传入的原数组', () => {
    const base = [{ id: 't1', role: 'tool', tool: 'x', content: '调用中', pending: true }]
    const copy = JSON.parse(JSON.stringify(base))
    upsertToolMsg(base, { tool: 'x', content: 'done' }, { pending: false, now })
    expect(base).toEqual(copy)
  })
})
