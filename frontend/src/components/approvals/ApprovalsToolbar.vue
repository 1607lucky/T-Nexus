<template>
  <header class="page-head">
    <div class="head-row">
      <div>
        <h2 class="hub-main-title">审批</h2>
        <p class="page-desc">{{ dutyLine }}</p>
      </div>
      <div v-if="total" class="head-actions">
        <el-button size="small" type="primary" plain :disabled="!selectedCount" @click="emit('decide', { allow: true, scope: 'selected' })">
          选中放行 ({{ selectedCount }})
        </el-button>
        <el-button size="small" type="danger" plain :disabled="!selectedCount" @click="emit('decide', { allow: false, scope: 'selected' })">
          选中拒绝
        </el-button>
        <el-button size="small" type="primary" @click="emit('decide', { allow: true, scope: 'all' })">
          {{ hasFilter ? '筛选全放' : '全部放行' }}
        </el-button>
        <el-button size="small" type="danger" plain @click="emit('decide', { allow: false, scope: 'all' })">
          {{ hasFilter ? '筛选全拒' : '全部拒绝' }}
        </el-button>
      </div>
    </div>
  </header>
</template>

<script setup>
// 审批页头：一句待办说明 + 四个批量入口。
// 按钮文案随「是否在筛选」变化（全部 vs 筛选），因为两者的作用范围差很多。
defineProps({
  dutyLine: { type: String, default: '' },
  total: { type: Number, default: 0 },
  selectedCount: { type: Number, default: 0 },
  hasFilter: { type: Boolean, default: false },
})

const emit = defineEmits(['decide'])
</script>
