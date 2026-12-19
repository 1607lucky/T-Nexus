<template>
  <div class="view-page approvals-page">
    <ApprovalsToolbar
      :duty-line="dutyLine"
      :total="items.length"
      :selected-count="selectedIds.length"
      :has-filter="hasFilter"
      @decide="onToolbarDecide"
    />
    <div class="page-scroll">
      <div v-if="!items.length" class="app-empty">
        <div class="app-empty-title">暂无待审批</div>
        <div class="app-empty-desc">策略要求审批的工具调用会出现在这里（ssh_exec / db_exec 等）</div>
      </div>

      <template v-else>
        <div class="approvals-split">
          <ApprovalsTable
            ref="tableRef"
            :items="filteredItems"
            :total="items.length"
            :filters="filters"
            :options="filterOptions"
            :has-filter="hasFilter"
            :selected-count="selectedIds.length"
            :current-id="current?.id || ''"
            :remain-of="remainOf"
            :row-class-of="rowClassOf"
            @filter="setFilter"
            @update:filter="setFilter"
            @select-all="selectAll"
            @clear-selection="clearSelection"
            @selection-change="onSelChange"
            @select="selectRow"
            @resolve="({ id, allow }) => resolve(id, allow)"
          />

          <div class="approvals-detail-pane">
            <ApprovalsDetail
              :current="current"
              :remain="current ? remainOf(current) : 0"
              :context-rows="contextRows"
              :similar-count="similarCount"
              :review-text="reviewText"
              :review-error="reviewError"
              :review-running="reviewRunning"
              :review-starting="reviewStarting"
              @resolve="({ id, allow }) => resolve(id, allow)"
              @resolve-similar="resolveSimilar"
              @ask-ai="askAI"
              @stop-ai="stopAskAI"
            />
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import ApprovalsToolbar from '../components/approvals/ApprovalsToolbar.vue'
import ApprovalsTable from '../components/approvals/ApprovalsTable.vue'
import ApprovalsDetail from '../components/approvals/ApprovalsDetail.vue'
import { useApprovalQueue } from '../composables/useApprovalQueue'
import { approvalRowClass } from '../utils/approvalsQueue'

// 审批页只做装配：队列状态在 useApprovalQueue，
// 筛选/排序/倒计时在 utils/approvalsQueue，三个区块组件负责渲染。
const props = defineProps({ active: { type: Boolean, default: false } })
const emit = defineEmits(['changed'])

const tableRef = ref(null)

const {
  items,
  current,
  contextRows,
  similarCount,
  selectedIds,
  filteredItems,
  filters,
  filterOptions,
  hasFilter,
  dutyLine,
  nowMs,
  reviewText,
  reviewError,
  reviewRunning,
  reviewStarting,
  load,
  focusApproval,
  selectRow,
  remainOf,
  askAI,
  stopAskAI,
  resolve,
  resolveSimilar,
  batchDecide,
  batchDecideAll,
  onSelChange,
  clearSelection,
  setFilter,
} = useApprovalQueue(() => props.active, (count) => emit('changed', count))

/**
 * 表格行 class（把纯函数与「当前选中 id / 当前时刻」绑起来）
 * @param {object} row 行数据
 * @returns {string} class 串
 */
function rowClassOf(row) {
  return approvalRowClass(row, current.value?.id || '', nowMs.value)
}

/** 勾选当前筛选结果（命令式调表格实例，再同步一份 id 供页头按钮判断） */
function selectAll() {
  tableRef.value?.selectAll()
  selectedIds.value = filteredItems.value.map((x) => x.id)
}

/**
 * 页头批量动作：选中 vs 全部/筛选
 * @param {{ allow: boolean, scope: string }} payload 动作
 */
function onToolbarDecide({ allow, scope }) {
  if (scope === 'selected') batchDecide(allow)
  else batchDecideAll(allow)
}

/**
 * 审批页键盘快速分诊：↑/↓ 切换待审项，⌘/Ctrl+Enter 放行，⌘/Ctrl+Backspace 拒绝
 * @param {KeyboardEvent} e 键盘事件
 */
function onKeydown(e) {
  if (!props.active || e.isComposing || e.keyCode === 229) return
  const tag = String(e.target?.tagName || '').toLowerCase()
  if (tag === 'input' || tag === 'textarea' || e.target?.isContentEditable) return
  const list = filteredItems.value || []
  if (!list.length) return
  const curIdx = list.findIndex((x) => x.id === current.value?.id)

  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    const delta = e.key === 'ArrowDown' ? 1 : -1
    const nextIdx = curIdx < 0 ? 0 : (curIdx + delta + list.length) % list.length
    selectRow(list[nextIdx])
    return
  }
  const meta = e.metaKey || e.ctrlKey
  if (meta && e.key === 'Enter' && current.value?.id) {
    e.preventDefault()
    resolve(current.value.id, true)
  } else if (meta && e.key === 'Backspace' && current.value?.id) {
    e.preventDefault()
    resolve(current.value.id, false)
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))

defineExpose({ load, focusApproval })
</script>
