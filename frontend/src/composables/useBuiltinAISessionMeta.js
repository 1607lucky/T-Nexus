import { computed, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import * as App from '@/api/app'

// 会话标题的重命名与「沉淀」（存为 Skill / 流水线草稿）。
//
// 三件事都是「点一下、填个名、落盘」，文案与确认框集中在这里，
// 免得页面里散落三处 ElMessageBox.prompt。

const SUGGESTS_DEFAULT = [
  '列出已配置的服务器并看一眼系统概况',
  '帮我看看最近的流水线运行是否有失败',
  '解释一下当前待审批里在等什么',
]

/**
 * 标题、沉淀、建议问句
 * @param {object} deps 依赖
 * @param {() => string} deps.activeId 当前会话
 * @param {() => object|null} deps.activeSession 当前会话对象
 * @param {(id: string, title: string) => Promise<boolean>} deps.rename 重命名
 * @returns {object}
 */
export function useBuiltinAISessionMeta(deps) {
  const renaming = ref(false)
  const renameDraft = ref('')
  const suggestPrompts = ref([...SUGGESTS_DEFAULT])

  /** 进入重命名 */
  function startRename() {
    const s = deps.activeSession()
    if (!s) return
    renameDraft.value = s.title || ''
    renaming.value = true
  }

  /**
   * 提交重命名
   * @returns {Promise<void>}
   */
  async function commitRename() {
    if (!renaming.value || !deps.activeId()) return
    renaming.value = false
    const title = renameDraft.value.trim()
    if (!title || title === deps.activeSession()?.title) return
    await deps.rename(deps.activeId(), title)
  }

  /** 取消重命名（Esc） */
  function cancelRename() {
    renaming.value = false
  }

  /**
   * 沉淀为 Skill / 流水线草稿
   * @param {string} cmd 'skill' | 'pipeline'
   * @returns {Promise<void>}
   */
  async function saveAs(cmd) {
    const id = deps.activeId()
    if (!id) return
    try {
      if (cmd === 'skill') {
        const { value } = await ElMessageBox.prompt('Skill 名称（英文短名）', '沉淀为 Skill', {
          inputValue: `chat-${Date.now().toString(36).slice(-6)}`,
          confirmButtonText: '保存',
          cancelButtonText: '取消',
        })
        const name = await App.SaveBuiltinAIChatAsSkill(id, String(value || '').trim())
        ElMessage.success(`已保存 Skill：${name}`)
        return
      }
      if (cmd === 'pipeline') {
        const { value } = await ElMessageBox.prompt('流水线名称', '沉淀为流水线草稿', {
          inputValue: deps.activeSession()?.title || '对话草稿',
          confirmButtonText: '保存',
          cancelButtonText: '取消',
        })
        const p = await App.SaveBuiltinAIChatAsPipelineDraft(id, String(value || '').trim())
        ElMessage.success(`已保存流水线草稿：${p?.name || p?.id || 'ok'}（默认未启用）`)
      }
    } catch (e) {
      // 用户取消不是错误
      if (e === 'cancel' || e === 'close') return
      ElMessage.error(friendlyError(e, '沉淀失败'))
    }
  }

  /**
   * 按已配置的服务器 / 流水线补充建议问句
   * @returns {Promise<void>}
   */
  async function refreshSuggests() {
    const list = [...SUGGESTS_DEFAULT]
    try {
      const servers = (await App.ListServers()) || []
      const alias = servers[0]?.alias || servers[0]?.name || ''
      if (alias) list.unshift(`看一下服务器 ${alias} 的系统概况`)
    } catch { /* 建议列表是锦上添花，取不到就不补 */ }
    try {
      const pipes = (await App.ListPipelines()) || []
      const name = pipes[0]?.name || ''
      if (name) list.splice(1, 0, `检查流水线「${name}」最近一次运行`)
    } catch { /* 同上 */ }
    suggestPrompts.value = [...new Set(list)].slice(0, 5)
  }

  /**
   * 当前是否有可沉淀的内容（供按钮禁用）
   * @param {Array<object>} messages 消息列表
   * @returns {boolean}
   */
  function canSaveAs(messages) {
    return !!deps.activeId() && (messages || []).length > 0
  }

  const hasSuggests = computed(() => suggestPrompts.value.length > 0)

  return {
    SUGGESTS_DEFAULT,
    renaming, renameDraft, suggestPrompts, hasSuggests,
    startRename, commitRename, cancelRename, saveAs, refreshSuggests, canSaveAs,
  }
}
