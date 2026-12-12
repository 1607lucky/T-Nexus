import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import * as App from '@/api/app'
import {
  buildAlertRows,
  buildApprovalRows,
  buildMetrics,
  buildSetupSteps,
  buildTrend,
  deniedPercent,
  formatAvg,
  formatDateLabel,
  governanceHeadline,
  heroDesc,
  heroTitle,
  pickUrgentApproval,
  summarizeUsage,
} from '../utils/overviewDigest'

const SETUP_KEY = 'tn-setup-dismissed'

/** 取 Promise.allSettled 的成败结果；失败时回落到兜底值，单页局部失败不拖垮整屏 */
function pick(res, fallback) {
  return res?.status === 'fulfilled' && res.value != null ? res.value : fallback
}

/**
 * 概览页的数据与派生状态。
 *
 * 拆成 composable 的原因：这页要并发拉 16 个接口、每秒重算审批倒计时、
 * 再派生七八个汇总指标。留在 SFC 里时「数据」与「排版」互相缠绕，
 * 改一个卡片就要重读整个加载段。现在 .vue 只负责把这里的东西摆上去。
 *
 * @param {() => boolean} isActive 当前页是否处于可见状态（不可见时停掉倒计时）
 * @returns {object} 数据、派生指标与动作
 */
export function useOverviewData(isActive) {
  const loading = ref(true)
  const loaded = ref(false)
  const status = ref({})
  const stats = ref({})
  const usage = ref({})
  const approvals = ref([])
  const runs = ref([])
  const auditRows = ref([])
  const servers = ref([])
  const databases = ref([])
  const storages = ref([])
  const pipelines = ref([])
  const digest = ref({})
  const timedOut = ref([])
  const configChanges = ref([])
  const healthIssues = ref([])
  const backupDue = ref(false)
  const backupHint = ref('')
  const clients = ref([])
  const setupDismissed = ref(
    typeof localStorage !== 'undefined' && localStorage.getItem(SETUP_KEY) === '1',
  )

  // 审批倒计时用本地时钟重算，避免服务端给的剩余秒数过期
  const nowTick = ref(Date.now())
  let tickTimer = 0

  const alertRows = computed(() =>
    buildAlertRows({ backupDue: backupDue.value, backupHint: backupHint.value, healthIssues: healthIssues.value }),
  )

  const online = computed(() => !!status.value?.online)
  const dateLabel = computed(() => formatDateLabel())
  const pendingCount = computed(() => approvals.value.length ?? 0)

  const hero = computed(() => ({
    title: heroTitle({ loaded: loaded.value, online: online.value, pendingCount: pendingCount.value }),
    desc: heroDesc({
      loaded: loaded.value,
      online: online.value,
      pendingCount: pendingCount.value,
      toolCount: status.value?.toolCount || 0,
      tokenCount: status.value?.tokenCount || 0,
    }),
  }))

  const usageSummary = computed(() => summarizeUsage(usage.value))
  const deniedPct = computed(() => deniedPercent(stats.value?.deniedRate))
  const avgText = computed(() => formatAvg(stats.value?.avgMs))
  const trend = computed(() => buildTrend(stats.value?.byDay, nowTick.value, 7))
  const metrics = computed(() => buildMetrics(stats.value))
  const topTools = computed(() => (stats.value?.byTool || []).slice(0, 3))
  const topReasons = computed(() => (stats.value?.topReasons || []).slice(0, 3))

  // 有待审时收起重复 KPI，把注意力留给紧急条与今日动作
  const focusDuty = computed(() => pendingCount.value > 0)
  const govHeadline = computed(() => governanceHeadline(stats.value))

  const setupSteps = computed(() =>
    buildSetupSteps({
      servers: servers.value,
      databases: databases.value,
      clients: clients.value,
      status: status.value,
      digest: digest.value,
      stats: stats.value,
      auditRows: auditRows.value,
    }),
  )
  const setupAllDone = computed(() => setupSteps.value.every((s) => s.done))
  const showSetup = computed(() => loaded.value && !setupDismissed.value && !setupAllDone.value)

  const approvalRows = computed(() => buildApprovalRows(approvals.value, nowTick.value, 4))
  const urgentApproval = computed(() => pickUrgentApproval(approvals.value, nowTick.value))

  /** 资产卡片的计数（图标与跳转目标在组件里） */
  const assetCounts = computed(() => ({
    servers: servers.value.length,
    databases: databases.value.length,
    s3: storages.value.length,
    pipelines: pipelines.value.length,
  }))

  /** 并发拉全部概览数据；单接口失败只让对应区块为空 */
  async function loadAll() {
    loading.value = true
    const results = await Promise.allSettled([
      App.GetMCPStatus(),
      App.GetMCPAuditStats(7),
      App.GetMCPUsageToday(),
      App.ListMCPApprovals(),
      App.ListPipelineRuns('', 6),
      App.QueryMCPAuditFiltered({ tool: '', server: '', source: '', decision: '', keyword: '', limit: 8, offset: 0 }),
      App.ListServers(),
      App.ListDatabases(),
      App.ListS3Storages(),
      App.ListPipelines(),
      App.GetTodayDigest(),
      App.ListTimedOutApprovals(),
      App.ListConfigChanges(8),
      App.CheckMigrationHealth(),
      App.GetBackupStatus(),
      App.ListMCPClients(),
    ])
    status.value = pick(results[0], {}) || {}
    stats.value = pick(results[1], {}) || {}
    usage.value = pick(results[2], {}) || {}
    approvals.value = pick(results[3], []) || []
    runs.value = pick(results[4], []) || []
    auditRows.value = pick(results[5], []) || []
    servers.value = pick(results[6], []) || []
    databases.value = pick(results[7], []) || []
    storages.value = pick(results[8], []) || []
    pipelines.value = pick(results[9], []) || []
    digest.value = pick(results[10], {}) || {}
    timedOut.value = pick(results[11], []) || []
    configChanges.value = pick(results[12], []) || []
    const health = pick(results[13], {}) || {}
    healthIssues.value = Array.isArray(health.issues) ? health.issues : []
    const backup = pick(results[14], {}) || {}
    backupDue.value = !!backup.due
    backupHint.value = backup.hint || ''
    clients.value = pick(results[15], []) || []
    nowTick.value = Date.now()
    loaded.value = true
    loading.value = false
  }

  /** 永久关闭上手引导（落盘，换会话也不再打扰） */
  function dismissSetup() {
    setupDismissed.value = true
    try {
      localStorage.setItem(SETUP_KEY, '1')
    } catch {
      /* 隐私模式下写不进去也不影响本次隐藏 */
    }
  }

  /** 清空被钉住的超时审批记录 */
  async function clearTimedOut() {
    try {
      await App.ClearTimedOutApprovals()
      timedOut.value = []
      ElMessage.success('已清空超时钉住')
    } catch (e) {
      ElMessage.error(e?.message || String(e))
    }
  }

  // 切回本页时刷新一次：概览数据变化快，离开期间可能已经变天
  watch(
    () => isActive(),
    (v) => {
      if (v) loadAll()
    },
    { immediate: true },
  )

  tickTimer = window.setInterval(() => {
    if (isActive()) nowTick.value = Date.now()
  }, 1000)

  onBeforeUnmount(() => {
    window.clearInterval(tickTimer)
  })

  return {
    // 原始数据（卡片组件按需取）
    loading,
    loaded,
    status,
    stats,
    usage,
    approvals,
    runs,
    auditRows,
    servers,
    databases,
    storages,
    pipelines,
    digest,
    timedOut,
    configChanges,
    clients,
    // 派生指标
    alertRows,
    online,
    dateLabel,
    hero,
    usageSummary,
    deniedPct,
    avgText,
    trend,
    metrics,
    topTools,
    topReasons,
    focusDuty,
    govHeadline,
    setupSteps,
    showSetup,
    approvalRows,
    urgentApproval,
    assetCounts,
    // 动作
    loadAll,
    dismissSetup,
    clearTimedOut,
  }
}
