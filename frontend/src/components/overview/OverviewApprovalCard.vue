<template>
  <section class="app-card">
    <div class="section-head">
      <div>
        <h3 class="block-label">待审批</h3>
        <p class="section-hint">超时未处理将自动拒绝</p>
      </div>
      <span v-if="total" class="count-chip">{{ total }}</span>
    </div>

    <ul v-if="rows.length" class="ov-list">
      <li v-for="a in rows" :key="a.id">
        <button type="button" class="ov-row ov-row--approval" :class="{ danger: a.isDanger }" @click="emit('open', a)">
          <span class="ov-row-main">
            <span class="ov-row-title mono">{{ a.tool }}</span>
            <span class="ov-row-sub">{{ a.summary || a.preview || '等待确认' }}</span>
          </span>
          <span class="ov-left mono" :class="{ urgent: a.leftSecs < 60 }">{{ a.leftText }}</span>
        </button>
      </li>
    </ul>

    <div v-else class="ov-clear">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
        <path d="M9 11l3 3L22 4" />
        <path d="M21 12v7a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11" />
      </svg>
      <span>审批队列为空</span>
    </div>

    <div v-if="timedOut.length" class="ov-timeout">
      <div class="ov-timeout-head">
        <span>超时已拒（钉住）</span>
        <button type="button" class="ov-link" @click="emit('clear-timed-out')">清空</button>
      </div>
      <ul class="ov-list">
        <li v-for="t in timedOut.slice(0, 4)" :key="t.id">
          <div class="ov-row ov-row--timeout">
            <span class="ov-row-main">
              <span class="ov-row-title mono">{{ t.tool }}</span>
              <span class="ov-row-sub">{{ t.server || '—' }} · {{ t.summary || '超时自动拒绝' }}</span>
            </span>
          </div>
        </li>
      </ul>
    </div>
  </section>
</template>

<script setup>
// 待审批卡：前 4 条带倒计时，下面是「超时已拒」的钉住区（可一键清空）。
// 倒计时文本由页面按本地时钟算出后传进来，组件本身不跑定时器。
defineProps({
  rows: { type: Array, default: () => [] },
  timedOut: { type: Array, default: () => [] },
  /** 待审总数（含未展示的） */
  total: { type: Number, default: 0 },
})

const emit = defineEmits(['open', 'clear-timed-out'])
</script>
