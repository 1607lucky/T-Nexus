<template>
  <div class="ov-kpis tn-stagger">
    <StatCard
      label="MCP 工具"
      :value="status.toolCount || 0"
      :pending="pending"
      :hint="`${status.serverCount || 0} 个服务 · ${status.tokenCount || 0} 个令牌`"
    >
      <template #icon>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M7 7h10v10H7z" />
          <path d="M10 10h4v4h-4z" />
          <path d="M12 3v4M12 17v4M3 12h4M17 12h4" />
        </svg>
      </template>
    </StatCard>

    <StatCard
      label="待审批"
      :value="pendingCount"
      :pending="pending"
      :tone="pendingCount ? 'warning' : 'muted'"
      :hint="pendingCount ? '点击进入审批队列' : '暂无待办事项'"
      clickable
      @click="emit('navigate', 'approvals')"
    >
      <template #icon>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M9 11l3 3L22 4" />
          <path d="M21 12v7a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2h11" />
        </svg>
      </template>
    </StatCard>

    <StatCard
      label="今日调用"
      :value="usageTotal"
      unit="次"
      :pending="pending"
      :hint="`${usageSources} 个调用来源`"
    >
      <template #icon>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M3 17l5-5 4 3 5-7 4 4" />
          <path d="M3 21h18" />
        </svg>
      </template>
    </StatCard>

    <StatCard
      label="近 7 日拒绝"
      :value="denied"
      unit="次"
      tone="danger"
      :pending="pending"
      :hint="`拒绝率 ${deniedPct}% · 平均 ${avg.value}${avg.unit}`"
      clickable
      @click="emit('navigate', 'audit')"
    >
      <template #icon>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
          <path d="M12 3l9 16H3l9-16z" />
          <path d="M12 9v4M12 16h.01" />
        </svg>
      </template>
    </StatCard>
  </div>
</template>

<script setup>
import StatCard from '../ui/StatCard.vue'

// 四张 KPI 卡：工具数 / 待审 / 今日调用 / 拒绝。
// 全在「有待审时隐藏」的容器里，由页面控制显隐，组件自身不判断。
defineProps({
  status: { type: Object, default: () => ({}) },
  pendingCount: { type: Number, default: 0 },
  usageTotal: { type: Number, default: 0 },
  usageSources: { type: Number, default: 0 },
  denied: { type: Number, default: 0 },
  deniedPct: { type: Number, default: 0 },
  avg: { type: Object, default: () => ({ value: 0, unit: 'ms' }) },
  /** 首屏加载中：数字显示占位骨架 */
  pending: { type: Boolean, default: false },
})

const emit = defineEmits(['navigate'])
</script>
