<template>
  <el-popover placement="left-start" trigger="click" :width="width" popper-class="pl-help-pop">
    <template #reference>
      <button type="button" class="pl-help-btn" :title="title">?</button>
    </template>
    <div class="pl-help-body">
      <slot />
    </div>
  </el-popover>
</template>

<script setup>
// 圆形问号 + 点开的气泡说明。样式复用 styles/inspector-form.css 里的 .pl-help-btn / .pl-help-body，
// 流水线检查器与 S3 表单因此是同一个视觉，不需要各写一份。
defineProps({
  title: { type: String, default: '说明' },
  width: { type: Number, default: 300 },
})
</script>
