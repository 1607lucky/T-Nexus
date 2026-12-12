// 运行域：启动、预检、卡点、实时事件接线、YAML 导入导出。
//
// 这里只做「编排」：状态本身在 usePipelineRunState（状态机），
// 纯规则在 utils/pipelineRuns。这样「事件来了该干什么」这件事
// 只有一条路径，不会出现轮询和事件各写一半。
//
// 启动流程特意分两步：
//   runNow()   —— 快速预检，有问题就停在检查弹窗
//   proceedRun() —— 用**已保存的定义**弹变量确认（编辑中未保存的值不能悄悄带进运行）

import { computed, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import * as App from '@/api/app'
import { friendlyError } from '../utils/errorMessage'
import { collectGateVars, isRunLive } from '../utils/pipelineRuns'
import { draftYamlFromPayload } from '../utils/pipelineYaml'

/**
 * @param {{
 *   runState: ReturnType<typeof import('./usePipelineRunState').usePipelineRunState>,
 *   getModel: () => object,
 *   onRunStarted?: () => void,
 *   onSettled?: (run: object) => Promise<void>|void,
 *   onYamlApplied?: (saved: object) => Promise<void>|void,
 * }} deps
 */
export function usePipelineRunner(deps) {
  const { runState } = deps
  const starting = ref(false)
  /** 运行前检查结果：error 级问题会阻止启动 */
  const preflighting = ref(false)
  const preflightDialog = reactive({ open: false, result: null })
  /** 运行前弹窗：有环境变量的流水线先让人确认本次取值（只影响本次运行） */
  const runDialog = reactive({ open: false, name: '', variables: [], loading: false, id: '' })
  /** YAML 导入 / 导出 */
  const yamlOpen = ref(false)
  const yamlText = ref('')
  const yamlSaving = ref(false)
  /** 失败复盘 */
  const reviewOpen = ref(false)
  const reviewLoading = ref(false)
  const reviewRerunning = ref(false)
  const reviewRun = ref(null)

  const running = computed(() => runState.running.value)

  /**
   * 拉一次完整快照（含输出）。运行结束时统一走状态机收尾，避免重复提示
   */
  async function pullSnapshot() {
    const cur = runState.run.value
    if (!cur?.id) return
    const next = await App.GetPipelineRun(cur.id)
    await runState.applySnapshot(next)
  }

  /** 启动轮询：任务输出由事件推送，轮询只做兜底 */
  function ensurePolling() {
    if (runState.isPolling()) return
    runState.startPolling(pullSnapshot)
  }

  /**
   * 接一条运行（列表运行 / 重跑 / 跳转都用这里）
   * @param {object} run 运行快照
   * @param {{focusTask?: boolean}} [o] 选项
   */
  function attach(run, o = {}) {
    runState.begin(run)
    if (isRunLive(run?.status)) ensurePolling()
    else runState.stopPolling()
    if (o.focusTask) deps.onRunStarted?.()
  }

  /**
   * 运行前检查（弹窗版）
   * @param {boolean} deep 是否拨测端口与 Bucket
   */
  async function runPreflight(deep) {
    const id = deps.getModel()?.id
    if (!id) return
    preflighting.value = true
    preflightDialog.open = true
    preflightDialog.result = null
    try {
      preflightDialog.result = await App.PreflightPipeline(id, !!deep)
    } catch (e) {
      ElMessage.error(friendlyError(e, '运行前检查失败'))
      preflightDialog.open = false
    } finally {
      preflighting.value = false
    }
  }

  /**
   * 点「运行」先快速预检：配置/路径有问题就别启动，避免跑到一半才失败。
   * 预检接口自身异常不阻断，后端启动时还会再做一次同样的静态检查。
   */
  async function runNow() {
    const id = deps.getModel()?.id
    if (!id) return
    let pf = null
    try {
      pf = await App.PreflightPipeline(id, false)
    } catch (e) {
      console.warn('preflight failed', e)
    }
    if (pf && pf.ok === false) {
      preflightDialog.result = pf
      preflightDialog.open = true
      return
    }
    await proceedRun()
  }

  /**
   * 用已保存的定义继续：有变量就先弹确认，没有则直接跑
   */
  async function proceedRun() {
    preflightDialog.open = false
    const model = deps.getModel()
    if (!model?.id) return
    let saved = null
    try {
      saved = await App.GetPipeline(model.id)
    } catch (e) {
      ElMessage.error(friendlyError(e, '读取流水线失败'))
      return
    }
    const vars = Object.entries(saved?.variables || {})
    if (!vars.length) {
      await startRun(model.id, null)
      return
    }
    const notes = saved?.variableNotes || {}
    runDialog.id = model.id
    runDialog.name = saved.name || model.name
    runDialog.variables = vars.map(([key, value]) => ({ key, value, note: notes[key] || '' }))
    runDialog.open = true
  }

  /**
   * 变量确认弹窗回调
   * @param {Record<string, string>} overrides 本次覆盖
   */
  async function onRunConfirm(overrides) {
    runDialog.open = false
    await startRun(runDialog.id || deps.getModel()?.id, overrides)
  }

  /**
   * 真正发起运行
   * @param {string} id 流水线 id
   * @param {Record<string, string>|null} overrides 本次覆盖
   */
  async function startRun(id, overrides) {
    if (!id) return
    starting.value = true
    try {
      const hasOverrides = overrides && Object.keys(overrides).length > 0
      const run = hasOverrides ? await App.RunPipelineWithVars(id, overrides) : await App.RunPipeline(id)
      attach(run, { focusTask: true })
    } catch (e) {
      ElMessage.error(friendlyError(e, '启动失败'))
    } finally {
      starting.value = false
    }
  }

  /** 请求停止当前运行 */
  async function cancelRun() {
    const run = runState.run.value
    if (!run) return
    try {
      await App.CancelPipelineRun(run.id)
      ElMessage.success('已请求停止')
    } catch (e) {
      ElMessage.error(friendlyError(e, '取消失败'))
    }
  }

  /**
   * 处理卡点：校验必填、提交、按结果收尾
   * @param {boolean} allow 是否放行
   */
  async function resolveGate(allow) {
    const runId = runState.gate.value?.runId || runState.run.value?.id
    if (!runId) return
    const { vars, missing } = collectGateVars(runState.gateVarRows.value)
    if (allow && missing) {
      ElMessage.warning(`请填写「${missing.label || missing.key}」后再继续`)
      return
    }
    runState.gateResolving.value = true
    try {
      await App.ResolvePipelineGate(runId, allow, allow ? '' : '人工拒绝继续', allow ? vars : {})
      ElMessage.success(allow ? '已继续运行' : '已拒绝，流水线将失败结束')
      runState.gateDialogOpen.value = false
      if (!allow) runState.closeGate()
    } catch (e) {
      ElMessage.error(friendlyError(e, '处理卡点失败'))
    } finally {
      runState.gateResolving.value = false
    }
  }

  /** 打开失败复盘 */
  async function openReview(row) {
    reviewOpen.value = true
    reviewLoading.value = true
    reviewRun.value = null
    try {
      reviewRun.value = await App.GetPipelineRun(row.id)
    } catch (e) {
      ElMessage.error(friendlyError(e, '读取运行失败'))
      reviewOpen.value = false
    } finally {
      reviewLoading.value = false
    }
  }

  /**
   * 复盘里「再跑一次」
   * @param {{onAttach: (run: object, o?: object) => Promise<void>|void}} o 由装配层提供，负责切到该流水线
   */
  async function rerunFromReview(o) {
    const id = reviewRun.value?.pipelineId
    if (!id) return
    reviewRerunning.value = true
    try {
      const run = await App.RunPipeline(id)
      reviewOpen.value = false
      ElMessage.success('已重新触发运行')
      await o.onAttach(run)
    } catch (e) {
      ElMessage.error(friendlyError(e, '再跑失败'))
    } finally {
      reviewRerunning.value = false
    }
  }

  /** 由装配层注入「取当前草稿保存载荷」。放在函数之前，避免调用时还是空实现 */
  let editorPayload = () => ({})
  function setPayloadGetter(fn) {
    editorPayload = fn
  }

  /** 打开 YAML 弹窗：已保存的取后端导出，新建的按草稿拼 */
  async function openYaml() {
    const model = deps.getModel()
    yamlOpen.value = true
    yamlText.value = ''
    if (model?.id) {
      try {
        yamlText.value = await App.GetPipelineYAML(model.id)
      } catch (e) {
        ElMessage.error(friendlyError(e, '导出失败'))
      }
      return
    }
    yamlText.value = draftYamlFromPayload(editorPayload())
  }

  /** 从后端重新导出当前流水线的 YAML（弹窗里手动触发） */
  async function exportYaml() {
    const model = deps.getModel()
    if (!model?.id) return
    try {
      yamlText.value = await App.GetPipelineYAML(model.id)
    } catch (e) {
      ElMessage.error(friendlyError(e, '导出失败'))
    }
  }

  /** 应用 YAML：整体覆盖当前流水线 */
  async function applyYaml() {
    yamlSaving.value = true
    try {
      const saved = await App.SavePipelineYAML(yamlText.value, deps.getModel()?.id)
      ElMessage.success('YAML 已应用')
      yamlOpen.value = false
      if (deps.onYamlApplied) await deps.onYamlApplied(saved)
    } catch (e) {
      ElMessage.error(friendlyError(e, 'YAML 应用失败'))
    } finally {
      yamlSaving.value = false
    }
  }

  return {
    starting,
    running,
    preflighting,
    preflightDialog,
    runDialog,
    yamlOpen,
    yamlText,
    yamlSaving,
    reviewOpen,
    reviewLoading,
    reviewRerunning,
    reviewRun,
    ensurePolling,
    pullSnapshot,
    attach,
    runPreflight,
    runNow,
    proceedRun,
    onRunConfirm,
    startRun,
    cancelRun,
    resolveGate,
    openReview,
    openYaml,
    exportYaml,
    applyYaml,
    rerunFromReview,
    setPayloadGetter,
  }
}
