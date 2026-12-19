// 列表域：流水线列表、运行历史、定时预览、防止睡眠。
//
// 这一域的职责是「列表页要看到的东西」，与编辑中草稿无关：
// 数据来源、筛选条件、每行状态标签、模板新建、列表内删除。
// 运行事件推进摘要也在这里落地，因为「最近运行」列与运行历史都归列表所有。

import { computed, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '@/api/app'
import { friendlyError } from '../utils/errorMessage'
import {
  filterPipelines,
  filterRuns,
  lastRunByPipeline,
  summaryNeedsUpdate,
  upsertRunSummary,
} from '../utils/pipelineRuns'
import { toEditorModel, toSavePayload } from '../utils/pipelineModel'
import { scheduleOffTip, scheduleTip } from '../utils/cronSchedule'
import { PIPELINE_TEMPLATES, templateToPipeline } from '../pipeline/templates'

/**
 * @param {{onRowOpen?: (row: object) => void}} [deps]
 */
export function usePipelineList(deps = {}) {
  const pipelines = ref([])
  /** 列表「最近运行」与运行历史同源（最多 100 条摘要） */
  const recentRuns = ref([])
  const historyRuns = ref([])
  const servers = ref([])
  const databases = ref([])
  const s3Storages = ref([])

  const keyword = ref('')
  const listTab = ref('pipelines')
  const histLoading = ref(false)
  // 运行历史筛选：状态 / 来源 / 时间范围 / 关键字
  // 不单独做「流水线」筛选：从某条流水线进来时把它的名字填进关键字框即可，
  // 用户看得见、改得掉、清得掉，不需要额外的隐式上下文。
  const histStatus = ref('all')
  const histTrigger = ref('all')
  const histRange = ref('all')
  const histText = ref('')

  const preventSleep = ref(false)
  const preventSleepSaving = ref(false)

  const scheduleInfo = ref({})
  const confirmingId = ref('')

  const templates = PIPELINE_TEMPLATES
  const tplCreating = ref(false)
  const tplOpen = ref(false)

  const filteredPipelines = computed(() => filterPipelines(pipelines.value, keyword.value))
  const filteredRuns = computed(() =>
    filterRuns(historyRuns.value, {
      status: histStatus.value,
      trigger: histTrigger.value,
      range: histRange.value,
      text: histText.value,
    }),
  )
  const lastRunByPipelineMap = computed(() => lastRunByPipeline(recentRuns.value))
  // 定义在平台外被改过、等人工确认的流水线
  const tamperedPipelines = computed(() => pipelines.value.filter((p) => p.tampered))

  /** 加载列表数据（流水线 + 服务器 + S3 + 调度预览 + 运行摘要） */
  async function load() {
    try {
      pipelines.value = (await App.ListPipelines()) || []
      servers.value = (await App.ListServers()) || []
      databases.value = (await App.ListDatabases()) || []
      s3Storages.value = (await App.ListS3Storages()) || []
    } catch (e) {
      ElMessage.error(friendlyError(e, '加载失败'))
    }
    await loadPreventSleep()
    await loadScheduleInfo()
    await refreshRunSummaries()
    // 预取历史，保证「运行历史（N）」在切 Tab 前就是正确条数
    if (listTab.value === 'history') await reloadHistory()
    else if (!historyRuns.value.length) {
      try {
        historyRuns.value = (await App.ListPipelineRuns('', 100)) || []
      } catch {
        /* 条数预取失败不影响主列表 */
      }
    }
  }

  /** 只刷新运行摘要（列表「最近运行」/ 运行历史用），开销比整表重载小 */
  async function refreshRunSummaries() {
    try {
      recentRuns.value = (await App.ListPipelineRuns('', 100)) || []
    } catch {
      /* 保留旧值，避免一次失败把列表清空 */
    }
  }

  /** 运行历史：与列表「最近运行」同口径拉全量摘要，避免 Tab 条数与表格不一致 */
  async function reloadHistory() {
    histLoading.value = true
    try {
      historyRuns.value = (await App.ListPipelineRuns('', 100)) || []
    } catch {
      historyRuns.value = []
    } finally {
      histLoading.value = false
    }
  }

  /**
   * 事件摘要并入两个列表（按 id 去重；只在字段真有变化时重建）
   * @param {object} run pipeline:run 摘要
   */
  function applyRunSummary(run) {
    if (!run?.id) return
    if (summaryNeedsUpdate(recentRuns.value, run)) {
      recentRuns.value = upsertRunSummary(recentRuns.value, run).slice(0, 100)
    }
    if (listTab.value === 'history' && summaryNeedsUpdate(historyRuns.value, run)) {
      historyRuns.value = upsertRunSummary(historyRuns.value, run).slice(0, 100)
    }
  }

  /** 重置运行历史筛选 */
  function resetHistFilter() {
    histStatus.value = 'all'
    histTrigger.value = 'all'
    histRange.value = 'all'
    histText.value = ''
  }

  /**
   * 手动切 Tab：进历史页时不沿用编辑页留下的检索词
   * @param {string} name tab 名
   */
  function onListTabChange(name) {
    if (name === 'history') {
      histText.value = ''
      reloadHistory()
    }
  }

  /** 开了定时的流水线才请求预览，列表里直接给出「下次触发」 */
  async function loadScheduleInfo() {
    const out = {}
    await Promise.all(
      (pipelines.value || [])
        .filter((p) => p?.schedule?.enabled && p?.schedule?.cron)
        .map(async (p) => {
          try {
            out[p.id] = await App.PreviewPipelineSchedule(p.schedule.cron, p.schedule.timezone || '')
          } catch (e) {
            out[p.id] = { valid: false, error: friendlyError(e, '预览失败'), next: [] }
          }
        }),
    )
    scheduleInfo.value = out
  }

  /**
   * 某行「下次触发」时间
   * @param {object} row 流水线行
   * @returns {string}
   */
  function scheduleNext(row) {
    const info = scheduleInfo.value[row?.id]
    return info?.valid && info.next?.length ? info.next[0] : ''
  }

  /**
   * 「定时中」浮层内容
   * @param {object} row 流水线行
   * @param {(t: string) => string} fmtTime 时间格式化
   * @returns {string}
   */
  function tipFor(row, fmtTime) {
    return scheduleTip(row, scheduleInfo.value[row?.id], fmtTime)
  }

  /**
   * 「定时已停」浮层内容
   * @param {object} row 流水线行
   * @returns {string}
   */
  function offTipFor(row) {
    return scheduleOffTip(row)
  }

  /** 读取「防止睡眠」开关 */
  async function loadPreventSleep() {
    try {
      preventSleep.value = !!(await App.GetPreventSleep())
    } catch {
      preventSleep.value = false
    }
  }

  /**
   * 切换「防止睡眠」：失败时回滚开关，避免界面谎报成功
   * @param {boolean} v 新值
   */
  async function onPreventSleepChange(v) {
    const next = !!v
    preventSleepSaving.value = true
    try {
      await App.SetPreventSleep(next)
      ElMessage.success(next ? '已开启防止睡眠' : '已关闭防止睡眠')
    } catch (e) {
      preventSleep.value = !next
      ElMessage.error(friendlyError(e, '设置失败'))
    } finally {
      preventSleepSaving.value = false
    }
  }

  /**
   * 人工确认平台外改动：重置完整性基线；AI 运行授权需要单独重新开启
   * @param {object} row 流水线行
   */
  async function confirmRow(row) {
    if (!row?.id) return
    try {
      await ElMessageBox.confirm(
        `确认《${row.name}》当前的内容就是你要的？确认后平台会以这份内容作为基线；AI 运行授权仍为关闭，需要单独开启。`,
        '确认平台外改动',
        { type: 'warning', confirmButtonText: '确认改动', cancelButtonText: '取消' },
      )
    } catch {
      return
    }
    confirmingId.value = row.id
    try {
      await App.ConfirmPipelineModification(row.id)
      ElMessage.success('已确认改动并更新完整性基线')
      await load()
    } catch (e) {
      ElMessage.error(friendlyError(e, '确认失败'))
    } finally {
      confirmingId.value = ''
    }
  }

  /**
   * 列表内直接删除
   * @param {object} row 流水线行
   */
  async function removeRow(row) {
    try {
      await ElMessageBox.confirm(`确定删除流水线「${row.name}」？`, '删除流水线', {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消',
      })
    } catch {
      return
    }
    try {
      await App.DeletePipeline(row.id)
      ElMessage.success('已删除')
    } catch (e) {
      ElMessage.error(friendlyError(e, '删除失败'))
    }
    await load()
  }

  /**
   * 从模板新建：保存后交给调用方进入编辑
   * @param {object} tpl 模板
   * @param {{onCreated?: (pipeline: object) => Promise<void>|void}} [o]
   */
  async function createFromTemplate(tpl, o = {}) {
    if (!tpl || tplCreating.value) return
    tplCreating.value = true
    try {
      const draft = toEditorModel(templateToPipeline(tpl))
      const saved = await App.SavePipeline(toSavePayload(draft))
      tplOpen.value = false
      ElMessage.success(`已从模板创建「${saved.name || tpl.name}」`)
      await load()
      if (o.onCreated) await o.onCreated(saved)
    } catch (e) {
      ElMessage.error(friendlyError(e, '从模板创建失败'))
    } finally {
      tplCreating.value = false
    }
  }

  /**
   * 打开某行（由装配层接管，列表本身只发事件）
   * @param {object} row 流水线行
   */
  function requestOpen(row) {
    if (deps.onRowOpen) deps.onRowOpen(row)
  }
  return {
    pipelines,
    recentRuns,
    historyRuns,
    servers,
    databases,
    s3Storages,
    keyword,
    listTab,
    histLoading,
    histStatus,
    histTrigger,
    histRange,
    histText,
    preventSleep,
    preventSleepSaving,
    scheduleInfo,
    confirmingId,
    templates,
    tplCreating,
    tplOpen,
    filteredPipelines,
    filteredRuns,
    lastRunByPipeline: lastRunByPipelineMap,
    tamperedPipelines,
    load,
    refreshRunSummaries,
    reloadHistory,
    applyRunSummary,
    resetHistFilter,
    onListTabChange,
    loadScheduleInfo,
    scheduleNext,
    tipFor,
    offTipFor,
    loadPreventSleep,
    onPreventSleepChange,
    confirmRow,
    removeRow,
    createFromTemplate,
    requestOpen,
  }
}
