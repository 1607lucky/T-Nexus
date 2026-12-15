import { describe, expect, it } from 'vitest'
import {
  MANUAL_TOKEN_PLACEHOLDER,
  SAFE_TOKEN_PLACEHOLDER,
  buildAISelfConfigPrompt,
  buildFormFieldGroups,
  buildUniversalConfigs,
  maskToken,
  resolveManualSource,
} from './mcpManualAccess'

describe('maskToken', () => {
  it('长令牌保留首尾各 4 位，中间打码', () => {
    expect(maskToken('tnx_1234567890abcd')).toBe('tnx_••••••abcd')
  })
  it('短令牌全部打码，空值回落占位符', () => {
    expect(maskToken('short')).toBe('••••••••')
    expect(maskToken('')).toBe(MANUAL_TOKEN_PLACEHOLDER)
  })
})

describe('resolveManualSource', () => {
  it('优先使用显式 execPath / httpPort 与真实令牌', () => {
    const src = resolveManualSource(
      {
        httpUrl: 'http://127.0.0.1:19999/mcp',
        httpPort: 19999,
        execPath: '/opt/T-Nexus/t-nexus',
      },
      '  tok_real_12345678  ',
    )
    expect(src.hasToken).toBe(true)
    expect(src.token).toBe('tok_real_12345678')
    expect(src.authHeaderValue).toBe('Bearer tok_real_12345678')
    expect(src.execPath).toBe('/opt/T-Nexus/t-nexus')
    expect(src.httpPort).toBe(19999)
  })

  it('masked=true 时仅掩码令牌，不暴露完整明文', () => {
    const src = resolveManualSource(
      { httpUrl: 'http://127.0.0.1:18766/mcp', httpPort: 18766, execPath: '/bin/t-nexus' },
      'tnx_secret_token_9999',
      { masked: true },
    )
    expect(src.hasToken).toBe(true)
    expect(src.token).toBe('tnx_••••••9999')
    expect(src.authHeaderValue).toBe('Bearer tnx_••••••9999')
    expect(src.token).not.toContain('secret')
  })

  it('无令牌时回落到占位符，并能从 stdioJson 与 httpUrl 兜底提取路径和端口', () => {
    const src = resolveManualSource({
      httpUrl: 'http://127.0.0.1:28766/mcp',
      stdioJson: JSON.stringify({
        mcpServers: {
          't-nexus': { command: 'C:\\Program Files\\T-Nexus\\T-Nexus.exe' },
        },
      }),
    })
    expect(src.hasToken).toBe(false)
    expect(src.token).toBe(MANUAL_TOKEN_PLACEHOLDER)
    expect(src.execPath).toBe('C:\\Program Files\\T-Nexus\\T-Nexus.exe')
    expect(src.httpPort).toBe(28766)
  })
})

describe('buildFormFieldGroups', () => {
  it('展示值脱敏但复制值保留真实令牌', () => {
    const snippets = { httpUrl: 'http://127.0.0.1:18766/mcp', httpPort: 18766, execPath: '/bin/t-nexus' }
    const displaySrc = resolveManualSource(snippets, 'tnx_super_secret_1234', { masked: true })
    const copySrc = resolveManualSource(snippets, 'tnx_super_secret_1234')
    const groups = buildFormFieldGroups(displaySrc, copySrc)
    expect(groups.map((g) => g.id)).toEqual(['http', 'stdio'])
    const httpHeader = groups[0].fields.find((f) => f.key === 'headerValue')
    expect(httpHeader.value).toBe('Bearer tnx_••••••1234')
    expect(httpHeader.copyValue).toBe('Bearer tnx_super_secret_1234')
    const envToken = groups[1].fields.find((f) => f.key === 'envToken')
    expect(envToken.value).toBe('tnx_••••••1234')
    expect(envToken.copyValue).toBe('tnx_super_secret_1234')
  })
})

describe('buildUniversalConfigs', () => {
  it('生成 5 种合法方言配置并安全转义反斜杠路径', () => {
    const src = resolveManualSource(
      {
        httpUrl: 'http://127.0.0.1:18766/mcp',
        httpPort: 18766,
        execPath: 'C:\\Tools\\T-Nexus\\t-nexus.exe',
      },
      'tok_xyz',
    )
    const list = buildUniversalConfigs(src)
    expect(list.map((x) => x.key)).toEqual([
      'mcpServersHttp',
      'mcpServersStdio',
      'serversHttp',
      'serversStdio',
      'toml',
    ])

    const byKey = Object.fromEntries(list.map((x) => [x.key, x]))

    const stdHttp = JSON.parse(byKey.mcpServersHttp.code)
    expect(stdHttp.mcpServers['t-nexus'].url).toBe('http://127.0.0.1:18766/mcp')
    expect(stdHttp.mcpServers['t-nexus'].headers.Authorization).toBe('Bearer tok_xyz')

    const stdStdio = JSON.parse(byKey.mcpServersStdio.code)
    expect(stdStdio.mcpServers['t-nexus'].command).toBe('C:\\Tools\\T-Nexus\\t-nexus.exe')
    expect(stdStdio.mcpServers['t-nexus'].env.TNEXUS_TOKEN).toBe('tok_xyz')

    const srvHttp = JSON.parse(byKey.serversHttp.code)
    expect(srvHttp.servers['t-nexus'].type).toBe('http')
    expect(srvHttp.servers['t-nexus'].headers.Authorization).toBe('Bearer tok_xyz')

    const srvStdio = JSON.parse(byKey.serversStdio.code)
    expect(srvStdio.servers['t-nexus'].type).toBe('stdio')
    expect(srvStdio.servers['t-nexus'].env.TNEXUS_RPC_PORT).toBe('18766')

    expect(byKey.toml.code).toContain('[mcp_servers.t-nexus]')
    expect(byKey.toml.code).toContain('Authorization = "Bearer tok_xyz"')
    expect(byKey.toml.code).toContain('C:\\\\Tools\\\\T-Nexus\\\\t-nexus.exe')
  })
})

describe('buildAISelfConfigPrompt', () => {
  const src = resolveManualSource(
    { httpUrl: 'http://127.0.0.1:18766/mcp', httpPort: 18766, execPath: '/usr/local/bin/t-nexus' },
    'tnx_real_secret_token',
  )

  it('默认带入令牌并严禁助手在回复中回显明文', () => {
    const httpPrompt = buildAISelfConfigPrompt(src, 'http')
    expect(httpPrompt).toContain('Streamable HTTP')
    expect(httpPrompt).toContain('Bearer tnx_real_secret_token')
    expect(httpPrompt).toContain('严禁在对话回复')
    expect(httpPrompt).toContain('nexus_ping')

    const stdioPrompt = buildAISelfConfigPrompt(src, 'stdio')
    expect(stdioPrompt).toContain('stdio')
    expect(stdioPrompt).toContain('tnx_real_secret_token')
    expect(stdioPrompt).toContain('nexus_ping')
  })

  it('开启 placeholderOnly 时不含真实明文，使用安全占位符并提醒不索要令牌', () => {
    const httpPrompt = buildAISelfConfigPrompt(src, 'http', { placeholderOnly: true })
    expect(httpPrompt).toContain(SAFE_TOKEN_PLACEHOLDER)
    expect(httpPrompt).not.toContain('tnx_real_secret_token')
    expect(httpPrompt).toContain('不要向我索要真实令牌')

    const stdioPrompt = buildAISelfConfigPrompt(src, 'stdio', { placeholderOnly: true })
    expect(stdioPrompt).toContain(SAFE_TOKEN_PLACEHOLDER)
    expect(stdioPrompt).not.toContain('tnx_real_secret_token')
  })
})
