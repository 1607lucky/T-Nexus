<template>
  <div class="ai-main-bar">
    <el-button v-if="collapsed" size="small" text class="ai-sess-expand" title="展开列表" @click="emit('expand')">
      <el-icon :size="14"><DArrowRight /></el-icon>
    </el-button>

    <div class="ai-main-title-wrap">
      <input
        v-if="renaming"
        :value="renameDraft"
        class="ai-rename-input"
        maxlength="80"
        @input="(e) => emit('update:renameDraft', e.target.value)"
        @keydown.enter.prevent="emit('commit-rename')"
        @keydown.esc.prevent="emit('cancel-rename')"
        @blur="emit('commit-rename')"
      />
      <button
        v-else
        type="button"
        class="ai-main-title"
        :disabled="!activeId"
        title="点击重命名"
        @click="emit('start-rename')"
      >{{ title }}</button>
      <span class="ai-main-sub">{{ subtitle }}</span>
    </div>

    <el-dropdown v-if="canSaveAs" trigger="click" @command="(cmd) => emit('save-as', cmd)">
      <el-button size="small" plain :disabled="running">沉淀</el-button>
      <template #dropdown>
        <el-dropdown-menu>
          <el-dropdown-item command="skill">存为 Skill</el-dropdown-item>
          <el-dropdown-item command="pipeline">存为流水线草稿</el-dropdown-item>
        </el-dropdown-menu>
      </template>
    </el-dropdown>
    <el-button size="small" plain :disabled="!activeId" @click="emit('go-settings')">模型</el-button>
  </div>
</template>

<script setup>
import { DArrowRight } from '@element-plus/icons-vue'

// 会话主区顶栏：折叠恢复、标题（就地重命名）、沉淀下拉、去设置。
// 重命名草稿由页面持有，这里只回抛输入值，避免两处各存一份字符串。
defineProps({
  collapsed: { type: Boolean, default: false },
  activeId: { type: String, default: '' },
  title: { type: String, default: '未选择对话' },
  subtitle: { type: String, default: '' },
  renaming: { type: Boolean, default: false },
  renameDraft: { type: String, default: '' },
  canSaveAs: { type: Boolean, default: false },
  running: { type: Boolean, default: false },
})
const emit = defineEmits([
  'expand',
  'start-rename',
  'commit-rename',
  'cancel-rename',
  'update:renameDraft',
  'save-as',
  'go-settings',
])
</script>
