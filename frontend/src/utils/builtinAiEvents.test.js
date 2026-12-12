import { describe, expect, it } from 'vitest'
import {
  acceptEventGen,
  activeEffectsOf,
  isIgnorableEvent,
  isIncrementalEvent,
  isTerminalEvent,
  livePatchOf,
} from './builtinAiEvents'

describe('isTerminalEvent', () => {
  it('识别四个终态', () => {
    for (const t of ['done', 'cancelled', 'error', 'paused']) {
      expect(isTerminalEvent(t)).toBe(true)
    }
  })

  it('进行中的事件不算终态', () => {
    for (const t of ['delta', 'reasoning', 'tool', 'approval']) {
      expect(isTerminalEvent(t)).toBe(false)
    }
  })
})

describe('isIncrementalEvent', () => {
  it('只有正文与思考是增量', () => {
    expect(isIncrementalEvent('delta')).toBe(true)
    expect(isIncrementalEvent('reasoning')).toBe(true)
    expect(isIncrementalEvent('tool')).toBe(false)
    expect(isIncrementalEvent('done')).toBe(false)
  })
})

describe('isIgnorableEvent', () => {
  const ctx = { activeId: 'a', awaitingFresh: false }

  it('无会话号直接忽略', () => {
    expect(isIgnorableEvent(ctx, {})).toBe(true)
    expect(isIgnorableEvent(ctx, null)).toBe(true)
  })

  it('前台会话的事件不忽略', () => {
    expect(isIgnorableEvent(ctx, { sessionId: 'a', type: 'delta' })).toBe(false)
  })

  it('后台会话的普通事件不忽略（要更新列表上的运行点）', () => {
    expect(isIgnorableEvent(ctx, { sessionId: 'b', type: 'delta' })).toBe(false)
  })

  it('刚发起新轮时，后台迟到的取消事件忽略', () => {
    const waiting = { activeId: 'a', awaitingFresh: true }
    expect(isIgnorableEvent(waiting, { sessionId: 'b', type: 'cancelled' })).toBe(true)
  })

  it('刚发起新轮时，后台的其它事件仍要处理', () => {
    const waiting = { activeId: 'a', awaitingFresh: true }
    expect(isIgnorableEvent(waiting, { sessionId: 'b', type: 'delta' })).toBe(false)
  })
})

describe('acceptEventGen', () => {
  it('等待新一轮时，无世代号的事件丢弃', () => {
    const r = acceptEventGen({ awaitingFresh: true, runGen: 0 }, { type: 'delta', gen: 0 })
    expect(r.accept).toBe(false)
    expect(r.awaitingFresh).toBe(true)
  })

  it('等待新一轮时，取消事件丢弃（上一轮残留）', () => {
    const r = acceptEventGen({ awaitingFresh: true, runGen: 3 }, { type: 'cancelled', gen: 3 })
    expect(r.accept).toBe(false)
  })

  it('等待新一轮时，拿到世代号即锁定', () => {
    const r = acceptEventGen({ awaitingFresh: true, runGen: 0 }, { type: 'delta', gen: 7 })
    expect(r).toEqual({ accept: true, awaitingFresh: false, runGen: 7 })
  })

  it('已锁定世代后，同世代放行、异世代丢弃', () => {
    const st = { awaitingFresh: false, runGen: 7 }
    expect(acceptEventGen(st, { type: 'delta', gen: 7 }).accept).toBe(true)
    expect(acceptEventGen(st, { type: 'delta', gen: 6 }).accept).toBe(false)
  })

  it('未锁定且事件无世代号时，放过并保持未锁定', () => {
    const r = acceptEventGen({ awaitingFresh: false, runGen: 0 }, { type: 'tool' })
    expect(r).toEqual({ accept: true, awaitingFresh: false, runGen: 0 })
  })

  it('未锁定时遇到带世代号的事件，先锁定再放行', () => {
    const r = acceptEventGen({ awaitingFresh: false, runGen: 0 }, { type: 'tool', gen: 4 })
    expect(r).toEqual({ accept: true, awaitingFresh: false, runGen: 4 })
  })
})

describe('livePatchOf', () => {
  it('正文增量标记为 streaming', () => {
    expect(livePatchOf({ type: 'delta', gen: 2 }, {})).toEqual({
      running: true, gen: 2, phase: 'streaming', tool: '',
    })
  })

  it('工具发起时记下工具名，回结果后回到 thinking', () => {
    const started = livePatchOf({ type: 'tool', content: '调用中', tool: 'ssh_exec', gen: 1 }, {})
    expect(started).toEqual({ running: true, gen: 1, phase: 'tool', tool: 'ssh_exec' })
    const finished = livePatchOf({ type: 'tool', content: 'ok', tool: 'ssh_exec', gen: 1 }, {})
    expect(finished).toEqual({ running: true, gen: 1, phase: 'thinking', tool: '' })
  })

  it('无世代号时沿用此前的世代', () => {
    expect(livePatchOf({ type: 'delta' }, { gen: 9 }).gen).toBe(9)
  })

  it('终态事件不改实时状态（交给 finishRun 清）', () => {
    expect(livePatchOf({ type: 'done', gen: 1 }, {})).toBeNull()
    expect(livePatchOf({ type: 'cancelled', gen: 1 }, {})).toBeNull()
  })
})

describe('activeEffectsOf', () => {
  it('增量事件指向对应缓冲与阶段', () => {
    expect(activeEffectsOf({ type: 'reasoning' })).toMatchObject({ stream: 'reasoning', phase: 'reasoning' })
    expect(activeEffectsOf({ type: 'delta' })).toMatchObject({ stream: 'text', phase: 'streaming' })
  })

  it('done 不提示，且要继续跑队列', () => {
    const fx = activeEffectsOf({ type: 'done' })
    expect(fx.notice).toBeNull()
    expect(fx.settle).toEqual({ lastError: '' })
    expect(fx.pump).toBe(true)
  })

  it('error 提示失败并落 lastError', () => {
    const fx = activeEffectsOf({ type: 'error', error: '上游 500' })
    expect(fx.notice).toEqual({ level: 'error', text: '上游 500' })
    expect(fx.settle).toEqual({ lastError: '上游 500' })
  })

  it('error 无错误文案时用默认中文提示', () => {
    expect(activeEffectsOf({ type: 'error' }).notice.text).toBe('生成失败')
  })

  it('paused 提示轮次用尽且不跑队列（避免死循环）', () => {
    const fx = activeEffectsOf({ type: 'paused' })
    expect(fx.notice.level).toBe('warning')
    expect(fx.settle).toEqual({ lastError: '工具轮次已用尽' })
    expect(fx.pump).toBe(false)
  })

  it('未知事件类型不产生任何效果', () => {
    const fx = activeEffectsOf({ type: 'whatever' })
    expect(fx).toMatchObject({ stream: null, phase: null, notice: null, settle: null, pump: false })
  })
})
