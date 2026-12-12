// 流水线页的装配层：把四个域串起来，并管理「列表 ⇄ 编辑」的切换与外部事件。
//
// 拆分的意义在这里体现：
//   list     —— 列表看到的东西（数据、筛选、模板）
//   editor   —— 正在改的草稿（结构操作、校验、保存）
//   runState —— 一次运行的状态机（唯一入口，不散落 ref）
//   runner   —— 启动/预检/卡点/YAML 的编排
// 视图只负责渲染与转发事件；跨域的判断（谁能开门、谁会清空谁）都在这一层写一次。

import { onUnmounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '@/api/app'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { friendlyError } from '../utils/errorMessage'
import { isRunLive, isRunSettled } from '../utils/pipelineRuns'
import { usePipelineList } from './usePipelineList'
import { usePipelineEditor } from './usePipelineEditor'
import { usePipelineRunState } from './usePipelineRunState'
import { usePipelineRunner } from './usePipelineRunner'
import { usePipelineSchedule } from './usePipelineSchedule'

/**
 * @param {{isActive: () => boolean}} deps 页面是否处于前台（v-show 常驻，需要区分）
 */
export function usePipelinePage(deps) {
  const mode = ref('list')
  const inspectorOpen = ref(true)

  /** 运行态：收尾时补拉快照、写历史、提示结果 */
  const runState = usePipelineRunState({
    onSettled: async (final) => {
      // 事件只带摘要，任务状态与日志要单独拉一次，
      // 否则控制台会停在「上一次轮询」的快照上，明明传完了还显示正在执行
      let full = final
      if (!Array.isArray(final.stages)) {
        try {
          const got = await App.GetPipelineRun(final.id)
          if (got?.id) {
            full = got
            if (runState.run.value?.id === got.id) runState.run.value = got
          }
        } catch {
          full = final
        }
      }
      await list.refreshRunSummaries()
      if (list.listTab.value === 'history' || mode.value === 'list') await list.reloadHistory()
      if (full.status === 'success') ElMessage.success('流水线运行成功')
      else if (full.status === 'failed') ElMessage.error(friendlyError(full.error, '流水线运行失败'))
      else if (full.status === 'cancelled') ElMessage.info(full.error || '运行已取消')
    },
    onWaiting: async (runId) => {
      // 卡点事件可能先于 pipeline:gate 到达：主动补拉一次卡点说明
      try {
        const hits = (await App.ListPipelineGates()) || []
        const hit = hits.find((g) => g.runId === runId)
        if (hit) runState.openGate(hit)
      } catch {
        /* 卡点说明拉不到时，事件里的 pipeline:gate 仍会补上 */
      }
    },
  })

  const editor = usePipelineEditor()
  const list = usePipelineList({ onRowOpen: (row) => openRow(row) })

  const runner = usePipelineRunner({
    runState,
    getModel: () => editor.model,
    onRunStarted: () => {
      // 运行开始：把选中挪到首个任务并展开配置面板
      editor.selected.value = { kind: 'task', si: 0, ti: 0 }
      inspectorOpen.value = true
    },
    onSettled: () => list.reloadHistory(),
    onYamlApplied: async (saved) => {
      await list.load()
      if (saved?.id) {
        await selectPipeline(saved.id, true)
        mode.value = 'edit'
      }
    },
  })
  runner.setPayloadGetter(() => editor.payload())

  const showInspector = () => inspectorOpen.value && editor.selected.value?.kind !== 'none'

  // ---- 导航：列表 ⇄ 编辑 ----

  /** 有没有未保存的改动需要拦一下（列表态一定不拦） */
  async function confirmLeaveEdit() {
    if (mode.value !== 'edit' || !editor.dirty.value) return true
    try {
      await ElMessageBox.confirm('当前流水线有未保存的修改，跳转将丢失这些修改，确定继续？', '未保存修改', {
        type: 'warning',
        confirmButtonText: '继续跳转',
        cancelButtonText: '留在当前页',
      })
      return true
    } catch {
      return false
    }
  }

  /**
   * 载入一条流水线到编辑器
   * @param {string} id 流水线 id
   * @param {boolean} keepRun 是否保留当前运行
   */
  async function selectPipeline(id, keepRun = false) {
    const ok = await editor.loadPipeline(id)
    if (!ok) return false
    if (!keepRun) {
      runState.clear()
      editor.selected.value = { kind: 'pipeline' }
    }
    return true
  }

  /**
   * 进入编辑并接管该流水线正在跑的运行
   * @param {string} pipelineId 流水线 id
   */
  async function attachRunningRun(pipelineId) {
    try {
      const runs = (await App.ListPipelineRuns(pipelineId, 5)) || []
      const live = runs.find((r) => isRunLive(r.status))
      if (!live) return
      runner.attach(await App.GetPipelineRun(live.id))
    } catch {
      /* 无运行记录时忽略 */
    }
  }

  /**
   * 列表行 → 编辑
   * @param {object} row 流水线行
   * @param {boolean} keepRun 是否保留当前运行
   */
  async function openRow(row, keepRun = false) {
    if (!row?.id) return
    const ok = await selectPipeline(row.id, keepRun)
    if (!ok) return
    mode.value = 'edit'
    if (!keepRun) await attachRunningRun(row.id)
  }

  /** 返回列表：有未保存改动先确认 */
  async function backToList() {
    if (editor.dirty.value) {
      try {
        await ElMessageBox.confirm('当前流水线有未保存的修改，确定离开？', '未保存修改', {
          type: 'warning',
          confirmButtonText: '离开',
          cancelButtonText: '继续编辑',
        })
      } catch {
        return
      }
    }
    runState.clear()
    list.listTab.value = 'pipelines'
    mode.value = 'list'
    await list.load()
  }

  /** 新建空白流水线 */
  function createPipeline() {
    editor.reset()
    runState.clear()
    inspectorOpen.value = true
    mode.value = 'edit'
  }
  /** 保存当前草稿 */
  async function save() {
    const saved = await editor.save()
    if (!saved) return
    await list.load()
    await selectPipeline(saved.id, true)
  }

  /** 编辑页删除：删完回列表 */
  async function removePipeline() {
    const removed = await editor.removeCurrent()
    if (!removed) return
    runState.clear()
    mode.value = 'list'
    await list.load()
  }

  /** 列表内运行：进入编辑并展示实时状态 */
  async function runRow(row) {
    await openRow(row)
    await runner.runNow()
  }

  // ---- 选中联动 ----

  /**
   * 画布选中
   * @param {object} node 节点
   */
  function onSelect(node) {
    editor.selected.value = node || { kind: 'pipeline' }
    inspectorOpen.value = true
    // 控制台已展开时，选中任务即切换到该任务输出
    if (runState.consoleOpen.value && node?.kind === 'task') {
      runState.consoleActive.value = `${node.si}:${node.ti}`
    }
  }

  /** 切换输出控制台 */
  function toggleConsole() {
    if (!runState.toggleConsole()) ElMessage.info('先运行流水线再查看输出')
  }

  /**
   * 控制台标签点击：同步画布选中
   * @param {{si: number, ti: number}} at 任务坐标
   */
  function focusTask({ si, ti }) {
    editor.selected.value = { kind: 'task', si, ti }
    inspectorOpen.value = true
  }

  // ---- 运行历史入口 ----

  /** 编辑页点「运行历史」：把这条流水线的名字填进检索框，当作筛选条件 */
  async function openHistory() {
    if (!(await confirmLeaveEdit())) return
    list.histText.value = editor.model.name || ''
    runState.stopPolling()
    runState.consoleOpen.value = false
    mode.value = 'list'
    list.listTab.value = 'history'
    await list.reloadHistory()
  }

  /** 复盘里「打开定义」：切到该流水线的编辑页 */
  async function openDefinitionFromReview() {
    const id = runner.reviewRun.value?.pipelineId
    if (!id) return
    runner.reviewOpen.value = false
    await selectPipeline(id, true)
    mode.value = 'edit'
  }

  /**
   * 历史行 → 编辑页挂上这次运行
   * @param {object} row 运行摘要
   */
  async function openRunRow(row) {
    try {
      if (row.pipelineId !== editor.model.id) await selectPipeline(row.pipelineId, true)
      mode.value = 'edit'
      list.listTab.value = 'pipelines'
      runner.attach(await App.GetPipelineRun(row.id))
    } catch (e) {
      ElMessage.error(friendlyError(e, '读取运行失败'))
    }
  }

  // ---- 外部事件 ----

  /** AI 经 MCP 改动流水线时同步刷新列表，不覆盖正在编辑的内容 */
  async function onPipelineChanged() {
    if (!deps.isActive()) return
    await list.load()
    if (mode.value !== 'edit' || !editor.model.id) return
    const latest = list.pipelines.value.find((p) => p.id === editor.model.id)
    if (!latest) {
      ElMessage.warning('当前流水线已被删除，已退回列表')
      runState.clear()
      editor.reset()
      mode.value = 'list'
      return
    }
    // AI 改过流水线会关闭「允许 AI 运行」，编辑面板必须跟真实状态一致，
    // 避免看着是开启其实已关闭
    if (!!latest.allowAIRun !== !!editor.model.allowAIRun) {
      editor.model.allowAIRun = !!latest.allowAIRun
      ElMessage.warning('该流水线已被改动，「允许 AI 运行」已自动关闭，需要时请重新开启')
    }
  }

  /**
   * pipeline:run 事件：列表摘要 + 当前运行状态条
   * @param {object} run 运行摘要
   */
  async function onPipelineRun(run) {
    if (!run?.id) return
    list.applyRunSummary(run)
    const cur = runState.run.value
    if (cur?.id !== run.id) return
    const wentSettled = await runState.applyEvent(run)
    if (wentSettled) return
    // 事件驱动的运行（例如 AI 触发）也需要跟读输出
    if (isRunLive(run.status)) runner.ensurePolling()
  }

  /**
   * pipeline:log 事件：任务输出增量
   * @param {object} ev 日志事件
   */
  function onPipelineLog(ev) {
    runState.applyLog(ev)
  }

  /**
   * pipeline:gate 事件：人工卡点
   * @param {object} info 卡点信息
   */
  function onPipelineGate(info) {
    runState.openGate(info)
  }

  /** 窗口从后台回到前台时补一次摘要：后台被冻结期间的事件可能没执行 */
  function onVisibilityChange() {
    if (document.visibilityState === 'visible') list.refreshRunSummaries()
  }

  // 事件监听在 setup 阶段就注册，不等 onMounted：
  // 组件用 v-show 常驻，早点订阅才能接住首次渲染前发生的运行事件
  const offChanged = EventsOn('pipeline:changed', onPipelineChanged)
  const offRun = EventsOn('pipeline:run', onPipelineRun)
  const offLog = EventsOn('pipeline:log', onPipelineLog)
  const offGate = EventsOn('pipeline:gate', onPipelineGate)
  document.addEventListener('visibilitychange', onVisibilityChange)

  const schedule = usePipelineSchedule(
    () => editor.model,
    async () => {
      await list.load()
      // 保存后 model.schedule 已就地更新，但要保证 baseline 与之对齐，避免误报「未保存」
      editor.markBaseline()
    },
  )

  watch(
    () => deps.isActive(),
    async (v) => {
      if (!v) {
        runState.stopPolling()
        return
      }
      await list.load()
      // 编辑中的流水线被外部删除时退回列表
      if (mode.value === 'edit' && editor.model.id && !list.pipelines.value.some((p) => p.id === editor.model.id)) {
        mode.value = 'list'
        editor.reset()
        return
      }
      // 回到本页时若该流水线正在跑（例如 AI 触发），接管实时状态
      if (mode.value === 'edit' && editor.model.id && !runState.run.value) await attachRunningRun(editor.model.id)
    },
    { immediate: true },
  )

  // 运行记录被清空（收起状态条/切换流水线）时同步收起控制台
  watch(runState.run, (run) => {
    if (!run) runState.consoleOpen.value = false
  })

  onUnmounted(() => {
    runState.stopPolling()
    schedule.dispose()
    document.removeEventListener('visibilitychange', onVisibilityChange)
    for (const off of [offChanged, offRun, offLog, offGate]) {
      if (typeof off === 'function') off()
    }
  })

  /**
   * 概览跳转入口：runId 直接展开该次运行；只有 pipelineId 时打开流水线编辑页
   * @param {{runId?: string, pipelineId?: string}} target 跳转目标
   */
  async function openTarget(target) {
    const runId = target?.runId || ''
    const pipelineId = target?.pipelineId || ''
    if (!runId && !pipelineId) return
    if (!(await confirmLeaveEdit())) return
    try {
      if (runId) {
        const run = await App.GetPipelineRun(runId)
        if (!run?.id) throw new Error('运行记录不存在')
        // 历史运行可能属于别的流水线：先切过去，再挂上运行详情
        if (run.pipelineId) {
          await selectPipeline(run.pipelineId, true)
          mode.value = 'edit'
        }
        runner.attach(run)
        editor.selected.value = { kind: 'pipeline' }
        inspectorOpen.value = true
        return
      }
      mode.value = 'list'
      await list.load()
      await openRow({ id: pipelineId })
    } catch (e) {
      ElMessage.error(friendlyError(e, '跳转失败'))
    }
  }

  return {
    mode,
    inspectorOpen,
    showInspector,
    list,
    editor,
    runState,
    runner,
    schedule,
    openRow,
    backToList,
    createPipeline,
    save,
    removePipeline,
    runRow,
    onSelect,
    toggleConsole,
    focusTask,
    openHistory,
    openRunRow,
    openDefinitionFromReview,
    confirmLeaveEdit,
    openTarget,
    isRunSettled,
  }
}
