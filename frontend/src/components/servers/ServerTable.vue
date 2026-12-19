<template>
  <section class="app-card">
    <el-table
      :data="servers"
      size="small"
      empty-text="没有匹配的服务器"
      row-key="alias"
      @row-click="(row) => emit('edit', row)"
      @selection-change="(rows) => emit('selection', rows)"
    >
      <el-table-column type="selection" width="40" />
      <el-table-column label="别名" min-width="140" show-overflow-tooltip class-name="srv-col-nowrap">
        <template #default="{ row }">
          <span
            v-if="testStatus[row.alias]"
            class="conn-dot"
            :class="testStatus[row.alias].ok ? 'ok' : 'fail'"
            :title="testStatus[row.alias].msg"
          />
          <strong class="srv-alias">{{ row.alias }}</strong>
        </template>
      </el-table-column>
      <el-table-column label="地址" min-width="195" show-overflow-tooltip class-name="srv-col-nowrap">
        <template #default="{ row }">
          <span class="mono srv-addr">{{ row.host || '—' }}<span v-if="row.host && row.port && row.port !== 22" class="srv-port">:{{ row.port }}</span></span>
          <span v-if="row.jumpHost" class="jump-tag">经 {{ row.jumpHost }}</span>
        </template>
      </el-table-column>
      <el-table-column prop="user" label="用户" width="90" />
      <el-table-column prop="os" label="OS" width="84" />
      <el-table-column label="代理" width="60">
        <template #default="{ row }">{{ row.proxy?.mode === 'manual' ? '是' : '—' }}</template>
      </el-table-column>
      <el-table-column label="AI 策略" width="102">
        <template #default="{ row }">
          <span class="policy-pill" :class="`policy-pill--${row.aiPolicy || 'disabled'}`">
            {{ policyShort(row.aiPolicy) }}
          </span>
        </template>
      </el-table-column>
      <el-table-column label="凭据" width="64">
        <template #default="{ row }">{{ row.hasPassword || row.keyFile ? '已存' : '—' }}</template>
      </el-table-column>
      <el-table-column label="操作" width="176" fixed="right">
        <template #default="{ row }">
          <span class="row-actions">
            <el-button
              link
              type="primary"
              :loading="testingAlias === row.alias"
              @click.stop="emit('test', row.alias)"
            >测连</el-button>
            <el-button link type="primary" @click.stop="emit('policy', row)">策略</el-button>
            <el-button link type="danger" @click.stop="emit('remove', row.alias)">删除</el-button>
          </span>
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
  testStatus: { type: Object, default: () => ({}) },
})
const emit = defineEmits(['edit', 'selection', 'policy', 'remove', 'test'])
</script>

<style scoped>
.srv-alias { font-weight: 550; color: var(--fg); }
.srv-addr { font-size: 12.5px; color: var(--fg-2); }
.srv-port { color: var(--muted); }
.jump-tag {
  display: inline-block;
  margin-left: 6px;
  padding: 0 5px;
  font-size: 11px;
  border-radius: 4px;
  color: var(--app-text-muted);
  border: 1px solid var(--app-border);
}
.conn-dot {
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  margin-right: 6px;
  vertical-align: middle;
}
.conn-dot.ok { background: var(--success); }
.conn-dot.fail { background: var(--danger); }
</style>
