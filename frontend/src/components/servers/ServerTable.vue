<template>
  <section class="app-card">
    <el-table
      :data="servers"
      size="small"
      empty-text="暂无服务器"
      row-key="alias"
      @row-click="(row) => emit('edit', row)"
      @selection-change="(rows) => emit('selection', rows)"
    >
      <el-table-column type="selection" width="40" />
      <el-table-column prop="alias" label="别名" min-width="140" show-overflow-tooltip class-name="srv-col-nowrap" />
      <el-table-column prop="host" label="主机" min-width="140" show-overflow-tooltip class-name="srv-col-nowrap" />
      <el-table-column prop="port" label="端口" width="70" />
      <el-table-column prop="user" label="用户" width="90" />
      <el-table-column prop="os" label="OS" width="90" />
      <el-table-column label="代理" width="80">
        <template #default="{ row }">{{ row.proxy?.mode === 'manual' ? '是' : '—' }}</template>
      </el-table-column>
      <el-table-column label="AI 策略" width="100">
        <template #default="{ row }">{{ policyShort(row.aiPolicy) }}</template>
      </el-table-column>
      <el-table-column label="密码" width="70">
        <template #default="{ row }">{{ row.hasPassword ? '已存' : '—' }}</template>
      </el-table-column>
      <el-table-column label="操作" width="200" fixed="right">
        <template #default="{ row }">
          <el-button
            link
            type="primary"
            :loading="testingAlias === row.alias"
            @click.stop="emit('test', row.alias)"
          >测连</el-button>
          <el-button link type="primary" @click.stop="emit('policy', row)">策略</el-button>
          <el-button link type="danger" @click.stop="emit('remove', row.alias)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>
  </section>
</template>

<script setup>
import { policyShort } from '../../utils/serverForm'

// 服务器列表：只渲染与回抛事件，行内按钮用 .stop 避免触发整行编辑。
defineProps({
  servers: { type: Array, default: () => [] },
  testingAlias: { type: String, default: '' },
})
const emit = defineEmits(['edit', 'selection', 'policy', 'remove', 'test'])
</script>
