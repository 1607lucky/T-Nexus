<template>
  <section class="app-card">
    <el-table :data="items" size="small" empty-text="暂无 S3 配置" @row-click="(row) => emit('edit', row)">
      <el-table-column prop="alias" label="别名" width="120" />
      <el-table-column prop="vendor" label="类型" width="80">
        <template #default="{ row }">{{ vendorLabel(row.vendor) }}</template>
      </el-table-column>
      <el-table-column prop="bucket" label="Bucket" width="160" />
      <el-table-column prop="endpoint" label="Endpoint" show-overflow-tooltip />
      <el-table-column prop="region" label="Region" width="130" />
      <el-table-column label="寻址" width="100">
        <template #default="{ row }">{{ addressingLabel(row) }}</template>
      </el-table-column>
      <el-table-column label="密钥" width="70">
        <template #default="{ row }">{{ row.hasSecretKey ? '已存' : '—' }}</template>
      </el-table-column>
      <el-table-column label="操作" width="186" fixed="right">
        <template #default="{ row }">
          <el-button
            link
            type="primary"
            :loading="testingAlias === row.alias"
            @click.stop="emit('test', row.alias)"
          >测连</el-button>
          <el-button link type="primary" @click.stop="emit('link', row)">链接</el-button>
          <el-button link type="danger" @click.stop="emit('remove', row.alias)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>
  </section>
</template>

<script setup>
import { addressingLabel, vendorLabel } from '../../utils/s3Storage'

// 存储列表：只渲染与回抛事件；行内按钮 .stop 避免触发整行编辑。
defineProps({
  items: { type: Array, default: () => [] },
  testingAlias: { type: String, default: '' },
})
const emit = defineEmits(['edit', 'test', 'link', 'remove'])
</script>
