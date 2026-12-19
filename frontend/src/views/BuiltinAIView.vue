<template>
  <div class="view-page ai-page" @contextmenu.prevent>
    <AiPageHeader
      :quota="quota"
      :conn="conn"
      :running="running"
      :panel="panel"
      :run-label="runLabel"
      @panel="switchPanel"
    />

    <div class="page-scroll">
      <div v-show="panel === 'settings'" class="ai-pane ai-pane--scroll">
        <BuiltinAISettingsPanel
          v-model:preview-open="promptPreviewOpen"
          :form="form"
          :settings="settings"
          :testing="testing"
          :effective-prompt="systemPrompt"
          @patch="patchForm"
          @persist="persistOther"
          @test-conn="testConn"
          @api-key-focus="onApiKeyFocus"
          @api-key-input="onApiKeyInput"
          @api-key-blur="onApiKeyBlur"
          @restore-default="restoreDefaultPrompt"
          @select-profile="selectProfile"
          @save-profile="saveCurrentAsProfile"
          @delete-profile="deleteActiveProfile"
        />
      </div>

      <div v-show="panel === 'chat'" class="ai-pane ai-pane--chat">
        <div class="ai-chat-layout" :class="{ 'sess-collapsed': sessCollapsed }">
          <SessionSidebar
            v-if="!sessCollapsed"
            ref="sidebarRef"
            :sessions="sessionList"
            :active-id="activeId"
            :running="running"
            :select-mode="selectMode"
            :selected-ids="selectedIds"
            :deleting="deleting"
            :all-selected="allSelected"
            :some-selected="someSelected"
            @new="newSession"
            @enter-select="enterSelect"
            @exit-select="exitSelect"
            @collapse="sessCollapsed = true"
            @toggle-all="toggleSelectAll"
            @remove-selected="onRemoveSelected"
            @pick="onSessionClick"
            @toggle-select="toggleSelect"
            @toggle-pin="togglePin"
          />

          <section class="ai-main app-card">
            <ChatHeader
              :collapsed="sessCollapsed"
              :active-id="activeId"
              :title="activeSession?.title || '未选择对话'"
              :subtitle="chatSubtitleWithTokens"
              :renaming="renaming"
              :rename-draft="renameDraft"
              :can-save-as="canSaveAsComputed"
              :can-export="messages.length > 0"
              :profiles="settings.profiles || []"
              :active-profile-id="settings.activeProfileId || ''"
              :running="running"
              @expand="sessCollapsed = false"
              @start-rename="startRename"
              @commit-rename="commitRename"
              @cancel-rename="cancelRename"
              @update:rename-draft="(v) => (renameDraft = v)"
              @save-as="saveAs"
              @export-md="exportActiveSession"
              @select-profile="selectProfile"
              @go-settings="switchPanel('settings')"
            />

            <div v-if="!settings.enabled" class="ai-banner">
              尚未启用。请先到「模型设置」配置接口并开启。外部编辑器仍走「MCP 接入」。
              <el-button link type="primary" @click="switchPanel('settings')">去设置</el-button>
            </div>
            <div v-else-if="activeSession?.truncated" class="ai-banner warn">
              本会话较早消息已按上限截断（约 {{ settings.maxMessages || 200 }} 条），仅保留最近内容。
            </div>
            <div v-else-if="quotaExhausted" class="ai-banner warn">
              今日对话配额已用完（{{ settings.dailyChatUsed }}/{{ settings.dailyChatQuota }}），明日自动重置。
            </div>

            <MessageList
              ref="listRef"
              :blocks="blocks"
              :suggests="suggestPrompts"
              :enabled="settings.enabled"
              :running="running"
              :thinking-hint="hint"
              :streaming-text="streamingText"
              :streaming-reasoning="streamingReasoning"
              :reason-open="streamReasonOpen"
              :show-jump-bottom="showJumpBottom"
              :editing-id="editingId"
              :edit-draft="editDraft"
              :saving-edit="savingEdit"
              :is-group-open="isToolGroupOpen"
              :is-tool-expanded="isToolExpanded"
              :is-reason-expanded="isReasonExpanded"
              @scroll-state="onScrollState"
              @force-bottom="forceScrollBottom"
              @code-copy="onCodeCopy"
              @copy="copyText"
              @use-suggest="useSuggest"
              @toggle-group="toggleToolGroup"
              @toggle-tool="toggleToolExpand"
              @go-approvals="goApprovals"
              @toggle-reason="toggleReasonExpand"
              @toggle-stream-reason="streamReasonOpen = !streamReasonOpen"
              @regenerate="regenerate"
              @start-edit="startEdit"
              @continue="onContinue"
              @retry="retryLast"
              @cancel-edit="cancelEdit"
              @commit-edit="commitEdit"
              @update:edit-draft="(v) => (editDraft = v)"
            />

            <RunBar
              :running="running"
              :show-continue="showContinue"
              :status-label="runStatus"
              :elapsed-label="elapsed"
              :can-queue="queueable"
              @enqueue="enqueueDraft"
              @stop="stop"
              @continue="onContinue"
              @retry="retryLast"
            />

            <QueuePanel
              :items="activeQueue"
              :enabled="settings.enabled"
              :dispatching="dispatching"
              :sending-id="sendingQueueId"
              :edit-id="queueEditId"
              :edit-text="queueEditText"
              @send-all="sendAllQueuedNow"
              @clear="onClearQueue"
              @commit-edit="onCommitQueueEdit"
              @start-edit="startQueueEdit"
              @move="onMoveQueue"
              @send-one="sendQueuedNow"
              @remove="onRemoveQueued"
              @update:edit-text="(v) => (queueEditText = v)"
            />

            <Composer
              :draft="draft"
              :placeholder="placeholder"
              :enabled="settings.enabled"
              :running="running"
              :can-send="sendable"
              :can-queue="queueable"
              :dispatching="dispatching"
              @update:draft="(v) => (draft = v)"
              @keydown="onComposerKeydown"
              @send="send"
              @enqueue="enqueueDraft"
            />
          </section>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import AiPageHeader from '../components/builtin-ai/AiPageHeader.vue'
import BuiltinAISettingsPanel from '../components/builtin-ai/BuiltinAISettingsPanel.vue'
import ChatHeader from '../components/builtin-ai/ChatHeader.vue'
import SessionSidebar from '../components/builtin-ai/SessionSidebar.vue'
import MessageList from '../components/builtin-ai/MessageList.vue'
import RunBar from '../components/builtin-ai/RunBar.vue'
import QueuePanel from '../components/builtin-ai/QueuePanel.vue'
import Composer from '../components/builtin-ai/Composer.vue'
import { useBuiltinAISettings } from '../composables/useBuiltinAISettings'
import { useBuiltinAISessions } from '../composables/useBuiltinAISessions'
import { useBuiltinAIChatStream } from '../composables/useBuiltinAIChatStream'
import { useBuiltinAIQueue } from '../composables/useBuiltinAIQueue'
import { useBuiltinAIRun } from '../composables/useBuiltinAIRun'
import { useBuiltinAIMessageActions } from '../composables/useBuiltinAIMessageActions'
import { useBuiltinAISessionMeta } from '../composables/useBuiltinAISessionMeta'
import { exportSessionMarkdown, formatTokenCount } from '../utils/builtinAiPage'
import { useBuiltinAIShell } from '../composables/useBuiltinAIShell'
import { useBuiltinAIPage } from '../composables/useBuiltinAIPage'

// 这一页只负责装配：
// 设置 · 会话 · 流式缓冲 · 待发队列 · 一轮生成状态机 · 消息操作 · 标题/沉淀 · 页面外壳 · 页面派生。
// 展示在 components/builtin-ai/，纯判断在 utils/builtinAiEvents|Messages|Page（都有单测）。

const props = defineProps({ active: { type: Boolean, default: false } })
const emit = defineEmits(['navigate'])

const sidebarRef = ref(null)
const listRef = ref(null)
let offEvent = null

// --- 设置 ---
const {
  settings, form, testing, connState,
  loadSettings,
  persistOther, restoreDefaultPrompt,
  onApiKeyFocus, onApiKeyInput, onApiKeyBlur, testConn, loadConnState,
  selectProfile, saveCurrentAsProfile, deleteActiveProfile,
} = useBuiltinAISettings({ onError: (msg) => ElMessage.error(msg) })

// --- 流式缓冲 ---
const stream = useBuiltinAIChatStream({
  currentText: () => (sessions.activeId.value ? stream.textOf(sessions.activeId.value).text.length : 0),
  onFlush: () => run.applyStreamBuffers(),
})
const { streamingText, streamingReasoning } = stream

// --- 页面外壳（滚动/折叠/快捷键） ---
const shell = useBuiltinAIShell({
  isActive: () => props.active,
  selectedIds: () => [...sessions.selectedIds.value],
  removeSessions: () => sessions.removeSelected(),
  onActiveRemoved: () => run.resetRunState(),
  scrollBottom: () => listRef.value?.scrollToBottom(),
  messageCount: () => sessions.messages.value.length,
  isRunning: () => run.running.value,
  onStop: () => run.stop(),
  onSearchFocus: () => nextTick(() => sidebarRef.value?.focusSearch?.()),
})
const {
  sessCollapsed, showJumpBottom, onScrollState,
  forceScrollBottom, setFollowing, resetExpanded,
  isToolExpanded, toggleToolExpand, isReasonExpanded, toggleReasonExpand, collapseReasonOf,
  isToolGroupOpen, toggleToolGroup, copyText, onGlobalKeydown,
} = shell

// --- 会话 ---
const sessions = useBuiltinAISessions({
  onError: (msg) => ElMessage.error(msg),
  onBeforeSelect: () => clearStream(),
  onAfterMessages: (s) => run.restoreForSession(s),
})
const {
  sessions: sessionList, activeId, messages, selectMode, selectedIds, deleting,
  activeSession, allSelected, someSelected,
  markRunning, refresh: refreshSessions, fetchSession, create: createSession,
  select: selectRaw, patchSession, rename: renameSession, togglePin,
  enterSelect, exitSelect, toggleSelect, toggleSelectAll,
} = sessions

// --- 待发队列 ---
const queue = useBuiltinAIQueue()
const {
  editId: queueEditId, editText: queueEditText,
  load: loadQueues, removeQueued, clearQueue,
  moveQueue, startEdit: startQueueEdit, commitEdit: commitQueueCommit,
} = queue

// --- 一轮生成 ---
const run = useBuiltinAIRun({
  activeId: () => activeId.value,
  messages: () => messages.value,
  setMessages: (list) => { messages.value = list },
  patchSession,
  markRunning,
  refreshSessions,
  fetchSession,
  isEnabled: () => settings.enabled,
  stream,
  queue,
  scrollBottom: () => listRef.value?.scrollToBottom(),
  isFollowing: () => shell.stickToBottom.value,
  setFollowing,
  clearBubble: () => clearStream(),
  onAssistantFlushed: (id) => collapseReasonOf(id),
  reloadSettings: () => loadSettings(),
})
const {
  running, dispatching, sendingQueueId,
  stopRunClock, onAIEvent,
  sendAllQueuedNow, sendQueuedNow, stop,
} = run

// --- 消息操作 ---
const {
  editingId, editDraft, savingEdit,
  startEdit, cancelEdit, commitEdit, regenerate, retryLast, continueChat,
} = useBuiltinAIMessageActions({
  activeId: () => activeId.value,
  setMessages: (list) => { messages.value = list },
  fetchSession,
  beginFreshRun: () => run.beginFreshRun(),
  restoreForSession: (s) => run.restoreForSession(s),
  setRunning: (v) => run.setRunning(v),
})

// --- 标题 / 沉淀 / 建议 ---
const {
  renaming, renameDraft, suggestPrompts,
  startRename, commitRename, cancelRename, saveAs, refreshSuggests, canSaveAs,
} = useBuiltinAISessionMeta({
  activeId: () => activeId.value,
  activeSession: () => activeSession.value,
  rename: (id, title) => renameSession(id, title),
})
const canSaveAsComputed = computed(() => canSaveAs(messages.value))

// --- 页面派生与输入动作 ---
const {
  panel,
  promptPreviewOpen,
  draft,
  streamReasonOpen,
  quota,
  quotaExhausted,
  conn,
  summary,
  systemPrompt,
  contextUsage,
  elapsed,
  runStatus,
  hint,
  showContinue,
  sendable,
  queueable,
  placeholder,
  blocks,
  activeQueue,
  clearStream,
  enqueueDraft,
  send,
  onContinue,
  onComposerKeydown,
  onCodeCopy,
  useSuggest,
  patchForm,
  noticeModelSwitch,
} = useBuiltinAIPage({
  settings,
  form,
  connState,
  stream,
  run,
  sessions: { activeId, messages, activeSession },
  queue,
  shell: { ...shell, copyText },
  actions: { newSession, continueChat },
})

const runLabel = computed(() => `${runStatus.value} · ${elapsed.value}`)
const chatSubtitle = computed(() => `${summary.value} · 上下文 ${contextUsage.value}`)
const chatSubtitleWithTokens = computed(() => {
  const tok = formatTokenCount(activeSession.value?.totalTokens)
  return tok ? `${chatSubtitle.value} · ${tok} tokens` : chatSubtitle.value
})

function exportActiveSession() {
  if (!activeSession.value || !messages.value.length) return
  const md = exportSessionMarkdown({ ...activeSession.value, messages: messages.value })
  const blob = new Blob([md], { type: 'text/markdown;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${(activeSession.value.title || 'chat').replace(/[\\/:*?"<>|]/g, '_')}.md`
  a.click()
  URL.revokeObjectURL(url)
  ElMessage.success('已导出 Markdown')
}

/** 新建会话 */
async function newSession() {
  await createSession()
}

/**
 * 切到指定面板
 * @param {'chat'|'settings'} next 目标面板
 */
function switchPanel(next) {
  panel.value = next
}

/**
 * 切换会话（清折叠态后重新滚到底）
 * @param {string} id 会话 id
 */
async function selectSession(id) {
  resetExpanded()
  await selectRaw(id)
  await nextTick()
  shell.scrollBottom()
}

/**
 * 列表点击：批量管理下是勾选，否则切换
 * @param {string} id 会话 id
 */
function onSessionClick(id) {
  if (selectMode.value) {
    toggleSelect(id, !selectedIds.value.includes(id))
    return
  }
  selectSession(id)
}

/**
 * 队列上移/下移（面板只发位置，会话 id 由这里补）
 * @param {number} idx 当前序号
 * @param {number} delta 位移
 */
function onMoveQueue(idx, delta) {
  moveQueue(activeId.value, idx, delta)
}

/**
 * 移除某个队列项
 * @param {string} id 队列项
 */
function onRemoveQueued(id) {
  removeQueued(activeId.value, id)
}

/**
 * 提交队列行内编辑（面板只发队列项 id）
 * @param {string} id 队列项 id
 */
function onCommitQueueEdit(id) {
  commitQueueCommit(activeId.value, id)
}

/** 清空当前会话队列 */
function onClearQueue() {
  clearQueue(activeId.value)
}

/** 删除选中会话 */
function onRemoveSelected() {
  shell.removeSelected()
}

/** 跳审批页 */
function goApprovals() {
  emit('navigate', { view: 'approvals', from: 'ai' })
}

// --- 生命周期 ---
watch(() => props.active, async (v) => {
  if (!v) return
  await loadSettings()
  await refreshSessions()
  refreshSuggests()
  if (!sessionList.value.length && settings.enabled) await newSession()
}, { immediate: true })

watch(() => settings.model, (n) => {
  noticeModelSwitch(n)
})

watch(panel, async (p, prev) => {
  if (prev === 'settings' && p === 'chat') await loadSettings()
})

onMounted(() => {
  loadQueues()
  loadConnState()
  offEvent = EventsOn('builtin-ai:event', onAIEvent)
  window.addEventListener('keydown', onGlobalKeydown)
})
onUnmounted(() => {
  if (typeof offEvent === 'function') offEvent()
  window.removeEventListener('keydown', onGlobalKeydown)
  stopRunClock()
  // 离开页面时把节拍定时器收掉，避免组件卸载后还在写响应式变量
  clearStream()
})
</script>
