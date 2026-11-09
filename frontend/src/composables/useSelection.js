import { ref } from 'vue'

// 表格多选 → 标识数组。
//
// 服务器、数据库、S3 列表都是「勾几行，再按 alias 批量操作」，
// 这段映射逻辑重复过多遍；统一到这里后，空行与缺字段的过滤只有一处。
export function useSelection(key = 'alias') {
  const selected = ref([])

  function onSelectionChange(rows) {
    selected.value = (rows || [])
      .map((row) => (row ? row[key] : ''))
      .filter(Boolean)
  }

  function clearSelection() {
    selected.value = []
  }

  return { selected, onSelectionChange, clearSelection }
}
