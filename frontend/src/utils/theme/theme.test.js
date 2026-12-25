import { describe, expect, it } from 'vitest'
import { mixHex, normalizeHex, parseHex, toHex } from './colorMix'
import {
  UI_FONTS,
  TERMINAL_FONTS,
  getTerminalFont,
  getUiFont,
  isSystemFontId,
  makeSystemTerminalFont,
  makeSystemUiFont,
  mergeTerminalFontOptions,
  mergeUiFontOptions,
  systemFontFamily,
  systemFontId,
} from './fonts'
import {
  buildAccentDesignTokens,
  buildAccentFromHex,
  collectUiAccentPredefineColors,
  getUiAccent,
  isCustomUiAccent,
  resolveAccentBg,
} from './accent'
import { UI_ACCENTS } from './accents'
import { TERMINAL_PRESETS } from './terminal'
import { getTerminalPreset, terminalThemeForPreset } from './terminalTheme'

describe('normalizeHex', () => {
  it('三位展开成六位并转小写', () => {
    expect(normalizeHex('#ABC')).toBe('#aabbcc')
    expect(normalizeHex('#0f766e')).toBe('#0f766e')
  })

  it('缺 # 自动补', () => {
    expect(normalizeHex('0F766E')).toBe('#0f766e')
  })

  it('空值给 #', () => {
    expect(normalizeHex('')).toBe('#')
    expect(normalizeHex(undefined)).toBe('#')
  })
})

describe('parseHex / toHex', () => {
  it('拆出通道', () => {
    expect(parseHex('#0f766e')).toEqual({ r: 15, g: 118, b: 110 })
  })

  it('拼回小写 hex', () => {
    expect(toHex({ r: 15, g: 118, b: 110 })).toBe('#0f766e')
  })

  it('越界通道被钳住而不是溢出', () => {
    expect(toHex({ r: -10, g: 300, b: 128 })).toBe('#00ff80')
  })
})

describe('mixHex', () => {
  it('t=0 取起点，t=1 取终点', () => {
    expect(mixHex('#000000', '#ffffff', 0)).toBe('#000000')
    expect(mixHex('#000000', '#ffffff', 1)).toBe('#ffffff')
  })

  it('中点取中灰', () => {
    expect(mixHex('#000000', '#ffffff', 0.5)).toBe('#808080')
  })

  it('比例可连续取值', () => {
    expect(mixHex('#0f766e', '#ffffff', 0.88)).toBe('#e2efee')
  })
})

describe('字体标识', () => {
  it('sys: 前缀往返', () => {
    expect(systemFontId('SF Pro')).toBe('sys:SF Pro')
    expect(isSystemFontId('sys:SF Pro')).toBe(true)
    expect(isSystemFontId('jetbrains')).toBe(false)
    expect(systemFontFamily('sys:SF Pro')).toBe('SF Pro')
  })

  it('非系统标识取族名给空串', () => {
    expect(systemFontFamily('consolas')).toBe('')
    expect(systemFontFamily('')).toBe('')
  })

  it('系统字体选项始终带兜底链', () => {
    expect(makeSystemUiFont('SF Pro').value.startsWith('"SF Pro", ')).toBe(true)
    expect(makeSystemTerminalFont('Menlo').value.startsWith('"Menlo", ')).toBe(true)
    expect(makeSystemUiFont('SF Pro').system).toBe(true)
  })

  it('族名里的引号被清掉，避免 font-family 被截断', () => {
    const f = makeSystemUiFont('Bad"Family')
    expect(f.value).toBe('"BadFamily", system-ui, -apple-system, "Segoe UI", Roboto, "PingFang SC", "Microsoft YaHei", sans-serif')
  })
})

describe('getUiFont / getTerminalFont', () => {
  it('内置 id 直接命中', () => {
    expect(getUiFont('noto').id).toBe('noto')
    expect(getTerminalFont('fira').id).toBe('fira')
  })

  it('系统标识还原成系统字体项', () => {
    expect(getUiFont('sys:SF Pro').label).toBe('SF Pro')
    expect(getTerminalFont('sys:Menlo').label).toBe('Menlo')
  })

  it('裸族名当系统字体处理（兼容旧数据）', () => {
    expect(getUiFont('SF Pro').label).toBe('SF Pro')
    expect(getTerminalFont('Menlo').label).toBe('Menlo')
  })

  it('空值回退到内置首项', () => {
    expect(getUiFont('')).toBe(UI_FONTS[0])
    expect(getTerminalFont(null)).toBe(TERMINAL_FONTS[0])
  })

  it('未知 id 也按系统字体兜底，而不是给空', () => {
    expect(getUiFont('some-unknown-font').label).toBe('some-unknown-font')
  })
})

describe('mergeUiFontOptions / mergeTerminalFontOptions', () => {
  it('内置在前，系统字体补在后', () => {
    const list = mergeUiFontOptions([{ family: 'SF Pro' }])
    expect(list).toHaveLength(UI_FONTS.length + 1)
    expect(list.at(-1).id).toBe('sys:SF Pro')
  })

  it('兼容大写 Family 字段', () => {
    expect(mergeUiFontOptions([{ Family: 'DengXian' }]).at(-1).label).toBe('DengXian')
  })

  it('同一族名只出现一次', () => {
    const list = mergeUiFontOptions([{ family: 'SF Pro' }, { family: 'SF Pro' }])
    expect(list.filter((f) => f.id === 'sys:SF Pro')).toHaveLength(1)
  })

  it('缺族名的项被跳过', () => {
    const list = mergeUiFontOptions([{ family: '' }, {}, null])
    expect(list).toHaveLength(UI_FONTS.length)
  })

  it('终端字体：等宽字体排在非等宽之前', () => {
    const list = mergeTerminalFontOptions([
      { family: 'Proportional Sans', mono: false },
      { family: 'Hack', mono: true },
    ])
    const tail = list.slice(TERMINAL_FONTS.length)
    expect(tail.map((f) => f.label)).toEqual(['Hack', 'Proportional Sans'])
  })

  it('终端字体：兼容大写 Mono 字段', () => {
    const list = mergeTerminalFontOptions([{ Family: 'Hack', Mono: true }])
    expect(list.at(-1).label).toBe('Hack')
  })
})

describe('isCustomUiAccent / buildAccentFromHex', () => {
  it('三位与六位 hex 都算自定义', () => {
    expect(isCustomUiAccent('#abc')).toBe(true)
    expect(isCustomUiAccent('#aabbcc')).toBe(true)
    expect(isCustomUiAccent('#abcd')).toBe(false)
    expect(isCustomUiAccent('teal')).toBe(false)
  })

  it('自定义色板 id 固定为 custom，浅色底由强调色提亮得到', () => {
    const p = buildAccentFromHex('#0f766e')
    expect(p.id).toBe('custom')
    expect(p.light.accent).toBe('#0f766e')
    expect(p.light.accentBg).toBe(mixHex('#0f766e', '#ffffff', 0.88))
  })

  it('深色强调色向白提亮，保证暗底可读', () => {
    const p = buildAccentFromHex('#0f766e')
    expect(p.dark.accent).toBe(mixHex('#0f766e', '#ffffff', 0.28))
  })
})

describe('getUiAccent / collectUiAccentPredefineColors', () => {
  it('内置 id 命中', () => {
    expect(getUiAccent('indigo').light.accent).toBe('#4f46e5')
  })

  it('自定义 hex 现算', () => {
    expect(getUiAccent('#123456').id).toBe('custom')
  })

  it('未知 id 回退首项', () => {
    expect(getUiAccent('nope')).toBe(UI_ACCENTS[0])
    expect(getUiAccent(undefined)).toBe(UI_ACCENTS[0])
  })

  it('预定义色数量与色板一致', () => {
    expect(collectUiAccentPredefineColors()).toHaveLength(UI_ACCENTS.length)
    expect(collectUiAccentPredefineColors()[0]).toBe(UI_ACCENTS[0].light.accent)
  })
})

describe('resolveAccentBg / buildAccentDesignTokens', () => {
  it('浅色直接用底色', () => {
    expect(resolveAccentBg('#0f766e', false, '#e6f7f5')).toBe('#e6f7f5')
  })

  it('深色用半透明主题色，不写死深紫', () => {
    expect(resolveAccentBg('#0f766e', true, '')).toBe('color-mix(in srgb, #0f766e 22%, transparent)')
  })

  it('令牌四件套齐全', () => {
    const t = buildAccentDesignTokens('#0f766e', false, '#e6f7f5')
    expect(t.accent).toBe('#0f766e')
    expect(t.accentSoft).toBe('#e6f7f5')
    expect(t.accentStrong).toBe(mixHex('#0f766e', '#000000', 0.15))
    expect(t.onAccent).toBe('#ffffff')
  })

  it('深色下高亮度强调色压暗 onAccent，中/深亮度强调色保持白字', () => {
    const bright = buildAccentDesignTokens('#2dd4bf', true, '')
    expect(bright.onAccent).toBe(mixHex('#2dd4bf', '#000000', 0.78))
    expect(bright.accentStrong).toBe(mixHex('#2dd4bf', '#ffffff', 0.18))

    const blue = buildAccentDesignTokens('#3574f0', true, '')
    expect(blue.onAccent).toBe('#ffffff')
  })

  it('空强调色回退默认海蓝', () => {
    expect(buildAccentDesignTokens('', false, '').accent).toBe('#3574f0')
  })
})

describe('终端预设', () => {
  it('按 id 命中', () => {
    expect(getTerminalPreset('nord').label).toBe('Nord')
  })

  it('未知 id 回退首项', () => {
    expect(getTerminalPreset('nope')).toBe(TERMINAL_PRESETS[0])
  })

  it('取 theme 与预设一致', () => {
    expect(terminalThemeForPreset('dracula')).toBe(getTerminalPreset('dracula').theme)
  })

  it('每个预设都有完整的 xterm 颜色字段', () => {
    const need = [
      'background', 'foreground', 'cursor', 'selectionBackground', 'selectionForeground',
      'black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white',
    ]
    TERMINAL_PRESETS.forEach((p) => {
      need.forEach((k) => expect(p.theme[k], `${p.id}.${k}`).toMatch(/^#[0-9a-fA-F]{6}$/))
    })
  })

  it('预设 id 不重复', () => {
    const ids = TERMINAL_PRESETS.map((p) => p.id)
    expect(new Set(ids).size).toBe(ids.length)
  })
})

describe('UI 色板数据完整性', () => {
  it('每个色板都有浅/深两套强调色', () => {
    UI_ACCENTS.forEach((a) => {
      expect(a.light.accent).toMatch(/^#[0-9a-fA-F]{6}$/)
      expect(a.dark.accent).toMatch(/^#[0-9a-fA-F]{6}$/)
    })
  })

  it('色板 id 不重复', () => {
    const ids = UI_ACCENTS.map((a) => a.id)
    expect(new Set(ids).size).toBe(ids.length)
  })

  it('字体 id 不重复', () => {
    const ids = [...UI_FONTS, ...TERMINAL_FONTS].map((f) => f.id)
    expect(new Set(ids).size).toBe(ids.length)
  })
})
