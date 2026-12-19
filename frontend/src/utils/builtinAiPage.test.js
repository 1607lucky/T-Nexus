import { describe, expect, it } from 'vitest'
import {
  DEFAULT_MAX_MESSAGES,
  canQueue,
  canSend,
  composerPlaceholder,
  connChip,
  contextUsageLabel,
  effectiveSystemPrompt,
  exportSessionMarkdown,
  formatTokenCount,
  isQuotaExhausted,
  modelSummary,
  modelSwitchNotice,
  quotaLabel,
  runStatusLabel,
  showContinueBar,
  thinkingHint,
} from './builtinAiPage'

describe('quotaLabel / isQuotaExhausted', () => {
  it('未配置配额不出胶囊', () => {
    expect(quotaLabel({})).toBe('')
    expect(quotaLabel({ dailyChatQuota: 0, dailyChatUsed: 5 })).toBe('')
  })

  it('有配额时给出已用/上限', () => {
    expect(quotaLabel({ dailyChatQuota: 50, dailyChatUsed: 3 })).toBe('今日 3/50')
    expect(quotaLabel({ dailyChatQuota: 50 })).toBe('今日 0/50')
  })

  it('用量达到上限即耗尽', () => {
    expect(isQuotaExhausted({ dailyChatQuota: 10, dailyChatUsed: 9 })).toBe(false)
    expect(isQuotaExhausted({ dailyChatQuota: 10, dailyChatUsed: 10 })).toBe(true)
    expect(isQuotaExhausted({ dailyChatQuota: 10, dailyChatUsed: 11 })).toBe(true)
  })

  it('无配额视为不限', () => {
    expect(isQuotaExhausted({ dailyChatUsed: 9999 })).toBe(false)
  })
})

describe('contextUsageLabel', () => {
  it('优先用会话已记录条数', () => {
    expect(contextUsageLabel({ msgCount: 12 }, 30, { maxMessages: 100 })).toBe('12/100')
  })

  it('会话未回填时用内存条数', () => {
    expect(contextUsageLabel({}, 7, { maxMessages: 50 })).toBe('7/50')
  })

  it('上限缺失按默认 200', () => {
    expect(contextUsageLabel(null, 1, {})).toBe(`1/${DEFAULT_MAX_MESSAGES}`)
  })

  it('全空按 0/200', () => {
    expect(contextUsageLabel(null, 0, undefined)).toBe('0/200')
  })
})

describe('modelSummary', () => {
  it('无模型时直说未配置', () => {
    expect(modelSummary({})).toBe('未配置模型 · 无工具')
  })

  it('三种工具口径', () => {
    expect(modelSummary({ model: 'm1' })).toBe('m1 · 无工具')
    expect(modelSummary({ model: 'm1', allowTools: true })).toBe('m1 · 仅只读工具')
    expect(modelSummary({ model: 'm1', allowTools: true, allowMutating: true })).toBe('m1 · 工具含改动')
  })

  it('不允许工具时忽略 allowMutating', () => {
    expect(modelSummary({ model: 'm1', allowTools: false, allowMutating: true })).toBe('m1 · 无工具')
  })
})

describe('connChip', () => {
  it('没测连结果不出胶囊', () => {
    expect(connChip(null)).toBeNull()
    expect(connChip(undefined)).toBeNull()
  })

  it('成功与失败两种文案', () => {
    expect(connChip({ ok: true, message: '200' })).toEqual({ ok: true, label: '连通正常', detail: '200' })
    expect(connChip({ ok: false })).toEqual({ ok: false, label: '连通异常', detail: '测连失败' })
  })

  it('失败带原因时透传原因', () => {
    expect(connChip({ ok: false, message: '401 未授权' }).detail).toBe('401 未授权')
  })
})

describe('canSend', () => {
  const on = { enabled: true }

  it('全部条件满足才可发', () => {
    expect(canSend(on, 's1', 'hi', false, false)).toBe(true)
  })

  it('任一条不满足都不可发', () => {
    expect(canSend({ enabled: false }, 's1', 'hi', false, false)).toBe(false)
    expect(canSend(on, '', 'hi', false, false)).toBe(false)
    expect(canSend(on, 's1', '   ', false, false)).toBe(false)
    expect(canSend(on, 's1', 'hi', true, false)).toBe(false)
    expect(canSend(on, 's1', 'hi', false, true)).toBe(false)
  })
})

describe('canQueue', () => {
  const on = { enabled: true }

  it('生成中也能入队', () => {
    expect(canQueue(on, 's1', 'hi', null)).toBe(true)
  })

  it('正在派发队列项时不可再入队', () => {
    expect(canQueue(on, 's1', 'hi', 'q1')).toBe(false)
  })

  it('未启用 / 无会话 / 空草稿都不可入队', () => {
    expect(canQueue({ enabled: false }, 's1', 'hi', null)).toBe(false)
    expect(canQueue(on, null, 'hi', null)).toBe(false)
    expect(canQueue(on, 's1', '', null)).toBe(false)
  })
})

describe('composerPlaceholder', () => {
  it('未启用先提示去启用', () => {
    expect(composerPlaceholder({ enabled: false }, false)).toBe('请先启用内置 AI')
  })

  it('生成中说明可入队、Esc 停', () => {
    expect(composerPlaceholder({ enabled: true }, true)).toContain('Enter 入队')
  })

  it('空闲时给出完整快捷键', () => {
    const text = composerPlaceholder({ enabled: true }, false)
    expect(text).toContain('Shift+Enter')
    expect(text).toContain('搜会话')
  })
})

describe('runStatusLabel', () => {
  it('不在运行时不显示', () => {
    expect(runStatusLabel({ running: false })).toBe('')
  })

  it('工具阶段显示工具名', () => {
    expect(runStatusLabel({ running: true, phase: 'tool', toolName: 'ssh_exec' })).toBe('正在调用工具 · ssh_exec')
  })

  it('工具阶段缺工具名时退回生成中', () => {
    expect(runStatusLabel({ running: true, phase: 'tool' })).toBe('正在思考')
  })

  it('流式返回或已有正文时显示生成回复', () => {
    expect(runStatusLabel({ running: true, phase: 'streaming' })).toBe('正在生成回复')
    expect(runStatusLabel({ running: true, streamingText: 'abc' })).toBe('正在生成回复')
  })

  it('其余阶段是思考中', () => {
    expect(runStatusLabel({ running: true, phase: 'thinking' })).toBe('正在思考')
  })
})

describe('thinkingHint', () => {
  it('工具阶段直说工具', () => {
    expect(thinkingHint({ phase: 'tool', toolName: 'db_query' })).toBe('正在调用 db_query')
  })

  it('有推理流时是思考中', () => {
    expect(thinkingHint({ streamingReasoning: 'hmm' })).toBe('正在思考')
  })

  it('超过 20 秒给安抚', () => {
    expect(thinkingHint({ elapsedSec: 20 })).toBe('仍在处理，请稍候')
    expect(thinkingHint({ elapsedSec: 19 })).toBe('正在思考')
  })
})

describe('showContinueBar', () => {
  it('最后一条是「已暂停」系统消息时显示', () => {
    expect(showContinueBar([{ role: 'user' }, { role: 'system', content: '已暂停：用户中断' }], false, 'chat')).toBe(true)
  })

  it('生成中不显示', () => {
    expect(showContinueBar([{ role: 'system', content: '已暂停' }], true, 'chat')).toBe(false)
  })

  it('不在对话面板不显示', () => {
    expect(showContinueBar([{ role: 'system', content: '已暂停' }], false, 'settings')).toBe(false)
  })

  it('空列表 / 最后一条不是暂停都不显示', () => {
    expect(showContinueBar([], false, 'chat')).toBe(false)
    expect(showContinueBar(null, false, 'chat')).toBe(false)
    expect(showContinueBar([{ role: 'assistant', content: 'ok' }], false, 'chat')).toBe(false)
    expect(showContinueBar([{ role: 'system', content: '其它系统消息' }], false, 'chat')).toBe(false)
  })
})

describe('effectiveSystemPrompt', () => {
  it('自定义优先', () => {
    expect(effectiveSystemPrompt(' 你是助手 ', '默认')).toBe('你是助手')
  })

  it('没有自定义时用内置默认', () => {
    expect(effectiveSystemPrompt('', '默认')).toBe('默认')
  })

  it('两者都空给占位说明', () => {
    expect(effectiveSystemPrompt('', '')).toBe('（内置默认提示）')
    expect(effectiveSystemPrompt(undefined, undefined)).toBe('（内置默认提示）')
  })
})

describe('modelSwitchNotice', () => {
  it('首次见到模型只记住、不弹', () => {
    expect(modelSwitchNotice('m1', '', 1000, 0, 'chat')).toEqual({ toast: false, remember: 'm1' })
  })

  it('换模型且在对话页且不密集时弹提示', () => {
    expect(modelSwitchNotice('m2', 'm1', 10000, 1000, 'chat')).toEqual({ toast: true, remember: 'm2' })
  })

  it('设置页不弹但仍记住', () => {
    expect(modelSwitchNotice('m2', 'm1', 10000, 1000, 'settings')).toEqual({ toast: false, remember: 'm2' })
  })

  it('800ms 内重复切换不弹，避免连续闪提示', () => {
    expect(modelSwitchNotice('m2', 'm1', 1700, 1000, 'chat').toast).toBe(false)
    expect(modelSwitchNotice('m2', 'm1', 1800, 1000, 'chat').toast).toBe(false)
    expect(modelSwitchNotice('m2', 'm1', 1801, 1000, 'chat').toast).toBe(true)
  })

  it('模型名为空时不改记忆', () => {
    expect(modelSwitchNotice('', 'm1', 10000, 0, 'chat')).toEqual({ toast: false, remember: 'm1' })
  })
})

describe('formatTokenCount & exportSessionMarkdown', () => {
  it('formats token counts cleanly', () => {
    expect(formatTokenCount(0)).toBe('')
    expect(formatTokenCount(420)).toBe('420')
    expect(formatTokenCount(1500)).toBe('1.5k')
    expect(formatTokenCount(1200000)).toBe('1.2M')
  })

  it('exports session messages into markdown', () => {
    const md = exportSessionMarkdown({
      title: '巡检记录',
      createdAt: '2026-12-18',
      totalTokens: 1200,
      messages: [
        { role: 'user', content: '查下磁盘' },
        { role: 'tool', tool: 'disk_usage', toolArgs: '{"server":"prod"}', content: '42% used' },
        { role: 'assistant', reasoning: '看下占用', content: '磁盘使用率 42%' },
      ],
    })
    expect(md).toContain('# 巡检记录')
    expect(md).toContain('Token 用量：1.2k')
    expect(md).toContain('### 工具调用：`disk_usage`')
    expect(md).toContain('磁盘使用率 42%')
  })
})
