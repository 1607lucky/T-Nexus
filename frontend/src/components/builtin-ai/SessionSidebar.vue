<template>
  <aside class="ai-sess">
    <div class="ai-sess-toolbar">
      <el-button type="primary" size="small" class="ai-new" :disabled="selectMode" @click="$emit('new')">新建</el-button>
      <el-button v-if="!selectMode" size="small" :disabled="!sessions.length" @click="$emit('enter-select')">管理</el-button>
      <el-button v-else size="small" @click="$emit('exit-select')">完成</el-button>
      <el-button size="small" text class="ai-sess-collapse" title="收起列表" @click="$emit('collapse')">
        <el-icon :size="14"><DArrowLeft /></el-icon>
      </el-button>
    </div>
    <el-input
      ref="searchRef"
      v-model="query"
      size="small"
      clearable
      :placeholder="searchPlaceholder"
      class="ai-sess-search"
    />
    <div v-if="selectMode" class="ai-sess-batch">
      <el-checkbox
        :model-value="allSelected"
        :indeterminate="someSelected && !allSelected"
        @change="$emit('toggle-all', $event)"
      >全选</el-checkbox>
      <el-button
        type="danger"
        size="small"
        plain
        :disabled="!selectedIds.length"
        :loading="deleting"
        @click="$emit('remove-selected')"
      >删除 ({{ selectedIds.length }})</el-button>
    </div>
    <div
      v-for="s in filtered"
      :key="s.id"
      class="ai-sess-item"
      :class="{ on: !selectMode && s.id === activeId, picked: selectMode && selectedIds.includes(s.id), err: !!s.lastError }"
      @click="$emit('pick', s.id)"
    >
      <el-checkbox
        v-if="selectMode"
        :model-value="selectedIds.includes(s.id)"
        @click.stop
        @change="(v) => $emit('toggle-select', s.id, v)"
      />
      <div class="ai-sess-main">
        <div class="ai-sess-title-row">
          <el-icon v-if="s.pinned" class="ai-pin" :size="12" title="已置顶"><StarFilled /></el-icon>
          <div class="ai-sess-title">{{ s.title || '未命名对话' }}</div>
        </div>
        <div class="ai-sess-meta">
          <span class="ai-sess-time">{{ formatSessionTime(s.updatedAt) }}</span>
          <span v-if="s.preview" class="ai-sess-preview">{{ s.preview }}</span>
        </div>
      </div>
      <button
        v-if="!selectMode"
        type="button"
        class="ai-sess-pin-btn"
        :title="s.pinned ? '取消置顶' : '置顶'"
        @click.stop="$emit('toggle-pin', s)"
      >
        <el-icon :size="14"><StarFilled v-if="s.pinned" /><Star v-else /></el-icon>
      </button>
      <RunPulse v-if="s.running || (running && s.id === activeId)" title="生成中" />
      <span v-else-if="s.lastError" class="ai-sess-err" title="最近失败" />
    </div>
    <p v-if="!filtered.length" class="ai-empty">{{ sessions.length ? '无匹配对话' : '暂无对话' }}</p>
  </aside>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { DArrowLeft, Star, StarFilled } from '@element-plus/icons-vue'
import { formatSessionTime } from '../../utils/formatTime'
import { isMacPlatform } from '../../utils/platform'
import RunPulse from '../ui/RunPulse.vue'

// 对话列表：只负责展示与转发交互，排序/过滤/数据来源都在页面里。
// 拆出来的目的很实际——改「列表长什么样」不该碰到流式状态机。
const props = defineProps({
  sessions: { type: Array, default: () => [] },
  activeId: { type: String, default: '' },
  running: { type: Boolean, default: false },
  selectMode: { type: Boolean, default: false },
  selectedIds: { type: Array, default: () => [] },
  deleting: { type: Boolean, default: false },
  allSelected: { type: Boolean, default: false },
  someSelected: { type: Boolean, default: false },
  autoFocusSearch: { type: Boolean, default: false },
})

defineEmits([
  'new', 'enter-select', 'exit-select', 'collapse',
  'toggle-all', 'remove-selected', 'pick', 'toggle-select', 'toggle-pin',
])

const searchRef = ref(null)
const query = ref('')
const searchPlaceholder = isMacPlatform() ? '搜索对话 ⌘F' : '搜索对话 Ctrl+F'

/**
 * 按标题与摘要过滤；空查询返回全部
 * @returns {Array<object>}
 */
const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return props.sessions
  return props.sessions.filter((s) => `${s.title || ''} ${s.preview || ''}`.toLowerCase().includes(q))
})

onMounted(() => {
  if (props.autoFocusSearch) searchRef.value?.focus?.()
})

/**
 * 把焦点交给搜索框（页面按 ⌘F 时调用）
 * @returns {void}
 */
function focusSearch() {
  searchRef.value?.focus?.()
}

defineExpose({ focusSearch })
</script>

<style scoped>
.ai-sess {
  border: 1px solid var(--app-border);
  border-radius: 8px;
  padding: 10px;
  overflow: auto;
  background: var(--app-panel-bg, transparent);
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.ai-sess-toolbar { display: flex; gap: 6px; margin-bottom: 8px; align-items: center; }
.ai-new { flex: 1; }
.ai-sess-search { margin-bottom: 8px; }
.ai-sess-collapse { font-size: 16px; min-width: 28px; }
.ai-sess-batch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  margin-bottom: 8px;
  padding: 0 2px;
}
.ai-sess-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px;
  border-radius: 6px;
  cursor: pointer;
  transition:
    background var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.ai-sess-item:hover { background: color-mix(in oklch, var(--accent) 8%, transparent); }
.ai-sess-item:active { transform: scale(0.99); }
.ai-sess-item.on,
.ai-sess-item.picked { background: color-mix(in oklch, var(--accent) 14%, transparent); }
.ai-sess-item.err { box-shadow: inset 2px 0 0 color-mix(in oklch, var(--el-color-danger) 70%, transparent); }
.ai-sess-main { flex: 1; min-width: 0; }
.ai-sess-title-row { display: flex; align-items: center; gap: 4px; }
.ai-sess-title { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
.ai-sess-meta {
  display: flex;
  /* 时间与摘要各占一行：摘要自己吃满宽度后省略 */
  flex-direction: column;
  gap: 1px;
  margin-top: 2px;
  font-size: 11px;
  color: var(--app-text-muted);
  min-width: 0;
}
.ai-sess-time { white-space: nowrap; font-variant-numeric: tabular-nums; }
.ai-sess-preview { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ai-pin { color: var(--accent); flex-shrink: 0; }
.ai-sess-pin-btn {
  border: none;
  background: transparent;
  color: var(--app-text-muted);
  cursor: pointer;
  padding: 2px;
  opacity: 0.55;
  display: inline-flex;
  align-items: center;
}
.ai-sess-item:hover .ai-sess-pin-btn { opacity: 1; }
.ai-sess-pin-btn:hover { color: var(--accent); }
.ai-sess-err {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--el-color-danger);
}
.ai-empty { color: var(--app-text-muted); font-size: 12px; margin: 12px 4px; }
</style>
