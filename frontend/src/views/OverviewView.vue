<template>
  <div class="view-page overview">
    <OverviewHero
      :online="online"
      :date-label="dateLabel"
      :title="hero.title"
      :desc="hero.desc"
      :loading="loading"
      @refresh="loadAll"
      @navigate="go"
    />

    <div class="page-scroll">
      <div class="ov-bento-shell">
        <OverviewAlerts :rows="alertRows" @navigate="go" />

        <OverviewSetupCard :show="showSetup" :steps="setupSteps" @dismiss="dismissSetup" @navigate="go" />

        <OverviewUrgentBar :urgent="urgentApproval" @open="openApproval" @navigate="go" />

        <!-- 首屏 Bento 主区：今日动作 + KPI 居左，近 7 日趋势居右 -->
        <div class="ov-cols ov-cols--bento-lead">
          <div class="ov-bento-stack">
            <section class="app-card ov-today">
              <div class="section-head">
                <div>
                  <h3 class="block-label">今日动作</h3>
                  <p class="section-hint">{{ digest.date || '今天' }} · 先看待办，再扫结果</p>
                </div>
              </div>
              <OverviewTodayGrid :digest="digest" :focus-duty="focusDuty" @navigate="go" />
            </section>

            <OverviewKpis
              v-if="!focusDuty"
              :status="status"
              :pending-count="approvals.length"
              :usage-total="usageSummary.total"
              :usage-sources="usageSummary.sources"
              :denied="Number(stats.denied) || 0"
              :denied-pct="deniedPct"
              :avg="avgText"
              :pending="loading && !loaded"
              @navigate="go"
            />
          </div>

          <OverviewTrendCard
            :trend="trend"
            :metrics="metrics"
            :status="status"
            :online="online"
            :focus-duty="focusDuty"
            @navigate="go"
            @copy-endpoint="copyEndpoint"
          />
        </div>

        <div class="ov-cols ov-cols--even">
          <OverviewRecentRuns :runs="runs" @navigate="go" @open-run="openRun" />
          <OverviewApprovalCard
            :rows="approvalRows"
            :timed-out="timedOut"
            :total="approvals.length"
            @open="openApproval"
            @clear-timed-out="clearTimedOut"
          />
        </div>

        <!-- 次级态势 Bento：治理分析居左，资产与配置变更堆叠居右 -->
        <div class="ov-cols ov-cols--bento">
          <OverviewGovernance
            :metrics="metrics"
            :top-tools="topTools"
            :top-reasons="topReasons"
            :headline="govHeadline"
            :compact="focusDuty"
            @navigate="go"
          />
          <div class="ov-bento-stack">
            <OverviewAssets v-if="!focusDuty" :counts="assetCounts" @navigate="go" />
            <OverviewConfigChanges :rows="configChanges" />
          </div>
        </div>

        <OverviewAuditCard :rows="auditRows" @navigate="go" @open="openAudit" />
      </div>
    </div>
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus'
import { useOverviewData } from '../composables/useOverviewData'
import OverviewHero from '../components/overview/OverviewHero.vue'
import OverviewAlerts from '../components/overview/OverviewAlerts.vue'
import OverviewSetupCard from '../components/overview/OverviewSetupCard.vue'
import OverviewUrgentBar from '../components/overview/OverviewUrgentBar.vue'
import OverviewTodayGrid from '../components/overview/OverviewTodayGrid.vue'
import OverviewKpis from '../components/overview/OverviewKpis.vue'
import OverviewAssets from '../components/overview/OverviewAssets.vue'
import OverviewGovernance from '../components/overview/OverviewGovernance.vue'
import OverviewTrendCard from '../components/overview/OverviewTrendCard.vue'
import OverviewRecentRuns from '../components/overview/OverviewRecentRuns.vue'
import OverviewApprovalCard from '../components/overview/OverviewApprovalCard.vue'
import OverviewConfigChanges from '../components/overview/OverviewConfigChanges.vue'
import OverviewAuditCard from '../components/overview/OverviewAuditCard.vue'

// 概览页只做装配：数据与派生指标在 useOverviewData，
// 每个区块一个组件（排版见 styles/overview.css）。
// 这里剩下的只有「点哪儿跳到哪儿」——跨页导航本来就是页面层的职责。
const props = defineProps({
  active: { type: Boolean, default: false },
})
const emit = defineEmits(['navigate'])

const {
  loading,
  loaded,
  status,
  stats,
  digest,
  runs,
  auditRows,
  timedOut,
  configChanges,
  approvals,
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
  loadAll,
  dismissSetup,
  clearTimedOut,
} = useOverviewData(() => props.active)

/**
 * 切页
 * @param {string} view 目标视图名
 */
function go(view) {
  emit('navigate', { view })
}

/**
 * 打开某次流水线运行
 * @param {object} run 运行记录
 */
function openRun(run) {
  emit('navigate', { view: 'pipelines', pipelineId: run.pipelineId, runId: run.id })
}

/**
 * 打开某条审批
 * @param {object} item 审批项
 */
function openApproval(item) {
  emit('navigate', { view: 'approvals', approvalId: item.id })
}

/**
 * 打开某条审计（带首个敏感字段 id）
 * @param {object} entry 审计记录
 */
function openAudit(entry) {
  emit('navigate', { view: 'audit', auditId: entry.id, sensitiveId: entry.sensitiveIds?.[0] })
}

/** 复制 MCP 接入地址 */
async function copyEndpoint() {
  const url = status.value?.httpUrl
  if (!url) return
  try {
    await navigator.clipboard.writeText(url)
    ElMessage.success('已复制接入地址')
  } catch {
    ElMessage.warning('复制失败，请手动选择文本')
  }
}

defineExpose({ refresh: loadAll })
</script>
