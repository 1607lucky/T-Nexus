// 编辑域：草稿模型、画布选择、结构增删改、保存与删除。
//
// 这一域只认「编辑态」：一个 model 草稿 + baseline 快照。
// 未保存检测不是逐字段比对，而是拿保存载荷的 JSON 比 baseline——
// 因为「改完又改回去」不该算脏，而逐字段比对会漏掉新增/删除的任务。
//
// 结构操作（加阶段、复制、挪任务）都收敛到这里，
// 好处是选中态跟着结构走：删了正在看的任务，选中必须回到阶段而不是悬空。

import { computed, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '@/api/app'
import { friendlyError } from '../utils/errorMessage'
import {
  cloneStage,
  cloneTask,
  emptyPipeline,
  emptyStage,
  emptyTask,
  moveItem,
  moveTask,
  toEditorModel,
  toSavePayload,
} from '../utils/pipelineModel'
import { validatePipeline } from '../utils/pipelineValidation'

export function usePipelineEditor() {
  const model = reactive(emptyPipeline())
  /** 保存载荷快照，用于「是否未保存」 */
  const baseline = ref('')
  /** 画布/面板选中的节点 */
  const selected = ref({ kind: 'pipeline' })
  const saving = ref(false)

  const dirty = computed(() => {
    if (!model.id) return true
    return JSON.stringify(toSavePayload(model)) !== baseline.value
  })

  /**
   * 覆盖草稿（整对象替换，避免残留上一份流水线的字段）
   * @param {object} next 编辑态模型
   */
  function applyModel(next) {
    Object.assign(model, next)
  }

  /** 把当前草稿记为已保存状态 */
  function markBaseline() {
    baseline.value = JSON.stringify(toSavePayload(model))
  }

  /** 重置成一份空白草稿 */
  function reset() {
    applyModel(emptyPipeline())
    baseline.value = ''
    selected.value = { kind: 'pipeline' }
  }

  /**
   * 载入一条流水线
   * @param {string} id 流水线 id
   * @returns {Promise<boolean>} 是否成功
   */
  async function loadPipeline(id) {
    if (!id) return false
    try {
      const p = await App.GetPipeline(id)
      applyModel(toEditorModel(p))
      markBaseline()
      return true
    } catch (e) {
      ElMessage.error(friendlyError(e, '读取失败'))
      return false
    }
  }

  /**
   * 保存：先本地校验并定位问题；
   * @returns {Promise<object|null>} 保存后的流水线，失败为 null
   */
  async function save() {
    const issue = validatePipeline(model)
    if (issue) {
      ElMessage.warning(issue.msg)
      selected.value = issue.focus
      return null
    }
    saving.value = true
    try {
      const saved = await App.SavePipeline(toSavePayload(model))
      ElMessage.success('已保存')
      applyModel(toEditorModel(saved))
      markBaseline()
      return saved
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
      return null
    } finally {
      saving.value = false
    }
  }

  /**
   * 删除当前流水线（编辑页入口）
   * @returns {Promise<boolean>} 是否已删除
   */
  async function removeCurrent() {
    if (!model.id) return false
    try {
      await ElMessageBox.confirm(`确定删除流水线「${model.name}」？`, '删除流水线', {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消',
      })
    } catch {
      return false
    }
    try {
      await App.DeletePipeline(model.id)
      ElMessage.success('已删除')
    } catch (e) {
      ElMessage.error(friendlyError(e, '删除失败'))
      return false
    }
    reset()
    return true
  }

  /** 导出当前草稿的保存载荷 */
  function payload() {
    return toSavePayload(model)
  }

  // ---- 结构操作：选中态跟着结构走 ----

  /**
   * 在指定位置插入阶段
   * @param {number} index 插入位置
   */
  function addStage(index) {
    model.stages.splice(index, 0, emptyStage(index))
    selected.value = { kind: 'stage', si: index }
  }

  /**
   * 拖动重排阶段
   * @param {number} from 源位置
   * @param {number} to 目标位置
   */
  function moveStage(from, to) {
    if (from === to) return
    const [item] = model.stages.splice(from, 1)
    model.stages.splice(to, 0, item)
    if (selected.value.kind === 'stage' && selected.value.si != null) {
      selected.value = { kind: 'stage', si: to }
    } else if (selected.value.kind === 'task' && selected.value.si === from) {
      selected.value = { kind: 'task', si: to, ti: selected.value.ti }
    }
  }

  /**
   * 上移/下移阶段
   * @param {number} si 阶段位置
   * @param {number} delta 位移
   */
  function shiftStage(si, delta) {
    if (!moveItem(model.stages, si, delta)) return
    if (selected.value.kind === 'stage' && selected.value.si === si) {
      selected.value = { kind: 'stage', si: si + delta }
    } else if (selected.value.kind === 'task' && selected.value.si === si) {
      selected.value = { kind: 'task', si: si + delta, ti: selected.value.ti }
    }
  }

  /**
   * 删除阶段（至少保留一个）
   * @param {number} si 阶段位置
   */
  async function removeStage(si) {
    if (model.stages.length <= 1) return
    try {
      await ElMessageBox.confirm(`确定删除阶段「${model.stages[si]?.name || si + 1}」？`, '删除阶段', {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消',
      })
    } catch {
      return
    }
    model.stages.splice(si, 1)
    selected.value = { kind: 'pipeline' }
  }

  /**
   * 选中阶段
   * @param {number} si 阶段位置
   */
  function selectStage(si) {
    selected.value = { kind: 'stage', si }
  }

  /**
   * 复制阶段到其后
   * @param {number} si 阶段位置
   */
  function copyStage(si) {
    const stage = model.stages[si]
    if (!stage) return
    model.stages.splice(si + 1, 0, cloneStage(stage, si + 1))
    selected.value = { kind: 'stage', si: si + 1 }
  }

  /**
   * 新增任务
   * @param {number} si 阶段位置
   * @param {number|null} index 插入位置（空=末尾）
   * @param {string} type 任务类型
   */
  function addTask(si, index, type) {
    const stage = model.stages[si]
    if (!stage) return
    const at = index == null ? stage.tasks.length : index
    stage.tasks.splice(at, 0, emptyTask(type))
    selected.value = { kind: 'task', si, ti: at }
  }

  /**
   * 删除任务（每阶段至少保留一个）
   * @param {number} si 阶段位置
   * @param {number} ti 任务位置
   */
  function removeTask(si, ti) {
    const stage = model.stages[si]
    if (!stage || stage.tasks.length <= 1) {
      ElMessage.warning('每个阶段至少保留一个任务')
      return
    }
    stage.tasks.splice(ti, 1)
    if (selected.value.kind === 'task' && selected.value.si === si) {
      selected.value = { kind: 'stage', si }
    }
  }

  /**
   * 拖动重排任务（可跨阶段）
   * @param {number} fromSi 源阶段
   * @param {number} fromTi 源任务
   * @param {number} toSi 目标阶段
   * @param {number} toTi 目标任务
   */
  function moveTaskAt(fromSi, fromTi, toSi, toTi) {
    const at = moveTask(model.stages, fromSi, fromTi, toSi, toTi)
    if (at) selected.value = { kind: 'task', si: at.si, ti: at.ti }
  }

  /**
   * 复制任务到其后
   * @param {number} si 阶段位置
   * @param {number} ti 任务位置
   */
  function copyTask(si, ti) {
    const stage = model.stages[si]
    const task = stage?.tasks?.[ti]
    if (!task) return
    stage.tasks.splice(ti + 1, 0, cloneTask(task))
    selected.value = { kind: 'task', si, ti: ti + 1 }
  }

  return {
    model,
    baseline,
    selected,
    saving,
    dirty,
    applyModel,
    markBaseline,
    reset,
    loadPipeline,
    save,
    removeCurrent,
    payload,
    addStage,
    moveStage,
    shiftStage,
    removeStage,
    selectStage,
    copyStage,
    addTask,
    removeTask,
    moveTaskAt,
    copyTask,
  }
}
