<template>
  <section class="audit-stats">
    <div class="audit-stat-head">
      <div class="audit-stat-tabs" role="tablist" aria-label="统计时间窗">
        <button
          v-for="d in STAT_DAY_OPTIONS"
          :key="d"
          type="button"
          role="tab"
          class="audit-stat-tab"
          :class="{ active: statDays === d }"
          :aria-selected="statDays === d"
          @click="emit('set-days', d)"
        >{{ d === 0 ? '全部' : `近 ${d} 天` }}</button>
      </div>
      <span class="audit-hint">{{ headline }}</span>
    </div>

    <p class="audit-gov-brief">{{ brief }}</p>

    <div class="audit-stat-grid">
      <div v-for="t in tiles" :key="t.key" class="audit-stat-tile" :class="t.tone">
        <span class="audit-stat-k">{{ t.label }}</span>
        <b class="audit-stat-v">{{ t.value }}</b>
        <span v-if="t.sub" class="audit-stat-sub">{{ t.sub }}</span>
      </div>
    </div>

    <div class="audit-stat-cols">
      <div class="audit-stat-panel">
        <div class="audit-stat-panel-head"><b>高频工具</b><span class="audit-hint">次数 / 其中拒绝</span></div>
        <div v-if="view.topTools.length" class="audit-bar-list">
          <div v-for="b in view.topTools" :key="b.key" class="audit-bar-row">
            <span class="audit-bar-k" :title="b.key">{{ b.key }}</span>
            <span class="audit-bar-track">
              <i class="audit-bar-fill" :style="{ width: barWidth(b.count, view.maxToolCount) }" />
              <i v-if="b.denied" class="audit-bar-deny" :style="{ width: barWidth(b.denied, view.maxToolCount) }" />
            </span>
            <span class="audit-bar-v">{{ b.count }}<em v-if="b.denied">/{{ b.denied }}</em></span>
          </div>
        </div>
        <p v-else class="audit-empty-line">暂无调用</p>
      </div>

      <div class="audit-stat-panel">
        <div class="audit-stat-panel-head"><b>拒绝原因</b><span class="audit-hint">Top 5</span></div>
        <div v-if="view.topReasons.length" class="audit-bar-list">
          <div v-for="b in view.topReasons" :key="b.key" class="audit-bar-row">
            <span class="audit-bar-k" :title="b.key">{{ shortReason(b.key) }}</span>
            <span class="audit-bar-track">
              <i class="audit-bar-fill deny" :style="{ width: barWidth(b.count, view.maxReasonCount) }" />
            </span>
            <span class="audit-bar-v">{{ b.count }}</span>
          </div>
        </div>
        <p v-else class="audit-empty-line">没有拒绝记录</p>
      </div>

      <div class="audit-stat-panel">
        <div class="audit-stat-panel-head">
          <b>每日调用</b><span class="audit-hint">最近 {{ view.trendDays.length }} 天</span>
        </div>
        <div v-if="view.trendDays.length" class="audit-trend">
          <div v-for="d in view.trendDays" :key="d.key" class="audit-trend-col" :title="`${d.key} · ${d.count} 次`">
            <i :style="{ height: trendHeight(d.count, view.maxDayCount) }" />
          </div>
        </div>
        <p v-else class="audit-empty-line">暂无数据</p>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue'
import {
  STAT_DAY_OPTIONS,
  barWidth,
  percentOf,
  shortReason,
  trendHeight,
} from '../../utils/auditDigest'

// 审计统计面板：一处读 stats，一处出图。
// 四类信息（时间窗、简报、六格指标、三张榜）都只吃 props，不碰请求。
const props = defineProps({
  stats: { type: Object, required: true },
  view: { type: Object, required: true },
  statDays: { type: Number, default: 7 },
  headline: { type: String, default: '' },
  brief: { type: String, default: '' },
})
const emit = defineEmits(['set-days'])

/** 六格指标：文案、着色与副行都在这里定，模板只负责摆位置 */
const tiles = computed(() => {
  const s = props.stats || {}
  const total = Number(s.total) || 0
  return [
    { key: 'total', label: '总调用', value: total.toLocaleString(), tone: '', sub: '' },
    { key: 'auto', label: '自动放行', value: Number(s.auto || 0).toLocaleString(), tone: 'ok', sub: percentOf(s.auto, total) },
    { key: 'approved', label: '审批通过', value: Number(s.approved || 0).toLocaleString(), tone: 'info', sub: percentOf(s.approved, total) },
    { key: 'denied', label: '拒绝', value: Number(s.denied || 0).toLocaleString(), tone: 'bad', sub: `${((Number(s.deniedRate) || 0) * 100).toFixed(1)}%` },
    { key: 'blocked', label: '黑名单拦截', value: Number(s.blocked || 0).toLocaleString(), tone: 'warn', sub: '' },
    { key: 'avg', label: '平均耗时', value: s.avgMs ? `${s.avgMs} ms` : '—', tone: '', sub: '' },
  ]
})
</script>
