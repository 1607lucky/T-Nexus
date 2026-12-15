// 通用 MCP 接入的纯函数拼装：
// 覆盖「让助手代配提示词（默认保护令牌）」、图形表单字段，
// 以及多方言配置文件（mcpServers JSON / servers JSON / TOML）。

export const MANUAL_TOKEN_PLACEHOLDER = '<请先生成专属令牌>'
export const SAFE_TOKEN_PLACEHOLDER = '<TNEXUS_TOKEN>'

/**
 * 将明文令牌脱敏展示，避免屏幕共享或截屏时泄露完整凭据。
 * @param {string} token
 * @returns {string}
 */
export function maskToken(token) {
  const s = String(token || '').trim()
  if (!s) return MANUAL_TOKEN_PLACEHOLDER
  if (s.length <= 10) return '••••••••'
  return `${s.slice(0, 4)}••••••${s.slice(-4)}`
}

/**
 * 从 stdioJson 兜底提取 command，兼容旧结构或空 execPath。
 * @param {string} stdioJson
 * @returns {string}
 */
function extractCommandFromStdio(stdioJson) {
  if (!stdioJson) return ''
  try {
    const parsed = JSON.parse(stdioJson)
    const cmd = parsed?.mcpServers?.['t-nexus']?.command
    return typeof cmd === 'string' ? cmd.trim() : ''
  } catch {
    return ''
  }
}

/**
 * 从 httpUrl 兜底提取端口号。
 * @param {string} url
 * @returns {number}
 */
function extractPortFromUrl(url) {
  const m = String(url || '').match(/:(\d+)(?:\/|$)/)
  const n = m ? Number(m[1]) : 0
  return Number.isFinite(n) && n > 0 ? n : 18766
}

/**
 * 归一化后端返回的 snippets 与当前内存中的明文令牌。
 * @param {object} snippets 后端 GetMCPSnippets() 返回对象
 * @param {string} plainToken 当前签发的明文令牌（为空则使用占位符）
 * @param {{masked?: boolean}} [opts] masked=true 时把真实令牌转为掩码，用于界面安全预览
 * @returns {{httpUrl: string, httpPort: number, execPath: string, token: string, hasToken: boolean, authHeaderValue: string}}
 */
export function resolveManualSource(snippets, plainToken = '', opts = {}) {
  const s = snippets || {}
  const httpUrl = String(s.httpUrl || '').trim() || `http://127.0.0.1:${Number(s.httpPort) || 18766}/mcp`
  const httpPort = Number(s.httpPort) > 0 ? Number(s.httpPort) : extractPortFromUrl(httpUrl)
  const execPath = String(s.execPath || '').trim() || extractCommandFromStdio(s.stdioJson) || 't-nexus'
  const cleanToken = String(plainToken || '').trim()
  const hasToken = cleanToken.length > 0
  const token = hasToken ? (opts.masked ? maskToken(cleanToken) : cleanToken) : MANUAL_TOKEN_PLACEHOLDER
  return {
    httpUrl,
    httpPort,
    execPath,
    token,
    hasToken,
    authHeaderValue: `Bearer ${token}`,
  }
}

/**
 * 生成图形界面表单字段（适用于提供独立输入框的客户端，无需手改文件）。
 * 支持同时传入展示源（可脱敏）与复制源（含真实令牌），确保界面防肩窥且复制可用。
 * @param {ReturnType<typeof resolveManualSource>} displaySrc
 * @param {ReturnType<typeof resolveManualSource>} [copySrc]
 */
export function buildFormFieldGroups(displaySrc, copySrc = displaySrc) {
  return [
    {
      id: 'http',
      title: 'HTTP 模式（推荐）',
      hint: '优先使用：直接连本机运行中的服务，响应快且不重复拉起进程。',
      fields: [
        { key: 'url', label: '服务地址 (URL)', value: displaySrc.httpUrl, copyValue: copySrc.httpUrl },
        { key: 'headerName', label: '请求头名称', value: 'Authorization', copyValue: 'Authorization' },
        {
          key: 'headerValue',
          label: '请求头值',
          value: displaySrc.authHeaderValue,
          copyValue: copySrc.authHeaderValue,
          sensitive: true,
        },
      ],
    },
    {
      id: 'stdio',
      title: 'stdio 模式（本机命令行）',
      hint: '适用于仅支持本地命令启动、不支持自定义 HTTP 请求头的客户端。',
      fields: [
        { key: 'command', label: '启动命令 (Command)', value: displaySrc.execPath, copyValue: copySrc.execPath },
        { key: 'args', label: '启动参数 (Args)', value: '--mcp-stdio', copyValue: '--mcp-stdio' },
        {
          key: 'envToken',
          label: '环境变量 TNEXUS_TOKEN',
          value: displaySrc.token,
          copyValue: copySrc.token,
          sensitive: true,
        },
        {
          key: 'envPort',
          label: '环境变量 TNEXUS_RPC_PORT',
          value: String(displaySrc.httpPort),
          copyValue: String(copySrc.httpPort),
        },
      ],
    },
  ]
}

/**
 * 将字符串编码为 TOML 基础字符串（复用 JSON 字符串转义规则，安全处理反斜杠与引号）。
 * @param {string} v
 * @returns {string}
 */
function tomlString(v) {
  return JSON.stringify(String(v ?? ''))
}

/**
 * 生成多方言配置文件片段，覆盖绝大多数编辑器的配置结构。
 * @param {ReturnType<typeof resolveManualSource>} src
 * @returns {Array<{key: string, label: string, hint: string, code: string}>}
 */
export function buildUniversalConfigs(src) {
  const mcpServersHttp = JSON.stringify(
    {
      mcpServers: {
        't-nexus': {
          url: src.httpUrl,
          headers: {
            Authorization: src.authHeaderValue,
          },
        },
      },
    },
    null,
    2,
  )

  const mcpServersStdio = JSON.stringify(
    {
      mcpServers: {
        't-nexus': {
          command: src.execPath,
          args: ['--mcp-stdio'],
          env: {
            TNEXUS_TOKEN: src.token,
            TNEXUS_RPC_PORT: String(src.httpPort),
          },
        },
      },
    },
    null,
    2,
  )

  const serversHttp = JSON.stringify(
    {
      servers: {
        't-nexus': {
          type: 'http',
          url: src.httpUrl,
          headers: {
            Authorization: src.authHeaderValue,
          },
        },
      },
    },
    null,
    2,
  )

  const serversStdio = JSON.stringify(
    {
      servers: {
        't-nexus': {
          type: 'stdio',
          command: src.execPath,
          args: ['--mcp-stdio'],
          env: {
            TNEXUS_TOKEN: src.token,
            TNEXUS_RPC_PORT: String(src.httpPort),
          },
        },
      },
    },
    null,
    2,
  )

  const toml = [
    '# 方式一：HTTP（推荐，需保持本机 HTTP 服务开启）',
    '[mcp_servers.t-nexus]',
    `url = ${tomlString(src.httpUrl)}`,
    '',
    '[mcp_servers.t-nexus.http_headers]',
    `Authorization = ${tomlString(src.authHeaderValue)}`,
    '',
    '# 方式二：stdio（若客户端仅支持命令行启动，可改用下方配置并删除上方 HTTP 段）',
    '# [mcp_servers.t-nexus]',
    `# command = ${tomlString(src.execPath)}`,
    '# args = ["--mcp-stdio"]',
    '# [mcp_servers.t-nexus.env]',
    `# TNEXUS_TOKEN = ${tomlString(src.token)}`,
    `# TNEXUS_RPC_PORT = ${tomlString(String(src.httpPort))}`,
  ].join('\n')

  return [
    {
      key: 'mcpServersHttp',
      label: '标准 JSON (HTTP)',
      hint: '合并进目标客户端配置中的 mcpServers 节点（优先推荐，需保持上方 HTTP 服务开启）。',
      code: mcpServersHttp,
    },
    {
      key: 'mcpServersStdio',
      label: '标准 JSON (stdio)',
      hint: '合并进目标客户端配置中的 mcpServers 节点；仅当客户端不支持 HTTP 时使用。',
      code: mcpServersStdio,
    },
    {
      key: 'serversHttp',
      label: 'servers JSON (HTTP)',
      hint: '适用于顶层键为 servers 且要求声明 type 的编辑器配置（如项目级或用户级 mcp.json）。',
      code: serversHttp,
    },
    {
      key: 'serversStdio',
      label: 'servers JSON (stdio)',
      hint: '适用于顶层键为 servers 的命令行启动模式。',
      code: serversStdio,
    },
    {
      key: 'toml',
      label: 'TOML 配置',
      hint: '适用于采用 TOML 格式的命令行或终端客户端配置文件（按需保留 HTTP 或 stdio 之一）。',
      code: toml,
    },
  ]
}

/**
 * 生成「让目标编辑器助手自行配置」的提示词。
 * 默认带入 src.token（界面预览传入脱敏源、一键复制传入真实源），并在提示词中禁止助手回显明文；
 * 当 placeholderOnly=true 时改用 <TNEXUS_TOKEN> 占位符，完全不向对话发送明文令牌。
 * @param {ReturnType<typeof resolveManualSource>} src
 * @param {'http'|'stdio'} [transport]
 * @param {{placeholderOnly?: boolean}} [opts]
 * @returns {string}
 */
export function buildAISelfConfigPrompt(src, transport = 'http', opts = {}) {
  const placeholderOnly = !!opts.placeholderOnly
  const tokenVal = placeholderOnly ? SAFE_TOKEN_PLACEHOLDER : src.token
  const authVal = `Bearer ${tokenVal}`

  const tailLines = placeholderOnly
    ? [
        `安全要求：令牌处请保持占位符 ${SAFE_TOKEN_PLACEHOLDER}，不要向我索要真实令牌。`,
        '完成写入后，请告诉我修改的配置文件路径与占位符所在位置；待我自行替换令牌并重载后，再调用 nexus_ping 验证连通性。',
      ]
    : [
        '安全要求：请直接写入配置文件，严禁在对话回复、总结或日志中复述、打印令牌内容。',
        '完成写入后，请告诉我修改了哪个配置文件路径；如支持重载，请调用 nexus_ping 验证连通性。',
      ]

  if (transport === 'stdio') {
    const snippet = JSON.stringify(
      {
        mcpServers: {
          't-nexus': {
            command: src.execPath,
            args: ['--mcp-stdio'],
            env: {
              TNEXUS_TOKEN: tokenVal,
              TNEXUS_RPC_PORT: String(src.httpPort),
            },
          },
        },
      },
      null,
      2,
    )
    return [
      '请把名为 "t-nexus" 的 MCP 服务接入到当前工具的 MCP 配置中（保留其它已有配置，不要覆盖删除）。',
      '',
      '连接方式：stdio',
      `- command: ${src.execPath}`,
      '- args: ["--mcp-stdio"]',
      `- env.TNEXUS_TOKEN: ${tokenVal}`,
      `- env.TNEXUS_RPC_PORT: ${src.httpPort}`,
      '',
      '标准 JSON 参考（如当前工具使用 servers / TOML 等其它格式，请自动按当前工具规范转换字段）：',
      '```json',
      snippet,
      '```',
      '',
      ...tailLines,
    ].join('\n')
  }

  const snippet = JSON.stringify(
    {
      mcpServers: {
        't-nexus': {
          url: src.httpUrl,
          headers: {
            Authorization: authVal,
          },
        },
      },
    },
    null,
    2,
  )
  return [
    '请把名为 "t-nexus" 的 MCP 服务接入到当前工具的 MCP 配置中（保留其它已有配置，不要覆盖删除）。',
    '',
    '连接方式：Streamable HTTP',
    `- URL: ${src.httpUrl}`,
    `- Header: Authorization: ${authVal}`,
    '',
    '标准 JSON 参考（如当前工具使用 servers / TOML 等其它格式，请自动按当前工具规范转换字段）：',
    '```json',
    snippet,
    '```',
    '',
    ...tailLines,
  ].join('\n')
}
