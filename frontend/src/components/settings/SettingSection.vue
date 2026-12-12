<template>
  <section :id="id" class="settings-block">
    <h3 class="section-title">{{ title }}</h3>
    <div class="app-card">
      <slot />
    </div>
  </section>
</template>

<script setup>
// 设置区块：标题 + 卡片容器。锚点 id 给页头的分组跳转用。
defineProps({
  id: { type: String, default: undefined },
  title: { type: String, required: true },
})
</script>
