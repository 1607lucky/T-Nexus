import { reactive } from 'vue'

/** 拖拽可能落在按钮/输入框上：这些位置不该起拖 */
const NO_DRAG_SELECTOR = 'button, .el-button, .el-dropdown, input, textarea'

/**
 * 画布拖拽状态机：阶段与任务两种拖拽共用一套 drag / drop 记录。
 *
 * 从 PipelineCanvas 抽出来的原因：拖拽里有不少「阻止冒泡 / 只清自己的高亮 /
 * 落在相同位置不触发移动」的细节，和模板搅在一起时很难确认有没有漏。
 * 现在状态与判定在这里，画布只负责把 DOM 事件转进来。
 *
 * @param {object} options
 * @param {() => boolean} options.isReadonly 只读时不允许起拖
 * @param {() => Array<object>} options.stages 当前阶段（用于计算「拖到阶段末尾」）
 * @param {(from: object, to: object) => void} options.onMoveStage 阶段换位
 * @param {(from: object, to: object) => void} options.onMoveTask 任务换位
 * @returns {object} 拖拽状态与事件处理
 */
export function useCanvasDrag({ isReadonly, stages, onMoveStage, onMoveTask }) {
  const drag = reactive({ kind: '', si: null, ti: null })
  const drop = reactive({ kind: '', si: null, ti: null })

  /** 清空全部拖拽状态 */
  function reset() {
    drag.kind = ''
    drag.si = null
    drag.ti = null
    drop.kind = ''
    drop.si = null
    drop.ti = null
  }

  /**
   * 事件起点是否落在不该起拖的元素上（按钮、输入框、下拉）
   * @param {DragEvent} event 事件
   * @returns {boolean} 是否该阻止
   */
  function noDragTarget(event) {
    const el = event?.target
    if (!el?.closest) return false
    return !!el.closest(NO_DRAG_SELECTOR)
  }

  /**
   * 统一的起拖判定：只读或落在交互控件上则阻止默认行为
   * @param {DragEvent} event 事件
   * @param {string} kind stage / task
   * @param {{ si: number, ti?: number }} at 起点坐标
   * @returns {boolean} 是否真的开始拖拽
   */
  function beginDrag(event, kind, at) {
    if (isReadonly() || noDragTarget(event)) {
      event?.preventDefault?.()
      return false
    }
    drag.kind = kind
    drag.si = at.si
    drag.ti = at.ti ?? null
    try {
      event.dataTransfer.effectAllowed = 'move'
      event.dataTransfer.setData('text/plain', kind === 'stage' ? `stage:${at.si}` : `task:${at.si}:${at.ti}`)
    } catch {
      /* 某些环境不给 dataTransfer，拖拽仍可用（内部状态已经记下起点） */
    }
    return true
  }

  /**
   * 阶段 header 开始拖动
   * @param {number} si 阶段下标
   * @param {DragEvent} event 事件
   */
  function onStageDragStart(si, event) {
    beginDrag(event, 'stage', { si })
  }

  /**
   * 阶段悬停：只有正在拖阶段时才点亮
   * @param {number} si 阶段下标
   * @param {DragEvent} event 事件
   */
  function onStageDragOver(si, event) {
    if (drag.kind !== 'stage') return
    event.dataTransfer.dropEffect = 'move'
    drop.kind = 'stage'
    drop.si = si
  }

  /**
   * 落在阶段上：拖任务就追加到该阶段末尾，拖阶段就换位
   * @param {number} si 目标阶段下标
   */
  function onStageDrop(si) {
    if (drag.kind === 'task') {
      const from = { si: drag.si, ti: drag.ti }
      const len = stages()[si]?.tasks?.length || 0
      reset()
      if (from.si == null || from.ti == null) return
      // 已经是该阶段最后一个任务：位置没变，不发事件
      if (from.si === si && from.ti === len - 1) return
      onMoveTask(from, { si, ti: len })
      return
    }
    if (drag.kind !== 'stage') return
    const from = drag.si
    reset()
    if (from == null || from === si) return
    onMoveStage({ si: from }, { si })
  }

  /**
   * 任务开始拖动
   * @param {number} si 阶段下标
   * @param {number} ti 任务下标
   * @param {DragEvent} event 事件
   */
  function onTaskDragStart(si, ti, event) {
    beginDrag(event, 'task', { si, ti })
  }

  /**
   * 任务悬停：阻止冒泡，否则外层阶段的 become drop 目标
   * @param {number} si 阶段下标
   * @param {number} ti 任务下标
   * @param {DragEvent} event 事件
   */
  function onTaskDragOver(si, ti, event) {
    if (drag.kind !== 'task') return
    event.stopPropagation()
    event.dataTransfer.dropEffect = 'move'
    drop.kind = 'task'
    drop.si = si
    drop.ti = ti
  }

  /**
   * 离开任务：只有真正离开该元素（而不是移到其子元素）才清高亮
   * @param {number} si 阶段下标
   * @param {number} ti 任务下标
   * @param {DragEvent} event 事件
   */
  function onTaskDragLeave(si, ti, event) {
    if (drag.kind !== 'task') return
    const related = event.relatedTarget
    if (related && event.currentTarget?.contains?.(related)) return
    if (drop.kind === 'task' && drop.si === si && drop.ti === ti) {
      drop.kind = ''
      drop.si = null
      drop.ti = null
    }
  }

  /**
   * 落在任务上：与起点相同则忽略
   * @param {number} si 阶段下标
   * @param {number} ti 任务下标
   * @param {DragEvent} event 事件
   */
  function onTaskDrop(si, ti, event) {
    if (drag.kind !== 'task') return
    event.stopPropagation()
    const from = { si: drag.si, ti: drag.ti }
    const fromKind = drag.kind
    reset()
    if (fromKind !== 'task' || from.si == null || from.ti == null) return
    if (from.si === si && from.ti === ti) return
    onMoveTask(from, { si, ti })
  }

  return {
    drag,
    drop,
    reset,
    onStageDragStart,
    onStageDragOver,
    onStageDrop,
    onTaskDragStart,
    onTaskDragOver,
    onTaskDragLeave,
    onTaskDrop,
  }
}
