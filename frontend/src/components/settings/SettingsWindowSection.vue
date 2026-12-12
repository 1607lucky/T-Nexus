<template>
  <SettingSection id="settings-window" title="窗口">
    <SettingRow
      label="点击关闭按钮"
      desc="仅影响窗口标题栏的关闭按钮。菜单「退出」与退出快捷键始终退出应用（会先二次确认）。"
    >
      <el-select :model-value="closeAction" size="small" class="w-200" @change="(v) => emit('change', v)">
        <el-option label="最小化窗口" value="minimize" />
        <el-option label="退出应用" value="quit" />
      </el-select>
    </SettingRow>
  </SettingSection>
</template>

<script setup>
import SettingSection from './SettingSection.vue'
import SettingRow from './SettingRow.vue'

// 窗口区块：只有一个「关闭按钮行为」。
defineProps({
  closeAction: { type: String, default: 'minimize' },
})
const emit = defineEmits(['change'])
</script>

<style scoped>
.w-200 { width: 200px; }
</style>
