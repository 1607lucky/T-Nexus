<template>
  <div class="view-page pl-page">
    <!-- 列表：先选流水线，再进入编辑 -->
    <template v-if="mode === 'list'">
      <header class="page-head">
        <div class="head-row">
          <div>
            <h2 class="hub-main-title">流水线</h2>
            <p class="page-desc">编排多步任务 · 可加人工卡点 · AI 触发走同一套审批</p>
          </div>
          <div class="head-actions">
            <el-tooltip
              content="开启后阻止系统空闲睡眠，避免定时或长时间流水线被打断；退出应用后自动解除"
              placement="bottom"
            >
              <div class="pl-sleep-switch">
                <span class="pl-sleep-label">防止睡眠</span>
                <el-switch
                  v-model="list.preventSleep.value"
                  size="small"
                  :loading="list.preventSleepSaving.value"
                  @change="list.onPreventSleepChange"
                />
              </div>
            </el-tooltip>
            <el-button
              v-if="list.listTab.value === 'pipelines' && list.pipelines.value.length"
              size="small"
              @click="list.tplOpen.value = true"
            >从模板新建</el-button>
            <el-button
              v-if="list.listTab.value === 'pipelines'"
              size="small"
              type="primary"
              @click="createPipeline"
            >+ 新建流水线</el-button>
            <el-button v-else size="small" :loading="list.histLoading.value" @click="list.reloadHistory">
              刷新
            </el-button>
          </div>
        </div>
      </header>

      <div class="page-scroll">
        <el-tabs v-model="list.listTab.value" class="pl-list-tabs" @tab-change="list.onListTabChange">
          <PipelineListView
            v-model:keyword="list.keyword.value"
            :pipelines="list.pipelines.value"
            :rows="list.filteredPipelines.value"
            :templates="list.templates"
            :tampered="list.tamperedPipelines.value"
            :last-run="list.lastRunByPipeline.value"
            :schedule-info="list.scheduleInfo.value"
            :confirming-id="list.confirmingId.value"
            :tpl-creating="list.tplCreating.value"
            :fmt-time="fmtTime"
            :schedule-tip="onScheduleTip"
            :schedule-off-tip="list.offTipFor"
            :next-run="list.scheduleNext"
            @open-row="openRow"
            @run-row="runRow"
            @remove-row="list.removeRow"
            @confirm-row="list.confirmRow"
            @create="createPipeline"
            @create-template="onCreateFromTemplate"
          />
          <PipelineHistoryPane
            v-model:status="list.histStatus.value"
            v-model:trigger="list.histTrigger.value"
            v-model:range="list.histRange.value"
            v-model:text="list.histText.value"
            :runs="list.historyRuns.value"
            :rows="list.filteredRuns.value"
            :fmt-time="fmtTime"
            @reset-filter="list.resetHistFilter"
            @open-run="openRunRow"
            @review="runner.openReview"
            @resume="resumeFromHistory"
          />
        </el-tabs>

        <el-dialog v-model="list.tplOpen.value" title="从模板新建" width="560px" destroy-on-close>
          <div class="pl-tpl-grid pl-tpl-grid--dialog">
            <button
              v-for="t in list.templates"
              :key="t.id"
              type="button"
              class="pl-tpl-card"
              :disabled="list.tplCreating.value"
              @click="onCreateFromTemplate(t)"
            >
              <strong>{{ t.name }}</strong>
              <span>{{ t.desc }}</span>
            </button>
          </div>
        </el-dialog>

        <PipelineReviewDrawer
          :open="runner.reviewOpen.value"
          :loading="runner.reviewLoading.value"
          :rerunning="runner.reviewRerunning.value"
          :run="runner.reviewRun.value"
          :fmt-time="fmtTime"
          @update:open="runner.reviewOpen.value = $event"
          @open-definition="openDefinitionFromReview"
          @rerun="rerunFromReview"
        />
      </div>
    </template>

    <!-- 编辑：画布 + 配置抽屉 -->
    <template v-else>
      <PipelineEditorToolbar
        v-model:name="editor.model.name"
        v-model:enabled="editor.model.enabled"
        :has-id="!!editor.model.id"
        :has-run="!!runState.run.value"
        :running="runState.running.value"
        :readonly="runState.running.value"
        :dirty="editor.dirty.value"
        :tampered="!!editor.model.tampered"
        :saving="editor.saving.value"
        :starting="runner.starting.value"
        :preflighting="runner.preflighting.value"
        :schedule-enabled="!!editor.model.schedule?.enabled"
        :console-open="runState.consoleOpen.value"
        :inspector-open="inspectorOpen"
        @back="backToList"
        @history="openHistory"
        @preflight="runner.runPreflight(false)"
        @schedule="schedule.openDialog"
        @yaml="runner.openYaml"
        @save="save"
        @run="runner.runNow"
        @cancel="runner.cancelRun"
        @toggle-console="toggleConsole"
        @toggle-inspector="inspectorOpen = !inspectorOpen"
        @remove="removePipeline"
      />

      <PipelineRunBar
        v-if="runState.run.value"
        :run="runState.run.value"
        :gate="runState.gate.value"
        :resolving="runState.gateResolving.value"
        :fmt-time="fmtTime"
        @resolve="runner.resolveGate"
        @collapse="runState.clear"
      />

      <div class="pl-work">
        <div class="pl-main">
          <PipelineCanvas
            :stages="editor.model.stages"
            :selected="editor.selected.value"
            :run="runState.run.value"
            :readonly="runState.running.value"
            @select="onSelect"
            @add-stage="editor.addStage"
            @move-stage="editor.moveStage"
            @shift-stage="editor.shiftStage"
            @remove-stage="editor.removeStage"
            @rename-stage="editor.selectStage"
            @copy-stage="editor.copyStage"
            @add-task="editor.addTask"
            @remove-task="editor.removeTask"
            @move-task="editor.moveTaskAt"
          />
          <PipelineInspector
            v-if="showInspector()"
            :model="editor.model"
            :selected="editor.selected.value"
            :run="runState.run.value"
            :servers="list.servers.value"
            :databases="list.databases.value"
            :s3-storages="list.s3Storages.value"
            :readonly="runState.running.value"
            @close="inspectorOpen = false"
            @select="onSelect"
            @remove-stage="editor.removeStage"
            @remove-task="editor.removeTask"
            @copy-task="editor.copyTask"
            @open-output="runState.openOutputAt"
          />
        </div>
        <PipelineConsole
          v-if="runState.consoleOpen.value"
          v-model="runState.consoleActive.value"
          v-model:height="runState.consoleHeight.value"
          :run="runState.run.value"
          :stages="editor.model.stages"
          @select="focusTask"
          @close="runState.consoleOpen.value = false"
        />
      </div>
    </template>

    <PipelineYamlDialog
      v-model:open="runner.yamlOpen.value"
      :text="runner.yamlText.value"
      :saving="runner.yamlSaving.value"
      :can-export="!!editor.model.id"
      destroy-on-close
      @update:text="runner.yamlText.value = $event"
      @export="runner.exportYaml"
      @apply="runner.applyYaml"
    />

    <PipelineScheduleDialog
      @update:enabled="schedule.enabled.value = $event"
      @update:cron="schedule.cron.value = $event"
      @update:tz="schedule.tz.value = $event"
      @update:catch-up="schedule.catchUp.value = $event"
      @update:catch-up-window="schedule.catchUpWindow.value = $event"
      @update:mode="schedule.mode.value = $event"
      @update:time="schedule.time.value = $event"
      @update:weekdays="schedule.weekdays.value = $event"
      @update:month-day="schedule.monthDay.value = $event"
      @update:interval="schedule.interval.value = $event"
      @update:interval-unit="schedule.intervalUnit.value = $event"
      v-model:open="schedule.open.value"
      :enabled="schedule.enabled.value"
      :cron="schedule.cron.value"
      :tz="schedule.tz.value"
      :catch-up="schedule.catchUp.value"
      :catch-up-window="schedule.catchUpWindow.value"
      :mode="schedule.mode.value"
      :time="schedule.time.value"
      :weekdays="schedule.weekdays.value"
      :month-day="schedule.monthDay.value"
      :interval="schedule.interval.value"
      :interval-unit="schedule.intervalUnit.value"
      :preview="schedule.preview.value"
      :saving="schedule.saving.value"
      :last-state="schedule.lastState.value"
      :tampered="!!editor.model.tampered"
      :fmt-time="fmtTime"
      @interval-unit-change="schedule.onIntervalUnitChange"
      @preview="schedule.runPreview"
      @save="schedule.save"
    />

    <PipelineRunDialog
      v-model="runner.runDialog.open"
      :name="runner.runDialog.name"
      :variables="runner.runDialog.variables"
      :loading="runner.starting.value"
      @confirm="runner.onRunConfirm"
    />

    <PipelineGateDialog
      :open="runState.gateDialogOpen.value"
      :info="runState.gate.value"
      :rows="runState.gateVarRows.value"
      :resolving="runState.gateResolving.value"
      @update:open="runState.gateDialogOpen.value = $event"
      @resolve="runner.resolveGate"
    />

    <PipelinePreflightDialog
      v-model:open="runner.preflightDialog.open"
      :result="runner.preflightDialog.result"
      :loading="runner.preflighting.value"
      :running="runState.running.value"
      @deep-check="runner.runPreflight(true)"
      @proceed="runner.proceedRun"
    />
  </div>
</template>

<script setup>
import { ElMessage } from 'element-plus'
import * as App from '@/api/app'
import { formatTime } from '../utils/formatTime'
import { scheduleTip } from '../utils/cronSchedule'
import PipelineCanvas from '../components/pipeline/PipelineCanvas.vue'
import PipelineConsole from '../components/pipeline/PipelineConsole.vue'
import PipelineInspector from '../components/pipeline/PipelineInspector.vue'
import PipelineRunDialog from '../components/pipeline/PipelineRunDialog.vue'
import PipelineListView from '../components/pipeline/PipelineListView.vue'
import PipelineHistoryPane from '../components/pipeline/PipelineHistoryPane.vue'
import PipelineEditorToolbar from '../components/pipeline/PipelineEditorToolbar.vue'
import PipelineRunBar from '../components/pipeline/PipelineRunBar.vue'
import PipelineGateDialog from '../components/pipeline/PipelineGateDialog.vue'
import PipelinePreflightDialog from '../components/pipeline/PipelinePreflightDialog.vue'
import PipelineReviewDrawer from '../components/pipeline/PipelineReviewDrawer.vue'
import PipelineScheduleDialog from '../components/pipeline/PipelineScheduleDialog.vue'
import PipelineYamlDialog from '../components/pipeline/PipelineYamlDialog.vue'
import { usePipelinePage } from '../composables/usePipelinePage'

const props = defineProps({ active: { type: Boolean, default: false } })

// 页面本身只做装配：数据与行为在 composable 里，渲染在组件里。
// 这里刻意不写任何业务判断，避免又长回两千行。
const page = usePipelinePage({ isActive: () => props.active })
const { mode, inspectorOpen, list, editor, runState, runner, schedule, showInspector } = page
// ref 解包：这个页面把 composable 当成单一对象持有，模板里手动 .value 太啰嗦也容易漏

/** 列表时间格式：到分钟即可，秒对运行列表没有意义 */
function fmtTime(s) {
  if (!s) return '—'
  const txt = formatTime(s)
  return txt === '—' ? txt : txt.slice(0, 16)
}

/**
 * 表格浮层里的调度摘要需要拿到当前行的预览数据
 * @param {object} row 流水线行
 * @returns {string}
 */
function onScheduleTip(row) {
  return scheduleTip(row, list.scheduleInfo.value[row?.id], fmtTime)
}

/**
 * 模板新建后直接进编辑
 * @param {object} tpl 模板
 */
async function onCreateFromTemplate(tpl) {
  await list.createFromTemplate(tpl, {
    onCreated: async (saved) => {
      await page.openRow({ id: saved.id }, true)
    },
  })
}

const { openRow, backToList, createPipeline, save, removePipeline, runRow, onSelect, toggleConsole, focusTask } = page
const { openHistory, openRunRow, openDefinitionFromReview } = page

/**
 * 复盘里「再跑一次」：先切到该流水线，再把新运行挂上
 * @param {object} run 新运行
 */
async function rerunFromReview(run) {
  if (!run?.id) return
  await page.openRow({ id: run.pipelineId }, true)
  runner.attach(run, { focusTask: true })
}

async function resumeFromHistory(row) {
  if (!row?.id) return
  try {
    const run = await App.ResumePipelineRun(row.id)
    if (run?.id) {
      await page.openRow({ id: run.pipelineId }, true)
      runner.attach(run, { focusTask: true })
      ElMessage.success('已从失败阶段续跑')
    }
  } catch (e) {
    ElMessage.error(e?.message || String(e) || '续跑失败')
  }
}

defineExpose({ openTarget: page.openTarget })
</script>

<style scoped>
.pl-page {
  height: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: transparent;
  color: var(--app-text);
}
.page-scroll {
  flex: 1;
  overflow: auto;
  padding: var(--app-space-panel-body);
}
.pl-list-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
.pl-list-tabs :deep(.el-tabs__content) {
  padding: 0;
}
.pl-list-tabs :deep(.el-tab-pane) {
  outline: none;
}
.pl-tpl-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 16px;
  text-align: left;
}
.pl-tpl-grid--dialog {
  margin: 0;
}
.pl-tpl-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px;
  border-radius: 10px;
  border: 1px solid var(--hairline, var(--app-border));
  background: transparent;
  cursor: pointer;
  color: inherit;
  text-align: left;
}
.pl-tpl-card:hover:not(:disabled) {
  border-color: color-mix(in oklch, var(--accent) 45%, var(--app-border));
}
.pl-tpl-card:disabled {
  opacity: 0.6;
  cursor: wait;
}
.pl-tpl-card strong {
  font-size: 13px;
  font-weight: 650;
}
.pl-tpl-card span {
  font-size: 12px;
  color: var(--muted);
  line-height: 1.45;
}
.pl-sleep-switch {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 2px 8px;
  border-radius: 6px;
  border: 1px solid var(--app-border);
  background: var(--app-panel-bg, transparent);
}
.pl-sleep-label {
  font-size: 12px;
  color: var(--app-text);
  white-space: nowrap;
  user-select: none;
}
.pl-main {
  flex: 1;
  min-height: 0;
  display: flex;
}
.pl-work {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
</style>
