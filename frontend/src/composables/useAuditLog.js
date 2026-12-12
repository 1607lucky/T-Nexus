import { computed, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import * as App from '@/api/app'
import { friendlyError } from '../utils/errorMessage'
import {
  atLiveTop,
  auditRowKey,
  auditStatsView,
  buildAuditFilter,
  emptyAuditStats,
  findAuditEntry,
  governanceBrief,
  governanceHeadline,
  prependAuditRow,
  storagePill,
  toggleExpandedRow,
  totalApprox,
} from '../utils/auditDigest'

/**
 * 审计统计：时间窗 + 聚合数据 + 图表模型。
 *
 * 统计和列表的失败互不影响：列表拉不到时统计照常显示，反之亦然，
 * 所以单独一个 composable，别把两套失败处理挤在一个 refresh 里。
 *
 * @returns {object} 统计状态与切换动作
 */
export function useAuditStats() {
  const statDays = ref(7)
  const stats = ref(emptyAuditStats())
  const view = computed(() => auditStatsView(stats.value))
  const headline = computed(() => governanceHeadline(stats.value?.days || statDays.value))
  const brief = computed(() => governanceBrief(stats.value))

  let timer = null

  /** 拉一次统计；失败保留旧数据，避免面板闪烁 */
  async function loadStats() {
    if (!App.GetMCPAuditStats) return
    try {
      stats.value = (await App.GetMCPAuditStats(statDays.value)) || stats.value
    } catch {
      /* 统计失败不清空旧数据 */
    }
  }

  /** 实时流写入频繁：合并 1.2s 内的多次刷新请求 */
  function scheduleRefresh() {
    clearTimeout(timer)
    timer = setTimeout(() => loadStats(), 1200)
  }

  /**
   * 切换时间窗并立即重拉
   * @param {number} days 天数，0 为全部
   */
  function setDays(days) {
    statDays.value = days
    loadStats()
  }

  /** 卸载时清掉待执行的刷新，防止切页后仍请求 */
  function dispose() {
    clearTimeout(timer)
    timer = null
  }

  return { statDays, stats, view, headline, brief, loadStats, scheduleRefresh, setDays, dispose }
}

/**
 * 审计列表：筛选、分页、展开预览、实时追加、导出与保留天数。
 *
 * 实时流（audit:appended）只在「首页且无筛选」时插表头；其余情况累计条数，
 * 让用户自己决定何时刷新——否则翻页时行会莫名跳动。
 *
 * @param {{stats?: ReturnType<typeof useAuditStats>}} deps 统计侧依赖（用于合并刷新）
 * @returns {object} 列表状态与动作
 */
export function useAuditLog({ stats } = {}) {
  const rows = ref([])
  const storage = ref({ entries: 0, bytes: 0 })
  const page = ref(1)
  const pageSize = ref(100)
  const filter = reactive({ keyword: '', decision: '', tool: '', server: '' })
  const expandedKeys = ref([])
  // 详情预览缓存：只在展开时按需加载，列表本身不请求
  const previews = reactive({})
  const liveCount = ref(0)
  const retentionDays = ref(90)
  const exporting = ref(false)
  const purging = ref(false)

  const storageLabel = computed(() => storagePill(storage.value))
  const total = computed(() => totalApprox(storage.value, rows.value.length))

  let offAudit = null

  /** 预取一行的还原预览（命中缓存直接返回） */
  async function ensurePreview(row) {
    const tool = String(row?.tool || '').trim()
    if (!tool) return
    const key = auditRowKey(row)
    const cached = previews[key]
    if (cached && (cached.loading || cached.preview || cached.error)) return
    previews[key] = { loading: true, preview: null, error: '' }
    try {
      const data = await App.PreviewAuditEntry(tool, String(row.server || ''), String(row.params || ''))
      previews[key] = { loading: false, preview: data || null, error: data ? '' : '该记录无法还原预览' }
    } catch (e) {
      previews[key] = { loading: false, preview: null, error: friendlyError(e, '预览加载失败') }
    }
  }

  /**
   * 推进来的新审计
   * @param {object} entry 审计条目
   */
  function onAppended(entry) {
    if (!entry) return
    if (!atLiveTop(filter, page.value)) {
      liveCount.value += 1
      stats?.scheduleRefresh?.()
      return
    }
    const next = prependAuditRow(rows.value, entry, pageSize.value)
    if (next === rows.value) return
    rows.value = next
    storage.value = { ...(storage.value || {}), entries: Number(storage.value?.entries || 0) + 1 }
    stats?.scheduleRefresh?.()
  }

  /** 拉列表、存储用量与保留天数 */
  async function load() {
    liveCount.value = 0
    stats?.loadStats?.()
    try {
      if (App.QueryMCPAuditFiltered) {
        rows.value = await App.QueryMCPAuditFiltered(buildAuditFilter(filter, page.value, pageSize.value))
      } else {
        rows.value = await App.QueryMCPAudit(pageSize.value)
      }
    } catch {
      rows.value = await App.QueryMCPAudit(pageSize.value)
    }
    try {
      storage.value = (await App.GetMCPAuditStorage()) || { entries: 0, bytes: 0 }
    } catch {
      storage.value = { entries: rows.value?.length || 0, bytes: 0 }
    }
    try {
      const s = await App.GetMCPSettings()
      retentionDays.value = s.auditRetentionDays ?? 90
    } catch {
      /* 设置读不到就沿用上次的保留天数 */
    }
  }

  /** 重查：回第一页并收起展开行 */
  function reload() {
    page.value = 1
    expandedKeys.value = []
    load()
  }

  /** 改每页条数：回到第一页，避免 offset 越界 */
  function onPageSize() {
    page.value = 1
    expandedKeys.value = []
    load()
  }

  /**
   * 点行展开/收起：事件来自详情区的交互不触发折叠
   * @param {object} row 审计行
   * @param {object} column 列
   * @param {Event} event 点击事件
   */
  function onRowClick(row, column, event) {
    if (event?.target?.closest?.('.audit-expand')) return
    const next = toggleExpandedRow(expandedKeys.value, row)
    expandedKeys.value = next
    if (next.length) ensurePreview(row)
  }

  /**
   * 展开状态由表格回传时同步缓存
   * @param {object} row 触发变化的行
   * @param {Array<object>} expandedRows 当前展开的行
   */
  function onExpandChange(row, expandedRows) {
    expandedKeys.value = (expandedRows || []).map((r) => auditRowKey(r)).filter(Boolean)
    ;(expandedRows || []).forEach((r) => ensurePreview(r))
  }

  /**
   * 复制文本到剪贴板
   * @param {string} text 待复制内容
   */
  async function copyText(text) {
    const t = String(text || '')
    if (!t) {
      ElMessage.info('无可复制内容')
      return
    }
    try {
      await navigator.clipboard.writeText(t)
      ElMessage.success('已复制')
    } catch {
      ElMessage.warning('复制失败')
    }
  }

  /**
   * 导出审计
   * @param {'csv'|'jsonl'} format 导出格式
   */
  async function exportAudit(format) {
    exporting.value = true
    try {
      const path = await App.ExportMCPAudit(format, {
        keyword: filter.keyword || '',
        decision: filter.decision || '',
        tool: filter.tool || '',
        server: filter.server || '',
        limit: 5000,
      })
      if (path) ElMessage.success(`已导出：${path}`)
    } catch (e) {
      if (e?.message && e.message !== '已取消') ElMessage.error(friendlyError(e))
    } finally {
      exporting.value = false
    }
  }

  /** 保存保留天数（0=永久） */
  async function saveRetention() {
    try {
      const cur = await App.GetMCPSettings()
      await App.SaveMCPSettings({ ...cur, auditRetentionDays: retentionDays.value ?? 90 })
      ElMessage.success('审计保留已保存')
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    }
  }

  /** 立即清理过期审计 */
  async function purgeNow() {
    purging.value = true
    try {
      const n = await App.PurgeMCPAudit()
      ElMessage.success(n > 0 ? `已清理 ${n} 条过期审计` : '没有需要清理的记录')
      await load()
    } catch (e) {
      ElMessage.error(friendlyError(e, '清理失败'))
    } finally {
      purging.value = false
    }
  }

  /**
   * 从凭据库跳转：按审计 ID（优先）或敏感捕获 ID 定位并展开
   * @param {{auditId?: string, sensitiveId?: string}} target 定位条件
   */
  async function focusEntry({ auditId = '', sensitiveId = '' } = {}) {
    const kw = String(auditId || sensitiveId || '').trim()
    if (!kw) return
    filter.keyword = kw
    filter.decision = ''
    filter.tool = ''
    filter.server = ''
    page.value = 1
    await load()
    const hit = findAuditEntry(rows.value, { auditId, sensitiveId, keyword: kw })
    if (hit) {
      expandedKeys.value = [auditRowKey(hit)]
      ensurePreview(hit)
    } else {
      expandedKeys.value = []
      ElMessage.warning('未找到对应审计记录（可能已清理）')
    }
  }

  /** 订阅实时流：卸载时必须退订，否则切页后会重复累加 */
  function subscribe() {
    offAudit = EventsOn('audit:appended', onAppended)
  }

  /** 退订实时流 */
  function unsubscribe() {
    if (typeof offAudit === 'function') offAudit()
    offAudit = null
  }

  return {
    rows,
    storage,
    page,
    pageSize,
    filter,
    expandedKeys,
    previews,
    liveCount,
    retentionDays,
    exporting,
    purging,
    storageLabel,
    total,
    load,
    reload,
    onPageSize,
    onRowClick,
    onExpandChange,
    ensurePreview,
    copyText,
    exportAudit,
    saveRetention,
    purgeNow,
    focusEntry,
    subscribe,
    unsubscribe,
  }
}
