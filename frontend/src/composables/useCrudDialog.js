import { reactive, ref } from 'vue'

// 列表页「新增 / 编辑」对话框的状态。
//
// 服务器、数据库、S3 三处的流程完全一致：打开前重置、编辑时回填、记录原别名以便改名。
// 差别只在表单初值与行数据映射，用两个回调注入；其余状态与流程在这里复用一份，
// 避免三个页面各写一遍 resetForm/openCreate/openEdit。
export function useCrudDialog({ blankForm, fromRow }) {
  const dialogOpen = ref(false)
  const editing = ref(false)
  const originalAlias = ref('')
  const form = reactive(blankForm())

  function resetForm() {
    Object.assign(form, blankForm())
    editing.value = false
    originalAlias.value = ''
  }

  function openCreate() {
    resetForm()
    dialogOpen.value = true
  }

  function openEdit(row) {
    Object.assign(form, blankForm(), fromRow(row))
    editing.value = true
    originalAlias.value = row.alias || ''
    dialogOpen.value = true
  }

  function closeDialog() {
    dialogOpen.value = false
  }

  return { dialogOpen, editing, originalAlias, form, resetForm, openCreate, openEdit, closeDialog }
}
