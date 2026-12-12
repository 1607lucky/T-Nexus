<template>
  <div v-if="rows.length" class="ov-alerts">
    <div v-for="(row, i) in rows" :key="i" class="ov-alert" :class="{ warn: row.warn }">
      <span>{{ row.text }}</span>
      <button v-if="row.action === 'backup'" type="button" class="ov-link" @click="emit('navigate', 'backup')">
        去备份
      </button>
    </div>
  </div>
</template>

<script setup>
// 顶部告警条：备份到期、迁移自检等。去重逻辑在 utils/overviewDigest.buildAlertRows，
// 这里只决定「哪个动作对应哪次跳转」。
defineProps({
  rows: { type: Array, default: () => [] },
})

const emit = defineEmits(['navigate'])
</script>
