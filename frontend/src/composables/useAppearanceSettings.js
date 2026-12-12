import { reactive } from 'vue'
import { ElMessage } from 'element-plus'
import { useTheme } from './useTheme'

/**
 * 外观设置：主题模式 / 强调色 / 界面字体 / 字号。
 *
 * 主题的真实状态住在 useTheme（会直接改 DOM 令牌，其它页面也在读），
 * 这里只保留编辑中的表单副本，保存成功后才写回 useTheme。
 * 这样用户改了一半切走，不会把未保存的值渲染到全局。
 *
 * @returns {object} 表单、当前是否深色、可选强调色与字体、保存动作
 */
export function useAppearanceSettings() {
  const { isDark, loadTheme, saveTheme, themeMode, uiAccent, uiFontFamily, uiFontSize } = useTheme()

  const form = reactive({
    mode: themeMode.value,
    uiAccent: uiAccent.value,
    uiFontFamily: uiFontFamily.value,
    uiFontSize: uiFontSize.value,
  })

  /** 从主题状态回填表单（切换回本页或外部改了主题时调用） */
  function syncFromTheme() {
    form.mode = themeMode.value
    form.uiAccent = uiAccent.value
    form.uiFontFamily = uiFontFamily.value
    form.uiFontSize = uiFontSize.value
  }

  /** 保存当前表单 */
  async function persist() {
    await saveTheme({
      mode: form.mode,
      uiAccent: form.uiAccent,
      uiFontFamily: form.uiFontFamily,
      uiFontSize: form.uiFontSize,
    })
    ElMessage.success('外观已保存')
  }

  /**
   * 应用一组表单改动并立即保存
   * @param {object} patch 仅包含变更字段
   */
  async function applyPatch(patch) {
    Object.assign(form, patch || {})
    await persist()
  }

  /**
   * 点选强调色：先更新表单再保存，避免色块高亮与最终保存值不一致
   * @param {string} id 强调色标识
   */
  function pickAccent(id) {
    form.uiAccent = id
    persist()
  }

  return { isDark, form, loadTheme, syncFromTheme, persist, applyPatch, pickAccent }
}
