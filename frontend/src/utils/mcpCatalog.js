// MCP 接入页的纯逻辑：客户端卡片文案、工具目录过滤、设置载荷拼装。
// 这些判断以前散在 SFC 的 computed 与事件处理里，和模板混读；
// 抽成无副作用函数后可单测，也方便四个页签各自只拿自己需要的那几个。

/** 工具风险档短标签 */
export function kindLabel(kind) {
  if (kind === 'meta') return '元工具'
  if (kind === 'readonly') return '只读'
  return '改动'
}

/** 工具作用域中文名 */
export function scopeLabel(scope) {
  const map = { none: '无', server: '服务器', database: '数据库', pipeline: '流水线', s3: '对象存储' }
  return map[scope] || scope || '无'
}

/**
 * 客户端卡片头像字母
 * @param {string} name 客户端名
 * @returns {string}
 */
export function avatarLetter(name) {
  const s = String(name || '?').trim()
  return (s[0] || '?').toUpperCase()
}

/**
 * 是否要在客户端卡片上标红点：只有「已接入 + 需落盘规则 + 规则未写/已过期」才提示。
 * 复制型客户端由用户自己粘贴，永远不提示。
 * @param {object} c 客户端
 * @returns {boolean}
 */
export function needsGuidance(c) {
  return !!(c && c.linked && c.guidanceMode === 'file' && !c.guidanceOk)
}

/**
 * 规则按钮的 tooltip 文案
 * @param {object} c 客户端
 * @returns {string}
 */
export function guidanceTip(c) {
  if (!c) return ''
  if (c.guidanceMode === 'copy') return `复制规则到 ${c.name}（User Rules / 项目 Rules）`
  if (!c.linked) return '接入后再写规则'
  if (c.guidanceOk) return `规则已写入${c.guidancePath ? '：' + c.guidancePath : ''}`
  return '写规则（红点=未写，或规则内容已过时）'
}

/**
 * 工具目录过滤：风险档 + 关键字（名称/标题/描述都搜）。
 * @param {Array<object>} tools 全量工具
 * @param {{keyword?: string, kind?: string}} filter 过滤条件
 * @returns {Array<object>}
 */
export function filterTools(tools, { keyword = '', kind = '' } = {}) {
  const kw = String(keyword || '').trim().toLowerCase()
  return (tools || []).filter((t) => {
    if (kind && t.kind !== kind) return false
    if (!kw) return true
    return `${t.name} ${t.title} ${t.description}`.toLowerCase().includes(kw)
  })
}

/**
 * 工具禁用的候选列表过滤（名称或标题命中即可）
 * @param {Array<object>} tools 全量工具
 * @param {string} keyword 关键字
 * @returns {Array<object>}
 */
export function filterDeniedTools(tools, keyword) {
  const kw = String(keyword || '').trim().toLowerCase()
  return (tools || []).filter((t) => {
    if (!kw) return true
    return String(t.name || '').toLowerCase().includes(kw) || String(t.title || '').toLowerCase().includes(kw)
  })
}

/** MCP 设置里由本页编辑的字段默认值。notify* 已无前端入口，仅原样往返。 */
export const MCP_SETTINGS_DEFAULTS = {
  enabled: false,
  autoStart: false,
  httpPort: 18766,
  aiMode: 'normal',
  emergencyStop: false,
  approvalTimeoutSecs: 300,
  rateLimitPerMin: 0,
  dailyCallQuota: 0,
  approvalRememberMins: 0,
  pipelineMaxConcurrent: 3,
  redactionTTLDays: 30,
  notifyBlocked: true,
  notifyPipelineFail: true,
}

/**
 * 拼装保存用的设置载荷：先展开后端现值（保住本页没有编辑器的字段），
 * 再覆盖本页字段并做数值兜底（后端用 0 表示不限，因此不能用 `||` 统一填默认）。
 * @param {object} current 后端返回的当前设置
 * @param {object} form 本页表单
 * @returns {object}
 */
export function buildSettingsPayload(current, form) {
  const f = form || {}
  const num = (v, fallback) => {
    const n = Number(v)
    return Number.isFinite(n) && n >= 0 ? n : fallback
  }
  return {
    ...(current || {}),
    enabled: !!f.enabled,
    autoStart: !!f.autoStart,
    httpPort: num(f.httpPort, MCP_SETTINGS_DEFAULTS.httpPort),
    aiMode: f.aiMode || 'normal',
    emergencyStop: !!f.emergencyStop,
    approvalTimeoutSecs: num(f.approvalTimeoutSecs, MCP_SETTINGS_DEFAULTS.approvalTimeoutSecs) || 300,
    rateLimitPerMin: num(f.rateLimitPerMin, 0),
    dailyCallQuota: num(f.dailyCallQuota, 0),
    approvalRememberMins: num(f.approvalRememberMins, 0),
    pipelineMaxConcurrent: num(f.pipelineMaxConcurrent, 1) || 1,
    redactionTTLDays: num(f.redactionTTLDays, 30) || 30,
    notifyBlocked: !!f.notifyBlocked,
    notifyPipelineFail: !!f.notifyPipelineFail,
  }
}

/**
 * 手动配置片段的页签定义。片段的键与文案放一起，模板不再重复写三份。
 * @param {{httpJson: string, claudeJson: string, stdioJson: string}} snippets 片段
 * @returns {Array<{key: string, label: string, hint: string}>}
 */
export function snippetTabs(snippets) {
  const s = snippets || {}
  return [
    {
      key: 'httpJson',
      label: 'Cursor / Qoder (HTTP)',
      hint: 'Qoder 全线产品：IDE 合并进 ~/.qoder/mcp.json，CLI/Agent 合并进 ~/.qoder/settings.json（国内版为 ~/.qoder-cn，一键接入会自动全部写入）',
      code: s.httpJson || '',
    },
    {
      key: 'claudeJson',
      label: 'Claude Code',
      hint: '合并进 ~/.claude.json 的 mcpServers',
      code: s.claudeJson || '',
    },
    {
      key: 'stdioJson',
      label: '通用 stdio',
      hint: '仅 Claude Code / Codex 等只支持 stdio 的客户端使用；不建议改成本机 HTTP 已覆盖的客户端',
      code: s.stdioJson || '',
    },
  ]
}
