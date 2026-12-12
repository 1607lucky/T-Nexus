// 编辑页运行态：把「当前运行」收进一个受控的状态机。
//
// 之前这些散在视图里：currentRun / gateInfo / consoleOpen / pollTimer /
// settledNotified 五个独立变量，事件回调、轮询、卡点、收起各改一半，
// 于是出现「卡点已经处理完但状态条还亮着」「终态提示弹两遍」这类问题。
//
// 这里把状态变化收成**唯一入口**：
//   begin(run) → applySnapshot / applyEvent / applyLog / openGate → settle → clear
// 视图只负责渲染，不再自己判断「该不该停轮询」。

import { computed, ref, shallowRef } from 'vue'
import { applyLogChunk, gateVarRowsFrom, isRunLive, isRunSettled } from '../utils/pipelineRuns'

/**
 * @param {{
 *   onSettled?: (run: object) => Promise<void>|void,
 *   onWaiting?: (runId: string) => Promise<void>|void,
 * }} [opts]
 */
export function usePipelineRunState(opts = {}) {
  /** 当前运行快照（含 stages / tasks 输出） */
  const run = shallowRef(null)
  /** 人工卡点信息 */
  const gate = ref(null)
  const gateDialogOpen = ref(false)
  const gateResolving = ref(false)
  const gateVarRows = ref([])
  /** 执行输出控制台 */
  const consoleOpen = ref(false)
  const consoleActive = ref('all')
  const consoleHeight = ref(208)

  // 已提示过的运行 id：事件与轮询都会走到终态，必须去重
  const settled = new Set()
  let pollTimer = null

  const running = computed(() => isRunLive(run.value?.status))

  /**
   * 启动轮询（幂等）。轮询只做兜底，日志靠事件推送。
   * @param {() => Promise<void>} fn 拉取一次快照
   * @param {number} [intervalMs] 间隔
   */
  function startPolling(fn, intervalMs = 2000) {
    stopPolling()
    pollTimer = setInterval(async () => {
      if (!run.value) {
        stopPolling()
        return
      }
      try {
        await fn()
      } catch {
        stopPolling()
      }
    }, intervalMs)
  }

  /** 停止轮询 */
  function stopPolling() {
    if (pollTimer) {
      clearInterval(pollTimer)
      pollTimer = null
    }
  }

  /** 是否正在轮询（事件流密集时不要反复重置计时器） */
  function isPolling() {
    return !!pollTimer
  }

  /**
   * 接管一次运行：展开控制台并回到「全部」输出
   * @param {object} next 运行快照
   */
  function begin(next) {
    run.value = next || null
    if (!next) return
    consoleOpen.value = true
    consoleActive.value = 'all'
  }

  /**
   * 整份快照覆盖（轮询 / 手动拉取）
   * @param {object} next 运行快照
   * @returns {Promise<boolean>} 是否从活跃进到了终态
   */
  async function applySnapshot(next) {
    const prev = run.value?.status
    run.value = next
    if (isRunSettled(next?.status) && !isRunSettled(prev)) {
      await settle(next)
      return true
    }
    return false
  }

  /**
   * 应用 pipeline:run 事件（轻量摘要）。
   * 摘要只覆盖状态字段，保留已有 tasks 输出，控制台不会被清空。
   * @param {object} ev 运行摘要
   * @returns {Promise<boolean>} 是否进到了终态
   */
  async function applyEvent(ev) {
    if (!ev?.id) return false
    const cur = run.value
    if (cur?.id !== ev.id) return false
    const prev = cur.status
    run.value = { ...cur, ...ev }
    if (ev.status === 'waiting') {
      // 卡点事件可能先于 pipeline:gate 到达：由调用方主动补拉一次
      if (opts.onWaiting) await opts.onWaiting(ev.id)
      // 只有真拿到卡点说明才弹窗，否则会出现「阶段 — / 任务 —」的空弹窗
      if (gate.value?.runId === ev.id) gateDialogOpen.value = true
    }
    if (isRunSettled(ev.status)) {
      closeGate()
      if (!isRunSettled(prev)) {
        await settle(ev)
        return true
      }
    }
    return false
  }

  /**
   * 应用 pipeline:log 增量
   * @param {object} ev 日志事件
   * @returns {boolean} 是否命中当前运行
   */
  function applyLog(ev) {
    const next = applyLogChunk(run.value, ev)
    if (!next) return false
    run.value = next
    return true
  }

  /**
   * 打开卡点弹窗
   * @param {object} info pipeline:gate 事件
   * @returns {boolean} 是否属于当前正在看的运行
   */
  function openGate(info) {
    if (!info?.runId) return false
    gate.value = info
    gateVarRows.value = gateVarRowsFrom(info)
    const mine = !run.value || run.value.id === info.runId
    if (mine) gateDialogOpen.value = true
    return mine
  }

  /** 关掉卡点弹窗并清空变量行 */
  function closeGate() {
    gateDialogOpen.value = false
    gate.value = null
    gateVarRows.value = []
  }

  /**
   * 统一收尾：停轮询、按运行 id 去重后回调
   * @param {object} final 终态运行
   */
  async function settle(final) {
    stopPolling()
    if (!final?.id || settled.has(final.id)) return
    settled.add(final.id)
    if (opts.onSettled) await opts.onSettled(final)
  }

  /** 收起状态条：清空运行，同时收起控制台 */
  function clear() {
    stopPolling()
    run.value = null
    consoleOpen.value = false
    closeGate()
  }

  /**
   * 展开控制台并定位到某个任务
   * @param {{si: number, ti: number}} at 任务坐标
   */
  function openOutputAt({ si, ti }) {
    consoleOpen.value = true
    consoleActive.value = `${si}:${ti}`
  }

  /** 切换「输出」按钮 */
  function toggleConsole() {
    if (!run.value) return false
    consoleOpen.value = !consoleOpen.value
    return true
  }

  return {
    run,
    gate,
    gateDialogOpen,
    gateResolving,
    gateVarRows,
    consoleOpen,
    consoleActive,
    consoleHeight,
    running,
    startPolling,
    stopPolling,
    isPolling,
    begin,
    applySnapshot,
    applyEvent,
    applyLog,
    openGate,
    closeGate,
    settle,
    clear,
    openOutputAt,
    toggleConsole,
  }
}
