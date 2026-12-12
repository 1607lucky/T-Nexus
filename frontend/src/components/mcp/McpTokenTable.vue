<template>
  <section class="app-card">
    <div class="section-bar">
      <div>
        <h3 class="block-label" style="margin:0">Scoped Token</h3>
        <p class="section-hint" style="margin:4px 0 0">
          Token 只存 SHA256，明文仅在签发时展示一次；调用次数与今日用量按自然日统计。
        </p>
      </div>
      <el-button size="small" type="primary" plain @click="emit('issue')">+ 手动生成</el-button>
    </div>
    <el-table :data="tokens" size="small" style="width:100%;margin-top:4px" empty-text="暂无 scoped token">
      <el-table-column prop="name" label="名称" />
      <el-table-column prop="client" label="客户端" width="110" />
      <el-table-column label="禁用工具" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">
          <span class="tool-desc">{{ (row.deniedTools || []).length ? (row.deniedTools || []).join(', ') : '无' }}</span>
        </template>
      </el-table-column>
      <el-table-column label="累计调用" width="94">
        <template #default="{ row }">{{ Number(row.calls || 0).toLocaleString() }}</template>
      </el-table-column>
      <el-table-column label="今日" width="80">
        <template #default="{ row }">{{ usedToday(row) }}</template>
      </el-table-column>
      <el-table-column label="最后使用" width="150">
        <template #default="{ row }">{{ row.lastUsedAt ? formatTime(row.lastUsedAt) : '从未' }}</template>
      </el-table-column>
      <el-table-column label="创建时间" width="170">
        <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column label="操作" width="140">
        <template #default="{ row }">
          <el-button link type="primary" @click="emit('denied-tools', row)">工具</el-button>
          <el-button link type="danger" @click="emit('revoke', row.id)">撤销</el-button>
        </template>
      </el-table-column>
    </el-table>
  </section>
</template>

<script setup>
import { formatTime } from '../../utils/formatTime'

// 令牌表：今日用量按 id 取，缺省 0（本机直连记在 local 键下）。
const props = defineProps({
  tokens: { type: Array, default: () => [] },
  usageToday: { type: Object, default: () => ({}) },
})
const emit = defineEmits(['issue', 'denied-tools', 'revoke'])

/**
 * 某个令牌今日调用次数
 * @param {object} row 令牌行
 * @returns {number}
 */
function usedToday(row) {
  return Number(props.usageToday?.[row.id] ?? 0)
}
</script>
