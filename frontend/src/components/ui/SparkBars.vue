<template>
  <div class="spark" :style="{ height: height + 'px' }" role="img" :aria-label="ariaLabel">
    <div v-for="(d, i) in points" :key="d.key || i" class="spark-col" :title="tip(d)">
      <div class="spark-track">
        <div class="spark-fill" :style="{ transform: `scaleY(${d.h / 100})` }">
          <span class="spark-denied" :style="{ height: d.dh + '%' }" />
        </div>
      </div>
      <span v-if="showLabels" class="spark-label">{{ shortKey(d.key) }}</span>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  data: { type: Array, default: () => [] },
  height: { type: Number, default: 84 },
  showLabels: { type: Boolean, default: true },
})

const points = computed(() => {
  const list = (props.data || []).slice(-14)
  const max = Math.max(1, ...list.map((d) => Number(d.count) || 0))
  // 顶部留 8% 空间，避免最高柱顶到边框
  const scale = max * 1.08
  return list.map((d) => {
    const count = Number(d.count) || 0
    const denied = Math.min(count, Number(d.denied) || 0)
    return {
      key: d.key,
      count,
      denied,
      h: count > 0 ? Math.max(3, (count / scale) * 100) : 0,
      dh: count > 0 ? (denied / count) * 100 : 0,
    }
  })
})

const ariaLabel = computed(() => {
  const total = (props.data || []).reduce((s, d) => s + (Number(d.count) || 0), 0)
  return `最近 ${(props.data || []).length} 天共 ${total} 次调用`
})

function shortKey(key) {
  const s = String(key || '')
  if (/^\d{4}-\d{2}-\d{2}$/.test(s)) return s.slice(5)
  return s
}

function tip(d) {
  return `${d.key}：${d.count} 次${d.denied ? ` · 拒绝 ${d.denied}` : ''}`
}
</script>

<style scoped>
.spark {
  display: flex;
  align-items: flex-end;
  gap: 6px;
  width: 100%;
}
.spark-col {
  flex: 1;
  min-width: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  gap: 6px;
  cursor: default;
}
.spark-track {
  position: relative;
  flex: 1;
  min-height: 0;
  border-bottom: 1px solid var(--hairline);
  display: flex;
  align-items: flex-end;
}
.spark-fill {
  position: relative;
  width: 100%;
  height: 100%;
  /* 柱子高度用 scaleY 表达：改 height 会触发 layout+paint，
     数据刷新时整列重排；scaleY 只走合成层。
     竖向从底部生长，所以 origin 放 bottom。 */
  transform-origin: bottom;
  border-radius: 4px 4px 2px 2px;
  background: linear-gradient(
    to top,
    color-mix(in oklch, var(--accent) 62%, transparent),
    var(--accent)
  );
  transition: transform var(--dur-slow) var(--ease-out), opacity var(--dur-fast) var(--ease-out);
  opacity: 0.85;
  min-height: 0;
}
.spark-col:hover .spark-fill { opacity: 1; }
.spark-denied {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  border-radius: 4px 4px 0 0;
  background: var(--danger);
  opacity: 0.92;
}
.spark-label {
  font-family: var(--font-mono);
  font-size: 10px;
  line-height: 1;
  color: var(--muted);
  text-align: center;
  white-space: nowrap;
  overflow: hidden;
}
</style>
