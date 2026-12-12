<template>
  <label class="pl-field" :class="{ 'pl-row-field': row }">
    <span class="pl-label" :class="{ 'pl-with-help': !!$slots.help }">
      {{ label }}
      <el-popover
        v-if="$slots.help"
        placement="left-start"
        trigger="click"
        :width="helpWidth"
        popper-class="pl-help-pop"
      >
        <template #reference>
          <button type="button" class="pl-help-btn" :title="helpTitle">{{ helpTitle }}</button>
        </template>
        <div class="pl-help-body">
          <slot name="help" />
        </div>
      </el-popover>
    </span>
    <slot />
    <p v-if="hint" class="pl-hint">{{ hint }}</p>
  </label>
</template>

<script setup>
// 配置面板里「标签 + 控件 + 可选问号说明」的最小原子。
// 原先这段外壳（label / span / popover / button，约 7 行）在三个分区里重复了二十多次，
// 文案与间距各有细微出入；收成组件后改一处全生效，业务侧只剩控件本身。
defineProps({
  /** 字段名（显示在控件上方） */
  label: { type: String, required: true },
  /** 问号按钮的 title，同时作为无障碍描述 */
  helpTitle: { type: String, default: '说明' },
  /** 说明气泡宽度；较长的段落给 300–320 */
  helpWidth: { type: Number, default: 280 },
  /** 字段下方的常驻提示（不需要点开问号就能看到） */
  hint: { type: String, default: '' },
  /** 标签与控件放同一行（开关、并发上限这类短控件） */
  row: { type: Boolean, default: false },
})
</script>
