// 定时调度编辑器：把「友好选项 ⇄ cron 表达式」的双向同步收进一个 composable。
//
// 这段逻辑的难点不是算 cron，而是**双向同步不能互相打架**：
// 选项变化要写回表达式、表达式回填要写入选项，中间一旦触发 watcher 就会反复覆盖。
// 原来的写法用一个 `scheduleSyncing` 裸变量当锁，散在视图里；这里把锁、防抖、
// 预演请求都关进来，视图只剩下 v-model 绑定。

import { ref, watch } from 'vue'
import { analyzeCron, clampInterval, cronFromOptions } from '../utils/cronSchedule'

/**
 * @param {{
 *   preview: (cron: string, tz: string) => Promise<object>,
 *   previewFailed: (e: unknown) => object,
 * }} deps 预演接口与失败兜底
 */
export function useScheduleEditor(deps) {
  const open = ref(false)
  const enabled = ref(false)
  const cron = ref('')
  const tz = ref('')
  const preview = ref(null)
  const saving = ref(false)
  const catchUp = ref('skip')
  const catchUpWindow = ref(1440)
  const lastState = ref(null)
  // 友好编辑器：不是每个人都会写 cron，按「频率 + 时间」拼出表达式
  const mode = ref('daily')
  const time = ref('03:00')
  const weekdays = ref([1])
  const monthDay = ref(1)
  const interval = ref(30)
  const intervalUnit = ref('minute')

  // 回填选项时抑制 watcher，避免把原始表达式「规范化」成另一条
  let syncing = false
  let previewTimer = null

  /**
   * 把表达式回填到友好选项
   * @param {string} raw cron
   */
  function applyCronToOptions(raw) {
    const info = analyzeCron(raw)
    syncing = true
    mode.value = info.mode
    if (info.time) time.value = info.time
    if (info.weekdays) weekdays.value = info.weekdays
    if (info.monthDay) monthDay.value = info.monthDay
    if (info.mode === 'interval') {
      if (info.minutes) {
        intervalUnit.value = 'minute'
        interval.value = info.minutes
      } else {
        intervalUnit.value = 'hour'
        interval.value = info.hours || 1
      }
    }
    syncing = false
  }

  /**
   * 按当前选项生成表达式（自定义模式直接用输入框的值）
   * @returns {string}
   */
  function currentCron() {
    return cronFromOptions({
      mode: mode.value,
      time: time.value,
      weekdays: weekdays.value,
      monthDay: monthDay.value,
      interval: interval.value,
      intervalUnit: intervalUnit.value,
      cron: cron.value,
    })
  }

  /**
   * 选项变化后重算表达式并刷新预览（防抖，避免连点数字时狂打后端）
   */
  function previewSoon() {
    clearTimeout(previewTimer)
    previewTimer = setTimeout(() => {
      if (enabled.value) runPreview()
    }, 250)
  }

  /**
   * 请求一次预演：返回接下来几次触发，或无效原因
   */
  async function runPreview() {
    const raw = cron.value.trim()
    if (!raw) {
      preview.value = null
      return
    }
    try {
      preview.value = await deps.preview(raw, tz.value.trim())
    } catch (e) {
      preview.value = deps.previewFailed(e)
    }
  }

  /**
   * 分钟换到小时时把超出范围的值收进 23，避免生成无效步长
   * @param {string} unit 新单位
   */
  function onIntervalUnitChange(unit) {
    interval.value = clampInterval(interval.value, unit)
  }

  /**
   * 打开弹窗：回填已保存的调度，并拉一次上次处理状态
   * @param {{schedule?: object}} model 编辑态流水线
   * @param {(() => Promise<object|null>)|null} loadLastState 读取上次调度状态
   */
  function openFor(model, loadLastState) {
    if (!model?.id) return
    enabled.value = !!model.schedule?.enabled
    // 保留上次填过的表达式：AI 改定义会把调度停用，但 cron 还在，人一键就能重开
    cron.value = model.schedule?.cron || cron.value || '0 3 * * *'
    tz.value = model.schedule?.timezone || ''
    catchUp.value = model.schedule?.catchUp || 'skip'
    catchUpWindow.value = model.schedule?.catchUpWindowMins || 1440
    preview.value = null
    lastState.value = null
    applyCronToOptions(cron.value)
    open.value = true
    if (loadLastState) {
      loadLastState()
        .then((st) => {
          lastState.value = st || null
        })
        .catch(() => {})
    }
    if (enabled.value) runPreview()
  }

  /** 关闭弹窗并取消挂起的预览 */
  function close() {
    open.value = false
    clearTimeout(previewTimer)
  }

  watch(
    [mode, time, weekdays, monthDay, interval, intervalUnit],
    () => {
      if (syncing || mode.value === 'custom') return
      const next = currentCron()
      if (next && next !== cron.value) {
        cron.value = next
        previewSoon()
      }
    },
    { deep: true, flush: 'sync' },
  )

  return {
    open,
    enabled,
    cron,
    tz,
    preview,
    saving,
    catchUp,
    catchUpWindow,
    lastState,
    mode,
    time,
    weekdays,
    monthDay,
    interval,
    intervalUnit,
    applyCronToOptions,
    currentCron,
    runPreview,
    previewSoon,
    onIntervalUnitChange,
    openFor,
    close,
    /** 释放防抖计时器（组件卸载时调用） */
    dispose() {
      clearTimeout(previewTimer)
    },
  }
}
