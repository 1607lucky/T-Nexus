// 设置页的纯判断：把「后端状态 → 面板该显示什么 / 文案怎么写」从模板里抽出来。
// 这些判断（下载面板优先级、下载源合并、凭据库摘要、开机自启说明）与 Vue 无关，
// 单独可测，也避免同一套 if 链在模板与脚本里各写一遍。

/** 内置下载源。后端返回列表时以后端为准，这里只是兜底。 */
export const DEFAULT_DOWNLOAD_SOURCES = [
  { label: 'GitHub' },
  { label: 'ghfast.top' },
  { label: 'ghproxy.net' },
  { label: 'gitclone.com' },
  { label: 'githubproxy.cc' },
  { label: 'github.abskoop.workers.dev' },
]

/** 自定义代理填好后追加的下载源标签。 */
export const CUSTOM_SOURCE_LABEL = '自定义'

/** 字节转 MB 文本，保留一位小数；非法值按 0 处理。 */
export function formatMb(bytes) {
  const n = Number(bytes || 0)
  if (!Number.isFinite(n) || n <= 0) return '0.0'
  return (n / 1024 / 1024).toFixed(1)
}

/**
 * 下载进度文案。
 * @param {{stage?: string, received?: number, total?: number}} progress 下载进度快照
 * @returns {string} 形如「正在下载 1.2 / 30.5 MB」或「正在校验安装包…」
 */
export function progressText(progress) {
  const p = progress || {}
  if (p.stage === 'verify') return '正在校验安装包…'
  const total = Number(p.total || 0)
  const received = Number(p.received || 0)
  if (total > 0) return `正在下载 ${formatMb(received)} / ${formatMb(total)} MB`
  return `正在下载 ${formatMb(received)} MB`
}

/**
 * 「（2026/1/2 10:00:00 检查）」尾巴；无时间或非法时间返回空串。
 * @param {string|number|Date} checkedAt 最近一次检查时间
 * @returns {string}
 */
export function checkedAtText(checkedAt) {
  if (!checkedAt) return ''
  const d = new Date(checkedAt)
  if (Number.isNaN(d.getTime())) return ''
  return `（${d.toLocaleString()} 检查）`
}

/**
 * 安装包大小与发布日期，帮助判断这次升级值不值得立刻做。
 * @param {{size?: number, pubDate?: string}} asset 安装包元信息
 * @returns {string} 形如「12.3 MB · 2026/1/2」
 */
export function assetMetaText(asset) {
  const a = asset || {}
  const parts = []
  const size = Number(a.size || 0)
  if (size > 0) parts.push(`${formatMb(size)} MB`)
  if (a.pubDate) {
    const d = new Date(a.pubDate)
    parts.push(Number.isNaN(d.getTime()) ? String(a.pubDate) : d.toLocaleDateString())
  }
  return parts.join(' · ')
}

/**
 * 下载源列表：后端列表优先，自定义代理非空时补一个「自定义」。
 * @param {Array<{label?: string}>|null|undefined} remote 后端返回的下载源
 * @param {string|null|undefined} customProxyBase 自定义代理前缀
 * @returns {Array<{label: string}>}
 */
export function downloadSources(remote, customProxyBase) {
  const list = Array.isArray(remote) ? remote : []
  const base = list.length
    ? list.map((s) => ({ label: String(s?.label || '').trim() })).filter((s) => s.label)
    : DEFAULT_DOWNLOAD_SOURCES.map((s) => ({ ...s }))
  const custom = String(customProxyBase || '').trim()
  if (custom && !base.some((s) => s.label === CUSTOM_SOURCE_LABEL)) {
    base.push({ label: CUSTOM_SOURCE_LABEL })
  }
  return base
}

/**
 * 升级面板该显示哪一块。顺序即优先级，和界面上从上到下的判断一致。
 * @param {object} state 升级状态
 * @param {boolean} state.downloading 是否正在下载
 * @param {{stage?: string}|null} state.progress 下载进度
 * @param {object|null} state.result 检查结果
 * @param {string} state.error 检查错误
 * @returns {'downloading'|'ready'|'update'|'skipped'|'latest'|'error'|'idle'}
 */
export function updatePanel({ downloading, progress, result, error } = {}) {
  if (downloading) return 'downloading'
  if (progress?.stage === 'ready') return 'ready'
  if (result && result.hasUpdate && !result.skipped) return 'update'
  if (result && result.ok && result.skipped) return 'skipped'
  if (result && result.ok) return 'latest'
  if (error) return 'error'
  return 'idle'
}

/** 密钥存储后端标识转中性文案；未知标识显示占位，不暴露原始值。 */
export function keyringBackendLabel(backend) {
  const b = String(backend || '')
  if (b === 'keyring') return '系统钥匙串'
  if (b === 'file') return '本地加密文件'
  return '—'
}

/**
 * 凭据库一行摘要：解锁态 · 模式 · 密钥存储。
 * @param {{unlocked?: boolean, mode?: string, keyringBackend?: string}} vault 凭据库状态
 * @returns {string}
 */
export function vaultSummary(vault) {
  const v = vault || {}
  const state = v.unlocked ? '已解锁' : '已锁定'
  const mode = v.mode === 'master' ? '主密码模式' : '基础模式'
  return `${state} · ${mode} · 密钥存储：${keyringBackendLabel(v.keyringBackend)}`
}

/**
 * 开机自启说明。优先级：不支持 > 待系统批准 > 后端提示 > 已开启 > 未开启。
 * @param {{supported?: boolean, needsApproval?: boolean, hint?: string, enabled?: boolean}} autoStart 自启状态
 * @returns {string}
 */
export function autoStartDescription(autoStart) {
  const s = autoStart || {}
  if (!s.supported) return s.hint || '当前系统暂不支持开机自启。'
  if (s.needsApproval) return s.hint || '已提交给系统，需在「系统设置 → 通用 → 登录项与扩展」中允许。'
  if (s.hint) return s.hint
  if (s.enabled) {
    return '已登记为系统登录项，下次登录会自动打开 T-Nexus；在「系统设置 → 通用 → 登录项与扩展」里也能看到它。'
  }
  return '登录系统后自动打开 T-Nexus。定时调度依赖应用进程，开启后不会因为忘了打开应用而错过夜间任务；点关闭按钮最小化不影响后台运行。'
}

/**
 * 保存开机自启后的提示级别与文案。
 * @param {{accepted?: boolean, needsApproval?: boolean, enabled?: boolean}} state 保存后的自启状态
 * @param {boolean} value 用户刚设置的开关值
 * @returns {{type: 'success'|'warning', message: string}}
 */
export function autoStartSaveNotice(state, value) {
  const s = state || {}
  if (s.needsApproval) return { type: 'warning', message: '已提交给系统，请在「登录项与扩展」中允许后生效' }
  if (value && s.enabled) return { type: 'success', message: '已登记为系统登录项' }
  if (!value && !s.enabled) return { type: 'success', message: '已关闭开机自启' }
  return { type: 'warning', message: '系统还没有把这个应用标记为登录项，请稍后刷新再试' }
}
