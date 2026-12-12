<template>
  <SettingSection id="settings-appearance" title="外观">
    <SettingRow label="外观模式" desc="切换浅色、深色，或跟随操作系统外观。">
      <el-select :model-value="form.mode" size="small" class="w-200" @change="(v) => emit('update', { mode: v })">
        <el-option label="浅色" value="light" />
        <el-option label="深色" value="dark" />
        <el-option label="跟随系统" value="system" />
      </el-select>
    </SettingRow>
    <SettingRow label="强调色" desc="用于按钮、链接与高亮的主题色，可选预设主题色。" control-class="accents">
      <button
        v-for="a in accents"
        :key="a.id"
        type="button"
        class="accent-swatch"
        :class="{ active: form.uiAccent === a.id }"
        :style="{ background: isDark ? a.dark.accent : a.light.accent }"
        :title="a.label"
        @click="emit('pick-accent', a.id)"
      />
    </SettingRow>
    <SettingRow label="界面字体" desc="设置页与列表等界面文字的字体族。">
      <el-select
        :model-value="form.uiFontFamily"
        size="small"
        class="w-200"
        @change="(v) => emit('update', { uiFontFamily: v })"
      >
        <el-option v-for="f in fonts" :key="f.id" :label="f.label" :value="f.id" />
      </el-select>
    </SettingRow>
    <SettingRow label="界面字号" desc="界面正文字号，范围 12–20。">
      <el-input-number
        :model-value="form.uiFontSize"
        :min="12"
        :max="20"
        size="small"
        controls-position="right"
        @change="(v) => emit('update', { uiFontSize: v })"
      />
    </SettingRow>
  </SettingSection>
</template>

<script setup>
import SettingSection from './SettingSection.vue'
import SettingRow from './SettingRow.vue'
import { UI_ACCENTS, UI_FONTS } from '../../utils/themePresets'

// 外观区块只负责渲染：状态与保存都在 useAppearanceSettings。
// 控件改动回抛 'update' 补丁，由页面转交 composable，组件本身不碰 props。
defineProps({
  form: { type: Object, required: true },
  isDark: { type: Boolean, default: false },
})
const emit = defineEmits(['update', 'pick-accent'])

const accents = UI_ACCENTS
const fonts = UI_FONTS
</script>

<style scoped>
.w-200 { width: 200px; }
</style>
