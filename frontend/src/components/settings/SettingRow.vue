<template>
  <div class="setting-item">
    <div class="setting-head">
      <span class="setting-label">{{ label }}</span>
      <div class="setting-control" :class="controlClass">
        <slot />
      </div>
    </div>
    <p v-if="desc" class="setting-desc">{{ desc }}</p>
    <slot name="below" />
  </div>
</template>

<script setup>
// 设置行：左侧标签、右侧控件、下方说明。
// 设置页与内置 AI 设置面板里几十处都是这个结构，抽出来免得每处重写三层 div，
// 也保证「标签宽度、说明最大宽度」只有一处定义（styles/settings-form.css）。
defineProps({
  label: { type: String, required: true },
  desc: { type: String, default: '' },
  controlClass: { type: [String, Array, Object], default: '' },
})
</script>
