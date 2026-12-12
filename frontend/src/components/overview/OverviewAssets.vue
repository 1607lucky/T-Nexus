<template>
  <div class="ov-assets tn-stagger">
    <button v-for="a in assets" :key="a.id" type="button" class="ov-asset" @click="emit('navigate', a.view)">
      <span class="ov-asset-icon">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path v-for="(d, i) in a.paths" :key="i" :d="d" />
        </svg>
      </span>
      <span class="ov-asset-body">
        <span class="ov-asset-value">
          <AnimatedNumber :value="a.count" />
        </span>
        <span class="ov-asset-label">{{ a.label }}</span>
      </span>
      <svg class="ov-asset-arrow" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
        <path d="M9 6l6 6-6 6" />
      </svg>
    </button>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import AnimatedNumber from '../ui/AnimatedNumber.vue'

// 资产四宫格：服务器 / 数据库 / S3 / 流水线。
// 图标路径是装饰性常量，留在组件里；数量从页面传下来，避免组件自己再拉一遍接口。
const props = defineProps({
  counts: { type: Object, default: () => ({}) },
})

const emit = defineEmits(['navigate'])

const assets = computed(() => [
  {
    id: 'servers',
    view: 'servers',
    label: '服务器',
    count: props.counts.servers || 0,
    paths: ['M4 5h16v5H4z', 'M4 14h16v5H4z', 'M7.5 7.5h.5', 'M7.5 16.5h.5'],
  },
  {
    id: 'databases',
    view: 'databases',
    label: '数据库',
    count: props.counts.databases || 0,
    paths: [
      'M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3z',
      'M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6',
      'M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6',
    ],
  },
  {
    id: 's3',
    view: 's3',
    label: 'S3 存储',
    count: props.counts.s3 || 0,
    paths: ['M6 18a4 4 0 01-.7-7.9A6 6 0 0117 8.5 4.5 4.5 0 0117.5 18H6z', 'M12 12v5', 'M9.5 14.5L12 12l2.5 2.5'],
  },
  {
    id: 'pipelines',
    view: 'pipelines',
    label: '流水线',
    count: props.counts.pipelines || 0,
    paths: ['M4 5h5', 'M4 12h9', 'M4 19h5', 'M18 3.6a2 2 0 100 4 2 2 0 100-4z', 'M18 16.4a2 2 0 100 4 2 2 0 100-4z', 'M18 7v9'],
  },
])
</script>
