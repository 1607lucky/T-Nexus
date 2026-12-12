<template>
  <section class="app-card">
    <h3 class="block-label">手动配置片段</h3>
    <el-tabs>
      <el-tab-pane v-for="tab in tabs" :key="tab.key" :label="tab.label">
        <pre class="mono pre">{{ tab.code }}</pre>
        <el-button size="small" @click="emit('copy', tab.code)">复制</el-button>
        <p class="system-setting-hint" style="margin-top:8px">{{ tab.hint }}</p>
      </el-tab-pane>
    </el-tabs>
  </section>
</template>

<script setup>
// 手动配置片段：三个页签的内容与说明都由 snippetTabs() 给出，模板不再逐份手写。
defineProps({
  tabs: { type: Array, default: () => [] },
})
const emit = defineEmits(['copy'])
</script>
