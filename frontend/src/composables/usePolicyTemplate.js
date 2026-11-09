import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'

// 批量套用策略模板：拉模板、应用、提示、刷新。
//
// 服务器与数据库两页的流程完全一致，只有「套用到几个什么单位」和调用的后端方法不同；
// 后端方法由调用方注入，composable 不直接依赖绑定层，换单位/换接口都不用改这里。
export function usePolicyTemplate({ selected, listTemplates, apply, unit = '项', reload }) {
  const open = ref(false)
  const applying = ref(false)
  const templates = ref([])

  async function loadPolicyTemplates() {
    try {
      templates.value = (await listTemplates()) || []
    } catch {
      // 模板加载失败不该挡住列表页主流程：静默降级为空模板
      templates.value = []
    }
  }

  async function applyTemplate(id) {
    if (!selected.value.length) return
    applying.value = true
    try {
      const n = await apply(selected.value, id)
      ElMessage.success(`已套用到 ${n} ${unit}`)
      open.value = false
      if (reload) await reload()
    } catch (e) {
      ElMessage.error(friendlyError(e, '套用失败'))
    } finally {
      applying.value = false
    }
  }

  return { tplOpen: open, tplApplying: applying, policyTemplates: templates, loadPolicyTemplates, applyTemplate }
}
