import { describe, expect, it } from 'vitest'
import {
  POLICY_OPTIONS,
  allowlistToText,
  batchErrorText,
  blankServerForm,
  isDuplicatePattern,
  mergePatterns,
  policyShort,
  proxyPayload,
  serverPayload,
  splitLines,
  textToAllowlist,
  validateProxyForm,
  validateServerForm,
} from './serverForm'

describe('policyShort', () => {
  it('已知策略给短标签', () => {
    expect(policyShort('disabled')).toBe('禁止')
    expect(policyShort('readonly')).toBe('只读')
    expect(policyShort('approval')).toBe('审批')
    expect(policyShort('allowlist')).toBe('白名单')
    expect(policyShort('trusted')).toBe('信任')
  })
  it('未知策略原样返回，空值回落禁止', () => {
    expect(policyShort('custom')).toBe('custom')
    expect(policyShort('')).toBe('禁止')
    expect(policyShort(undefined)).toBe('禁止')
  })
  it('预设项覆盖后端全部策略值', () => {
    const values = POLICY_OPTIONS.map((o) => o.value)
    expect(values).toEqual(['disabled', 'readonly', 'approval', 'allowlist', 'trusted'])
  })
})

describe('allowlist 文本互转', () => {
  it('数组转文本时丢弃空值', () => {
    expect(allowlistToText(['a', '', null, 'b'])).toBe('a\nb')
  })
  it('非数组给空串', () => {
    expect(allowlistToText(null)).toBe('')
    expect(allowlistToText('a')).toBe('')
  })
  it('文本转数组：去空白、去空行、兼容 CRLF', () => {
    expect(textToAllowlist(' a \r\n\r\n b \n')).toEqual(['a', 'b'])
  })
  it('空文本给空数组', () => {
    expect(textToAllowlist('')).toEqual([])
    expect(textToAllowlist(undefined)).toEqual([])
  })
  it('往返保持内容', () => {
    const list = ['sudo systemctl status nginx', 'cat /var/log/app.log']
    expect(textToAllowlist(allowlistToText(list))).toEqual(list)
  })
})

describe('splitLines', () => {
  it('按行切分并去空', () => {
    expect(splitLines('github.com\n\n registry.npmjs.org \n')).toEqual(['github.com', 'registry.npmjs.org'])
  })
  it('空值给空数组', () => {
    expect(splitLines()).toEqual([])
  })
})

describe('blankServerForm', () => {
  it('每次返回独立对象', () => {
    const a = blankServerForm()
    const b = blankServerForm()
    a.alias = 'x'
    expect(b.alias).toBe('')
  })
  it('默认值与后端语义一致', () => {
    const f = blankServerForm()
    expect(f.port).toBe(22)
    expect(f.aiPolicy).toBe('approval')
    expect(f.proxyMode).toBe('none')
    expect(f.proxyType).toBe('http')
    expect(f.proxyPort).toBe(7890)
  })
})

describe('proxyPayload', () => {
  it('非手动一律 none，类型回落 http', () => {
    expect(proxyPayload({ proxyMode: 'none', proxyType: 'weird' })).toEqual({
      mode: 'none',
      type: 'http',
      host: '',
      port: 0,
      user: '',
      password: '',
    })
  })
  it('手动代理带上端口数字与 socks 类型', () => {
    const p = proxyPayload({
      proxyMode: 'manual',
      proxyType: 'socks',
      proxyHost: '127.0.0.1',
      proxyPort: '1080',
      proxyUser: 'u',
      proxyPassword: 'p',
    })
    expect(p).toEqual({ mode: 'manual', type: 'socks', host: '127.0.0.1', port: 1080, user: 'u', password: 'p' })
  })
  it('非法端口归零', () => {
    expect(proxyPayload({ proxyMode: 'manual', proxyPort: 'abc' }).port).toBe(0)
  })
})

describe('serverPayload', () => {
  const base = { ...blankServerForm(), alias: ' web-1 ', host: ' 10.0.0.1 ', user: ' root ', port: 2222 }

  it('去首尾空白并按非编辑态不带 previousAlias', () => {
    const p = serverPayload(base)
    expect(p.alias).toBe('web-1')
    expect(p.host).toBe('10.0.0.1')
    expect(p.user).toBe('root')
    expect(p.port).toBe(2222)
    expect(p.previousAlias).toBe('')
  })
  it('编辑态带原别名，供后端改名', () => {
    const p = serverPayload(base, { editing: true, originalAlias: 'old' })
    expect(p.previousAlias).toBe('old')
  })
  it('非 allowlist 策略清空白名单，避免残留旧规则', () => {
    const p = serverPayload({ ...base, aiPolicy: 'trusted', aiAllowlistText: 'a\nb' })
    expect(p.aiAllowlist).toEqual([])
  })
  it('allowlist 策略把文本转数组', () => {
    const p = serverPayload({ ...base, aiPolicy: 'allowlist', aiAllowlistText: 'a\n\nb' })
    expect(p.aiAllowlist).toEqual(['a', 'b'])
  })
  it('密钥经 secretForSave 处理，掩码不会被当成新密码落盘', () => {
    const secretForSave = (v) => (v === '••••' ? '' : v)
    const p = serverPayload({ ...base, password: '••••', keyPassphrase: 'real', proxyPassword: '••••' }, { secretForSave })
    expect(p.password).toBe('')
    expect(p.keyPassphrase).toBe('real')
    expect(p.proxy.password).toBe('')
  })
  it('端口缺省回落 22', () => {
    expect(serverPayload({ ...base, port: 0 }).port).toBe(22)
  })
  it('空策略回落 approval', () => {
    expect(serverPayload({ ...base, aiPolicy: '' }).aiPolicy).toBe('approval')
  })
})

describe('validateServerForm', () => {
  it('别名/主机/用户缺一不可', () => {
    expect(validateServerForm({ ...blankServerForm(), host: 'h', user: 'u' })).toBe('请填写别名、主机与用户')
    expect(validateServerForm({ ...blankServerForm(), alias: 'a', user: 'u' })).toBe('请填写别名、主机与用户')
    expect(validateServerForm({ ...blankServerForm(), alias: 'a', host: 'h' })).toBe('请填写别名、主机与用户')
  })
  it('纯空白视为未填', () => {
    expect(validateServerForm({ ...blankServerForm(), alias: '  ', host: 'h', user: 'u' })).toBeTruthy()
  })
  it('全部填好且直连时通过', () => {
    expect(validateServerForm({ ...blankServerForm(), alias: 'a', host: 'h', user: 'u' })).toBe('')
  })
  it('手动代理缺主机/端口被拦', () => {
    const f = { ...blankServerForm(), alias: 'a', host: 'h', user: 'u', proxyMode: 'manual', proxyPort: 0 }
    expect(validateServerForm(f)).toBe('请填写代理主机与端口')
  })
})

describe('validateProxyForm', () => {
  it('非手动代理不校验', () => {
    expect(validateProxyForm({ proxyMode: 'none', proxyPort: 0 })).toBe('')
  })
  it('手动代理要求主机与端口', () => {
    expect(validateProxyForm({ proxyMode: 'manual', proxyHost: ' ', proxyPort: 1080 })).toBeTruthy()
    expect(validateProxyForm({ proxyMode: 'manual', proxyHost: 'h', proxyPort: 0 })).toBeTruthy()
    expect(validateProxyForm({ proxyMode: 'manual', proxyHost: 'h', proxyPort: 1080 })).toBe('')
  })
})

describe('mergePatterns', () => {
  it('新增并去重', () => {
    const { next, added } = mergePatterns(['a'], ['a', 'b', 'c'])
    expect(next).toEqual(['a', 'b', 'c'])
    expect(added).toBe(2)
  })
  it('全部已存在时新增 0', () => {
    expect(mergePatterns(['a', 'b'], ['b', 'a'])).toEqual({ next: ['a', 'b'], added: 0 })
  })
  it('不改动入参', () => {
    const existing = ['a']
    mergePatterns(existing, ['b'])
    expect(existing).toEqual(['a'])
  })
  it('空现有列表可直接填充', () => {
    expect(mergePatterns(null, ['a'])).toEqual({ next: ['a'], added: 1 })
  })
})

describe('batchErrorText', () => {
  it('全部通过返回空串', () => {
    expect(batchErrorText([{ ok: true }])).toBe('')
    expect(batchErrorText([])).toBe('')
  })
  it('列出失败条数与摘要', () => {
    const text = batchErrorText([
      { ok: true, pattern: 'a' },
      { ok: false, pattern: 'b', error: 'bad' },
    ])
    expect(text).toContain('有 1 条正则无效')
    expect(text).toContain('b → bad')
  })
  it('最多列 5 条', () => {
    const results = Array.from({ length: 8 }, (_, i) => ({ ok: false, pattern: `p${i}`, error: 'e' }))
    const text = batchErrorText(results)
    expect(text).toContain('有 8 条正则无效')
    expect(text.split('\n')).toHaveLength(6)
  })
  it('空正则用占位符', () => {
    expect(batchErrorText([{ ok: false, error: 'e' }])).toContain('(空)')
  })
})

describe('isDuplicatePattern', () => {
  it('与其它项相同即重复', () => {
    expect(isDuplicatePattern(['a', 'b'], 'a', 1)).toBe(true)
  })
  it('与自己相同不算重复', () => {
    expect(isDuplicatePattern(['a', 'b'], 'a', 0)).toBe(false)
  })
  it('空列表不重复', () => {
    expect(isDuplicatePattern(null, 'a', 0)).toBe(false)
  })
})
