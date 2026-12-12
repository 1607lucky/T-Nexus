// 定时调度：把 useScheduleEditor（纯编辑）接到后端接口上，并负责保存。
//
// 与编辑器的分工：编辑器只知道「选项 ⇄ 表达式」；
// 这里的职责是接口调用与保存后的状态回写（model.schedule + 列表刷新）。

import { ElMessage } from 'element-plus'
import * as App from '@/api/app'
import { friendlyError } from '../utils/errorMessage'
import { useScheduleEditor } from './useScheduleEditor'

/**
 * @param {() => object} getModel 取当前编辑态流水线
 * @param {() => Promise<void>} onSaved 保存成功后的刷新
 */
export function usePipelineSchedule(getModel, onSaved) {
  const deps = {
    preview: (cron, tz) => App.PreviewPipelineSchedule(cron, tz),
    previewFailed: (e) => ({ valid: false, error: friendlyError(e, '表达式无效'), next: [] }),
  }
  const editor = useScheduleEditor(deps)

  /** 打开弹窗（沿用编辑器里的「上次表达式」） */
  function openDialog() {
    const model = getModel()
    if (!model?.id) return
    editor.openFor(model, () => App.PipelineScheduleState(model.id))
  }

  /**
   * 保存：启用时先用当前表达式预演一次，避免手误白跑一趟后端。
   * 预演走接口，接口异常按「无法校验」处理但不拦保存——
   * 保存时后端还会再校验一遍，界面不该因为一次网络抖动让人无法关闭定时。
   */
  async function save() {
    const model = getModel()
    if (!model?.id) return
    const cron = editor.currentCron().trim()
    if (editor.enabled.value) {
      if (!cron) {
        ElMessage.warning(editor.mode.value === 'weekly' ? '至少选择一个星期' : '请先设置触发时间')
        return
      }
      editor.cron.value = cron
      let checked = null
      try {
        checked = await deps.preview(cron, editor.tz.value.trim())
      } catch {
        checked = { valid: true }
      }
      if (checked && checked.valid === false) {
        editor.preview.value = checked
        return
      }
    }
    editor.saving.value = true
    try {
      const saved = await App.SetPipelineSchedule(
        model.id,
        editor.enabled.value,
        cron,
        editor.tz.value.trim(),
        editor.catchUp.value,
        editor.catchUpWindow.value,
      )
      model.schedule = saved?.schedule ? { ...saved.schedule } : null
      editor.open.value = false
      ElMessage.success(editor.enabled.value ? '定时调度已开启' : '定时调度已关闭')
      await onSaved()
    } catch (e) {
      ElMessage.error(friendlyError(e, '保存失败'))
    } finally {
      editor.saving.value = false
    }
  }

  return { ...editor, openDialog, save }
}
