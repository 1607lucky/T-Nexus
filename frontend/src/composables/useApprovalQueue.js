import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '@/api/app'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { friendlyError } from '../utils/errorMessage'
import {
  buildDutyChips,
  buildDutyLine,
  buildFilterOptions,
  filterApprovals,
  hasActiveFilter,
  remainSeconds,
} from '../utils/approvalsQueue'

/** 兜底轮询间隔：事件丢失时不至于一直显示旧条目 */
const FALLBACK_MS = 30000

/**
 * 审批队列的状态与动作。
 *
 * 这一页原本把「筛选 / 倒计时 / 批量 / AI 分析流 / 上下文」塞在一个 SFC 里，
 * 任何一处要改都得通读六百行。拆开后：
 *   - 筛选、排序、倒计时判断在 utils/approvalsQueue（纯函数，有单测）
 *   - 这里只做「状态 + 调 App + 事件订阅」
 *   - 视图组件只吃 props、发事件
 *
 * @param {() => boolean} isActive 当前页是否可见
 * @param {() => void} notifyChanged 条数变化时通知外壳（侧栏红点等）
 * @returns {object} 状态与动作
 */
export function useApprovalQueue(isActive, notifyChanged) {
  const items = ref([])
  const selectedIds = ref([])
  const current = ref(null)
  const contextRows = ref([])
  const similarIds = ref([])

  // AI 审核结果按审批 id 存：切换选中项时不丢已生成的内容
  const reviewById = ref({})
  const reviewStarting = ref(false)

  // 倒计时不靠每秒请求后端：本地 tick 从 expiresAt 重算
  const nowMs = ref(Date.now())
  let tickTimer = null
  let fallbackTimer = null
  let offReviewEvent = null

  // 筛选条件集中成一个对象，便于整体传给纯函数判断
  const filters = ref({ risk: 'all', source: '', tool: '', server: '', keyword: '' })

  const filterOptions = computed(() => buildFilterOptions(items.value))
  const hasFilter = computed(() => hasActiveFilter(filters.value))
  const filteredItems = computed(() => filterApprovals(items.value, filters.value, nowMs.value))
  const dutyChips = computed(() => buildDutyChips(items.value, nowMs.value))
  const dutyLine = computed(() => buildDutyLine(items.value, nowMs.value))
  const similarCount = computed(() => similarIds.value.length)

  /**
   * 某个审批项在「此刻」的剩余秒数。
   * @param {object} row 审批项
   * @returns {number} 剩余秒数
   */
  function remainOf(row) {
    return remainSeconds(row, nowMs.value)
  }

  // ---- AI 审核 ----
  const currentReview = computed(() => {
    const id = current.value?.id
    if (!id) return null
    return reviewById.value[id] || null
  })
  const reviewText = computed(() => currentReview.value?.text || '')
  const reviewError = computed(() => currentReview.value?.error || '')
  const reviewRunning = computed(() => !!currentReview.value?.running)

  /**
   * 局部更新某条审批的审核状态（合并而非替换，流式追加时不丢已有文本）
   * @param {string} id 审批 id
   * @param {object} patch 变更字段
   */
  function patchReview(id, patch) {
    if (!id) return
    const prev = reviewById.value[id] || { text: '', error: '', running: false }
    reviewById.value = { ...reviewById.value, [id]: { ...prev, ...patch } }
  }

  /**
   * 选中一条审批：拉同类项与目标上下文（失败各自降级，不影响详情展示）
   * @param {object} row 审批项
   */
  async function selectRow(row) {
    current.value = row
    contextRows.value = []
    similarIds.value = []
    if (row?.id) {
      try {
        similarIds.value = (await App.SimilarMCPApprovalIDs(row.id)) || [row.id]
      } catch {
        similarIds.value = [row.id]
      }
    }
    if (row?.server) {
      try {
        contextRows.value = (await App.GetMCPApprovalContext(row.server)) || []
      } catch {
        contextRows.value = []
      }
    }
  }

  /** 拉取待审列表并对齐当前选中项 */
  async function load() {
    items.value = (await App.ListMCPApprovals()) || []
    notifyChanged?.(items.value.length)
    if (current.value) {
      const still = items.value.find((x) => x.id === current.value.id)
      if (still) {
        current.value = still
      } else {
        current.value = items.value[0] || null
        if (current.value) await selectRow(current.value)
        else contextRows.value = []
      }
    } else if (items.value.length) {
      await selectRow(items.value[0])
    }
    await tryFocusPending()
  }

  // 从概览跳转过来时选中指定审批。审批可能已超时或被其他窗口处理，
  // 找不到就留在列表，不弹错误
  let pendingFocusId = ''

  /**
   * 外部指定要选中的审批 id（概览页跳转）
   * @param {string} id 审批 id
   */
  function focusApproval(id) {
    const key = String(id || '')
    if (!key) return
    const hit = (items.value || []).find((x) => x.id === key)
    if (hit) {
      selectRow(hit)
      return
    }
    // 切页时列表可能还没加载完，记下来由 load 结束后补选
    pendingFocusId = key
    load()
  }

  /** 列表加载完后补选外部指定的审批 */
  async function tryFocusPending() {
    const id = pendingFocusId
    if (!id) return
    pendingFocusId = ''
    const hit = (items.value || []).find((x) => x.id === id)
    if (hit) await selectRow(hit)
  }

  /** 启动 AI 辅助审核（需先在模型设置里启用） */
  async function askAI() {
    const id = current.value?.id
    if (!id || reviewRunning.value) return
    try {
      const st = await App.GetBuiltinAISettings()
      if (!st?.enabled) {
        ElMessage.warning('请先在「内置 AI · 模型设置」启用并配置接口')
        return
      }
    } catch (e) {
      ElMessage.error(friendlyError(e, '无法读取模型设置'))
      return
    }
    reviewStarting.value = true
    patchReview(id, { text: '', error: '', running: true })
    try {
      await App.StartApprovalAIReview(id)
    } catch (e) {
      patchReview(id, { running: false, error: friendlyError(e, '启动分析失败') })
      ElMessage.error(friendlyError(e, '启动分析失败'))
    } finally {
      reviewStarting.value = false
    }
  }

  /** 停止正在进行的 AI 审核 */
  async function stopAskAI() {
    const id = current.value?.id
    if (!id) return
    try {
      await App.CancelApprovalAIReview(id)
    } catch {
      /* 取消失败不影响本地状态复位 */
    }
    patchReview(id, { running: false })
  }

  /**
   * 审核流事件：delta 追加、done 定稿、cancelled 复位、error 提示
   * @param {object} ev 后端事件
   */
  function onApprovalAIEvent(ev) {
    if (!ev?.approvalId) return
    if (ev.type === 'delta') {
      const prev = reviewById.value[ev.approvalId]
      patchReview(ev.approvalId, { running: true, error: '', text: (prev?.text || '') + (ev.content || '') })
      return
    }
    if (ev.type === 'done') {
      patchReview(ev.approvalId, {
        running: false,
        error: '',
        text: ev.content || reviewById.value[ev.approvalId]?.text || '',
      })
      return
    }
    if (ev.type === 'cancelled') {
      patchReview(ev.approvalId, { running: false })
      return
    }
    if (ev.type === 'error') {
      patchReview(ev.approvalId, { running: false, error: ev.error || '分析失败' })
      if (current.value?.id === ev.approvalId) ElMessage.error(ev.error || '分析失败')
    }
  }

  // ---- 审批动作 ----

  /** 拒绝时的原因输入框（可空，空则记「用户拒绝」） */
  async function promptReject() {
    const { value } = await ElMessageBox.prompt('拒绝原因（可选批注，写入审计并返回调用方）', '拒绝操作', {
      confirmButtonText: '确认拒绝',
      cancelButtonText: '取消',
      inputPlaceholder: '例如：范围过大 / 应先只读确认',
      inputType: 'textarea',
    })
    return (value || '').trim() || '用户拒绝'
  }

  /**
   * 批量放行前确认：高风险项单独点名，避免一把梭
   * @param {string[]} ids 目标 id
   * @param {boolean} allow 是否放行
   * @param {string} scope 文案里的范围（选中 / 同类 / 筛选结果…）
   * @returns {Promise<boolean>} 用户是否确认
   */
  async function confirmBatch(ids, allow, scope) {
    if (!allow) return true
    const danger = (items.value || []).filter((x) => ids.includes(x.id) && x.isDanger).length
    const msg = danger
      ? `${scope}共 ${ids.length} 条，其中高风险 ${danger} 条，确认全部放行？`
      : `${scope}共 ${ids.length} 条，确认全部放行？`
    try {
      await ElMessageBox.confirm(msg, '批量放行', { type: danger ? 'warning' : 'info' })
    } catch {
      return false
    }
    return true
  }

  /**
   * 批量结果提示：部分项可能已被其他窗口处理或超时，逐条统计而不是整批失败
   * @param {object} res 后端结果
   * @param {boolean} allow 是否放行
   */
  function reportBatch(res, allow) {
    const verb = allow ? '放行' : '拒绝'
    const ok = Number(res?.resolved) || 0
    const fail = Number(res?.failed) || 0
    if (!fail) {
      ElMessage.success(`已${verb} ${ok} 条`)
      return
    }
    const detail = res?.errors?.length ? `（${friendlyError(res.errors[0])}）` : ''
    if (ok > 0) ElMessage.warning(`已${verb} ${ok} 条，${fail} 条未处理${detail}`)
    else ElMessage.error(`${fail} 条均未处理${detail}`)
  }

  /**
   * 批量审批的统一流程：确认 → 拒绝原因 → 调接口 → 刷列表
   * @param {string[]} ids 目标 id
   * @param {boolean} allow 是否放行
   * @param {string} scope 确认文案里的范围
   * @param {string} failMsg 失败提示
   */
  async function decideBatch(ids, allow, scope, failMsg) {
    if (!ids.length) return
    if (!(await confirmBatch(ids, allow, scope))) return
    let reason = ''
    if (!allow) {
      try {
        reason = await promptReject()
      } catch {
        return
      }
    }
    try {
      const res = await App.ResolveMCPApprovalBatch(ids, allow, reason)
      reportBatch(res, allow)
      clearSelection()
      await load()
    } catch (e) {
      ElMessage.error(friendlyError(e, failMsg))
    }
  }

  /**
   * 单条审批
   * @param {string} id 审批 id
   * @param {boolean} allow 是否放行
   */
  async function resolve(id, allow) {
    let reason = ''
    if (!allow) {
      try {
        reason = await promptReject()
      } catch {
        return
      }
    }
    try {
      await App.ResolveMCPApproval(id, allow, reason)
      ElMessage.success(allow ? '已放行' : '已拒绝')
      await load()
    } catch (e) {
      ElMessage.error(friendlyError(e, '审批失败'))
    }
  }

  /**
   * 同类一并处理（同工具 · 目标 · 摘要）
   * @param {boolean} allow 是否放行
   */
  async function resolveSimilar(allow) {
    const ids = [...similarIds.value]
    if (!ids.length && current.value?.id) ids.push(current.value.id)
    await decideBatch(ids, allow, '同类', '同类审批失败')
    similarIds.value = []
  }

  /**
   * 处理表格勾选项
   * @param {boolean} allow 是否放行
   */
  async function batchDecide(allow) {
    await decideBatch([...selectedIds.value], allow, '选中', '批量审批失败')
  }

  /**
   * 处理筛选结果（无筛选时即全部）
   * @param {boolean} allow 是否放行
   */
  async function batchDecideAll(allow) {
    await decideBatch(
      filteredItems.value.map((x) => x.id),
      allow,
      hasFilter.value ? '筛选结果' : '全部待审批',
      '批量审批失败',
    )
  }

  // ---- 选择 ----

  /**
   * Element 表格勾选变化
   * @param {Array<object>} rows 选中的行
   */
  function onSelChange(rows) {
    selectedIds.value = (rows || []).map((r) => r.id)
  }

  /** 清空勾选 */
  function clearSelection() {
    selectedIds.value = []
    return true
  }

  // 筛选条件变化后丢弃旧选择，避免批量操作命中已经隐藏的行
  watch(
    filters,
    () => {
      selectedIds.value = []
    },
    { deep: true },
  )

  /**
   * 切换页头芯片筛选（点 chip 直接跳到对应筛选）
   * @param {string} patch 部分筛选字段
   */
  function setFilter(patch) {
    filters.value = { ...filters.value, ...patch }
  }

  function stopTimers() {
    if (tickTimer) {
      clearInterval(tickTimer)
      tickTimer = null
    }
    if (fallbackTimer) {
      clearInterval(fallbackTimer)
      fallbackTimer = null
    }
  }

  // 切到本页时拉一次快照；之后靠事件刷新，另有低频兜底
  watch(
    () => isActive(),
    (v) => {
      stopTimers()
      if (!v) return
      nowMs.value = Date.now()
      load()
      tickTimer = setInterval(() => {
        nowMs.value = Date.now()
      }, 1000)
      fallbackTimer = setInterval(() => {
        if (isActive()) load()
      }, FALLBACK_MS)
    },
    { immediate: true },
  )

  onMounted(() => {
    offReviewEvent = EventsOn('approval-ai:event', onApprovalAIEvent)
  })

  onUnmounted(() => {
    stopTimers()
    if (typeof offReviewEvent === 'function') offReviewEvent()
    const id = current.value?.id
    if (id && reviewById.value[id]?.running) {
      App.CancelApprovalAIReview(id).catch(() => {})
    }
  })

  return {
    // 数据
    items,
    current,
    contextRows,
    similarIds,
    similarCount,
    selectedIds,
    filteredItems,
    filters,
    filterOptions,
    hasFilter,
    dutyChips,
    dutyLine,
    nowMs,
    // AI 审核
    reviewText,
    reviewError,
    reviewRunning,
    reviewStarting,
    // 动作
    load,
    focusApproval,
    selectRow,
    remainOf,
    askAI,
    stopAskAI,
    resolve,
    resolveSimilar,
    batchDecide,
    batchDecideAll,
    onSelChange,
    clearSelection,
    setFilter,
  }
}
