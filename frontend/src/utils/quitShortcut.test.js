import { describe, expect, it } from 'vitest'
import { isQuitShortcut } from './quitShortcut'

describe('isQuitShortcut', () => {
  it('matches Ctrl+Q and Cmd+Q regardless of letter case', () => {
    expect(isQuitShortcut({ ctrlKey: true, key: 'q' })).toBe(true)
    expect(isQuitShortcut({ ctrlKey: true, key: 'Q' })).toBe(true)
    expect(isQuitShortcut({ metaKey: true, key: 'q' })).toBe(true)
    expect(isQuitShortcut({ metaKey: true, key: 'Q' })).toBe(true)
  })

  it('ignores plain key, IME composition, and extra modifiers', () => {
    expect(isQuitShortcut(null)).toBe(false)
    expect(isQuitShortcut({ key: 'q' })).toBe(false)
    expect(isQuitShortcut({ ctrlKey: true, key: 'k' })).toBe(false)
    expect(isQuitShortcut({ ctrlKey: true, shiftKey: true, key: 'Q' })).toBe(false)
    expect(isQuitShortcut({ ctrlKey: true, altKey: true, key: 'q' })).toBe(false)
    expect(isQuitShortcut({ ctrlKey: true, key: 'q', isComposing: true })).toBe(false)
    expect(isQuitShortcut({ ctrlKey: true, key: 'q', keyCode: 229 })).toBe(false)
  })
})
