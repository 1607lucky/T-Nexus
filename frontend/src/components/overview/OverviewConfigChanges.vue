<template>
  <section v-if="rows.length" class="app-card">
    <div class="section-head">
      <div>
        <h3 class="block-label">配置变更</h3>
        <p class="section-hint">策略 / 备份等本地变更时间线</p>
      </div>
    </div>
    <ul class="ov-list">
      <li v-for="c in rows" :key="c.id || c.time + c.tool">
        <div class="ov-row">
          <span class="ov-row-main">
            <span class="ov-row-title">{{ c.tool }} <span v-if="c.target" class="mono">· {{ c.target }}</span></span>
            <span class="ov-row-sub">{{ c.detail || c.source }} · {{ shortTime(c.time) }}</span>
          </span>
        </div>
      </li>
    </ul>
  </section>
</template>

<script setup>
import { shortTime } from '../../utils/overviewDigest'

// 配置变更时间线：只读展示，点不进去（详情在审计页）。
defineProps({
  rows: { type: Array, default: () => [] },
})
</script>
