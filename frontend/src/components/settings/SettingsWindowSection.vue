<template>
  <SettingSection id="settings-window" title="窗口">
    <SettingRow
      label="点击关闭按钮"
      desc="仅影响窗口标题栏的关闭按钮；退出快捷键与命令面板「退出应用」始终退出（会先二次确认）。"
    >
      <el-select :model-value="closeAction" size="small" class="w-200" @change="(v) => emit('change', v)">
        <el-option label="最小化窗口" value="minimize" />
        <el-option label="退出应用" value="quit" />
      </el-select>
    </SettingRow>
    <SettingRow
      label="退出应用"
      desc="立即结束当前运行进程（弹出确认后退出）。"
    >
      <el-button size="small" type="danger" plain @click="emit('quit')">退出应用</el-button>
    </SettingRow>
  </SettingSection>
</template>

<script setup>
import SettingSection from './SettingSection.vue'
import SettingRow from './SettingRow.vue'

defineProps({
  closeAction: { type: String, default: 'minimize' },
})
const emit = defineEmits(['change', 'quit'])
</script>

<style scoped>
.w-200 { width: 200px; }
</style>
