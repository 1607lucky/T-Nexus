import { describe, expect, it } from 'vitest'
import {
  MCP_SETTINGS_DEFAULTS,
  avatarLetter,
  buildSettingsPayload,
  filterDeniedTools,
  filterTools,
  guidanceTip,
  kindLabel,
  needsGuidance,
  scopeLabel,
  snippetTabs,
} from './mcpCatalog'

describe('kindLabel / scopeLabel', () => {
  it('三种风险档', () => {
    expect(kindLabel('meta')).toBe('元工具')
    expect(kindLabel('readonly')).toBe('只读')
    expect(kindLabel('mutating')).toBe('改动')
  })
  it('未知或空风险档回落到改动', () => {
    expect(kindLabel('')).toBe('改动')
    expect(kindLabel(undefined)).toBe('改动')
  })
  it('作用域中文名', () => {
    expect(scopeLabel('server')).toBe('服务器')
    expect(scopeLabel('s3')).toBe('对象存储')
  })
  it('未知作用域原样显示，空值显示无', () => {
    expect(scopeLabel('custom')).toBe('custom')
    expect(scopeLabel('')).toBe('无')
  })
})

describe('avatarLetter', () => {
  it('取首字母大写', () => {
    expect(avatarLetter('cursor')).toBe('C')
    expect(avatarLetter('  claude code ')).toBe('C')
  })
  it('空值给问号', () => {
    expect(avatarLetter('')).toBe('?')
    expect(avatarLetter(null)).toBe('?')
  })
})

describe('needsGuidance', () => {
  it('已接入 + 文件模式 + 未写才提示', () => {
    expect(needsGuidance({ linked: true, guidanceMode: 'file', guidanceOk: false })).toBe(true)
  })
  it('规则已写不提示', () => {
    expect(needsGuidance({ linked: true, guidanceMode: 'file', guidanceOk: true })).toBe(false)
  })
  it('复制型客户端永不提示', () => {
    expect(needsGuidance({ linked: true, guidanceMode: 'copy', guidanceOk: false })).toBe(false)
  })
  it('未接入不提示', () => {
    expect(needsGuidance({ linked: false, guidanceMode: 'file', guidanceOk: false })).toBe(false)
  })
  it('空值不抛错', () => {
    expect(needsGuidance(null)).toBe(false)
  })
})

describe('guidanceTip', () => {
  it('复制型给粘贴提示', () => {
    expect(guidanceTip({ name: 'Cursor', guidanceMode: 'copy' })).toContain('复制规则到 Cursor')
  })
  it('未接入提示先接入', () => {
    expect(guidanceTip({ guidanceMode: 'file', linked: false })).toBe('接入后再写规则')
  })
  it('已写入带路径', () => {
    expect(guidanceTip({ guidanceMode: 'file', linked: true, guidanceOk: true, guidancePath: '/tmp/.cursor' })).toBe(
      '规则已写入：/tmp/.cursor',
    )
  })
  it('已写入但无路径时不带冒号', () => {
    expect(guidanceTip({ guidanceMode: 'file', linked: true, guidanceOk: true })).toBe('规则已写入')
  })
  it('待写提示红点含义', () => {
    expect(guidanceTip({ guidanceMode: 'file', linked: true, guidanceOk: false })).toContain('红点')
  })
  it('空值给空串', () => {
    expect(guidanceTip(null)).toBe('')
  })
})

describe('filterTools', () => {
  const tools = [
    { name: 'list_servers', title: '列服务器', description: '只读浏览', kind: 'meta' },
    { name: 'ssh_exec', title: '执行命令', description: '支持 sudo', kind: 'mutating' },
    { name: 'db_query', title: '查询', description: 'SELECT 只读', kind: 'readonly' },
  ]
  it('不传条件返回全部', () => {
    expect(filterTools(tools)).toHaveLength(3)
    expect(filterTools(null)).toEqual([])
  })
  it('按风险档过滤', () => {
    expect(filterTools(tools, { kind: 'readonly' }).map((t) => t.name)).toEqual(['db_query'])
  })
  it('关键字命中名称/标题/描述', () => {
    expect(filterTools(tools, { keyword: 'ssh' }).map((t) => t.name)).toEqual(['ssh_exec'])
    expect(filterTools(tools, { keyword: '列服务器' }).map((t) => t.name)).toEqual(['list_servers'])
    expect(filterTools(tools, { keyword: '只读' }).map((t) => t.name)).toEqual(['list_servers', 'db_query'])
  })
  it('关键字大小写不敏感且去空白', () => {
    expect(filterTools(tools, { keyword: '  SSH ' }).map((t) => t.name)).toEqual(['ssh_exec'])
  })
  it('风险档与关键字同时生效', () => {
    expect(filterTools(tools, { keyword: '只读', kind: 'readonly' }).map((t) => t.name)).toEqual(['db_query'])
  })
})

describe('filterDeniedTools', () => {
  const tools = [
    { name: 'ssh_exec', title: '执行命令' },
    { name: 'db_query', title: '查询 SQL' },
  ]
  it('空关键字返回全部', () => {
    expect(filterDeniedTools(tools, '')).toHaveLength(2)
  })
  it('命中名称或标题', () => {
    expect(filterDeniedTools(tools, 'EXEC').map((t) => t.name)).toEqual(['ssh_exec'])
    expect(filterDeniedTools(tools, 'sql').map((t) => t.name)).toEqual(['db_query'])
  })
  it('空列表不抛错', () => {
    expect(filterDeniedTools(null, 'x')).toEqual([])
  })
})

describe('buildSettingsPayload', () => {
  it('保留后端有、本页没编辑的字段', () => {
    const payload = buildSettingsPayload({ extra: 'keep', notifyBlocked: false }, {})
    expect(payload.extra).toBe('keep')
  })
  it('0 表示不限，不能被默认值覆盖', () => {
    const payload = buildSettingsPayload({}, { rateLimitPerMin: 0, dailyCallQuota: 0, approvalRememberMins: 0 })
    expect(payload.rateLimitPerMin).toBe(0)
    expect(payload.dailyCallQuota).toBe(0)
    expect(payload.approvalRememberMins).toBe(0)
  })
  it('必填数值给兜底', () => {
    const payload = buildSettingsPayload({}, { approvalTimeoutSecs: 0, pipelineMaxConcurrent: 0, redactionTTLDays: 0 })
    expect(payload.approvalTimeoutSecs).toBe(300)
    expect(payload.pipelineMaxConcurrent).toBe(1)
    expect(payload.redactionTTLDays).toBe(30)
  })
  it('非法数值回落', () => {
    const payload = buildSettingsPayload({}, { httpPort: 'abc', rateLimitPerMin: -5 })
    expect(payload.httpPort).toBe(MCP_SETTINGS_DEFAULTS.httpPort)
    expect(payload.rateLimitPerMin).toBe(0)
  })
  it('布尔字段强制布尔', () => {
    const payload = buildSettingsPayload({}, { enabled: 1, autoStart: 0, emergencyStop: 'yes' })
    expect(payload.enabled).toBe(true)
    expect(payload.autoStart).toBe(false)
    expect(payload.emergencyStop).toBe(true)
  })
  it('模式空值回落 normal', () => {
    expect(buildSettingsPayload({}, {}).aiMode).toBe('normal')
  })
  it('不传参数也能得到合法载荷', () => {
    const payload = buildSettingsPayload()
    expect(payload.httpPort).toBe(18766)
    expect(payload.aiMode).toBe('normal')
  })
})

describe('snippetTabs', () => {
  it('三个片段按固定顺序给页签', () => {
    const tabs = snippetTabs({ httpJson: '{}', claudeJson: '{}', stdioJson: '{}' })
    expect(tabs.map((t) => t.key)).toEqual(['httpJson', 'claudeJson', 'stdioJson'])
    expect(tabs[0].label).toContain('HTTP')
    expect(tabs[1].label).toBe('Claude Code')
  })
  it('缺片段时给空串，不出现 undefined', () => {
    const tabs = snippetTabs(null)
    expect(tabs.every((t) => t.code === '')).toBe(true)
  })
  it('每个页签都带说明', () => {
    expect(snippetTabs({}).every((t) => t.hint.length > 0)).toBe(true)
  })
})
