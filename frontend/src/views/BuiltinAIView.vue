<template>
  <div class="view-page ai-page" @contextmenu.prevent>
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">内置 AI</h2>
          <p class="page-desc">本机对话助手 · 工具走策略与审批 · 密钥加密落盘</p>
        </div>
        <div class="head-actions">
          <span v-if="quotaLabel" class="ai-quota-chip">{{ quotaLabel }}</span>
          <span v-if="connChip" class="ai-conn-chip" :class="connChip.ok ? 'ok' : 'bad'" :title="connChip.detail">{{ connChip.label }}</span>
          <span v-if="running && panel === 'chat'" class="ai-run-chip">
            <span class="ai-run-pulse" aria-hidden="true" />
            {{ runStatusLabel }} · {{ elapsedLabel }}
          </span>
          <el-button size="small" :type="panel === 'chat' ? 'primary' : 'default'" @click="panel = 'chat'">对话</el-button>
          <el-button size="small" :type="panel === 'settings' ? 'primary' : 'default'" @click="goSettings">模型设置</el-button>
        </div>
      </div>
    </header>

    <div class="page-scroll" :class="{ 'is-settings': panel === 'settings', 'is-chat': panel === 'chat' }">
      <div v-show="panel === 'settings'" class="ai-pane ai-pane--scroll">
        <BuiltinAISettingsPanel
          v-model:preview-open="promptPreviewOpen"
          :form="form"
          :settings="settings"
          :testing="testing"
          :effective-prompt="effectiveSystemPrompt"
          @persist="persistOther"
          @test-conn="testConn"
          @api-key-focus="onApiKeyFocus"
          @api-key-input="onApiKeyInput"
          @api-key-blur="onApiKeyBlur"
          @restore-default="restoreDefaultPrompt"
        />
      </div>

      <div v-show="panel === 'chat'" class="ai-pane ai-pane--chat">
        <div class="ai-chat-layout" :class="{ 'sess-collapsed': sessCollapsed }">
          <aside class="ai-sess">
            <div class="ai-sess-toolbar">
              <el-button type="primary" size="small" class="ai-new" :disabled="selectMode" @click="newSession">新建</el-button>
              <el-button
                v-if="!selectMode"
                size="small"
                :disabled="!sessions.length"
                @click="enterSelectMode"
              >管理</el-button>
              <el-button v-else size="small" @click="exitSelectMode">完成</el-button>
              <el-button size="small" text class="ai-sess-collapse" title="收起列表" @click="sessCollapsed = true">
                <el-icon :size="14"><DArrowLeft /></el-icon>
              </el-button>
            </div>
            <el-input
              ref="sessSearchRef"
              v-model="sessQuery"
              size="small"
              clearable
              placeholder="搜索对话 ⌘F"
              class="ai-sess-search"
            />
            <div v-if="selectMode" class="ai-sess-batch">
              <el-checkbox
                :model-value="allSelected"
                :indeterminate="someSelected && !allSelected"
                @change="toggleSelectAll"
              >全选</el-checkbox>
              <el-button
                type="danger"
                size="small"
                plain
                :disabled="!selectedIds.length"
                :loading="deleting"
                @click="removeSelected"
              >删除 ({{ selectedIds.length }})</el-button>
            </div>
            <div
              v-for="s in filteredSessions"
              :key="s.id"
              class="ai-sess-item"
              :class="{ on: !selectMode && s.id === activeId, picked: selectMode && selectedIds.includes(s.id), err: !!s.lastError }"
              @click="onSessionClick(s.id)"
            >
              <el-checkbox
                v-if="selectMode"
                :model-value="selectedIds.includes(s.id)"
                @click.stop
                @change="(v) => toggleSelect(s.id, v)"
              />
              <div class="ai-sess-main">
                <div class="ai-sess-title-row">
                  <el-icon v-if="s.pinned" class="ai-pin" :size="12" title="已置顶"><StarFilled /></el-icon>
                  <div class="ai-sess-title">{{ s.title || '未命名对话' }}</div>
                </div>
                <div class="ai-sess-meta">
                  <span class="ai-sess-time">{{ formatSessTime(s.updatedAt) }}</span>
                  <span v-if="s.preview" class="ai-sess-preview">{{ s.preview }}</span>
                </div>
              </div>
              <button
                v-if="!selectMode"
                type="button"
                class="ai-sess-pin-btn"
                :title="s.pinned ? '取消置顶' : '置顶'"
                @click.stop="togglePin(s)"
              >
                <el-icon :size="14"><StarFilled v-if="s.pinned" /><Star v-else /></el-icon>
              </button>
              <span v-if="s.running || (running && s.id === activeId)" class="ai-sess-run" title="生成中" />
              <span v-else-if="s.lastError" class="ai-sess-err" title="最近失败" />
            </div>
            <p v-if="!filteredSessions.length" class="ai-empty">{{ sessions.length ? '无匹配对话' : '暂无对话' }}</p>
          </aside>
          <section class="ai-main app-card">
            <div class="ai-main-bar">
              <el-button
                v-if="sessCollapsed"
                size="small"
                text
                class="ai-sess-expand"
                title="展开列表"
                @click="sessCollapsed = false"
              >
                <el-icon :size="14"><DArrowRight /></el-icon>
              </el-button>
              <div class="ai-main-title-wrap">
                <input
                  v-if="renaming"
                  v-model="renameDraft"
                  class="ai-rename-input"
                  maxlength="80"
                  @keydown.enter.prevent="commitRename"
                  @keydown.esc.prevent="renaming = false"
                  @blur="commitRename"
                />
                <button
                  v-else
                  type="button"
                  class="ai-main-title"
                  :disabled="!activeId"
                  title="点击重命名"
                  @click="startRename"
                >{{ activeSession?.title || '未选择对话' }}</button>
                <span class="ai-main-sub">
                  {{ settings.model || '未配置模型' }}
                  · {{ settings.allowTools ? (settings.allowMutating ? '工具含改动' : '仅只读工具') : '无工具' }}
                  · 上下文 {{ contextUsageLabel }}
                </span>
              </div>
              <el-dropdown v-if="activeId && messages.length" trigger="click" @command="onSaveAs">
                <el-button size="small" plain :disabled="running">沉淀</el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="skill">存为 Skill</el-dropdown-item>
                    <el-dropdown-item command="pipeline">存为流水线草稿</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
              <el-button size="small" plain :disabled="!activeId" @click="goSettings">模型</el-button>
            </div>
            <div v-if="!settings.enabled" class="ai-banner">
              尚未启用。请先到「模型设置」配置接口并开启。外部编辑器仍走「MCP 接入」。
              <el-button link type="primary" @click="panel = 'settings'">去设置</el-button>
            </div>
            <div v-else-if="activeSession?.truncated" class="ai-banner warn">
              本会话较早消息已按上限截断（约 {{ settings.maxMessages || 200 }} 条），仅保留最近内容。
            </div>
            <div v-else-if="quotaExhausted" class="ai-banner warn">
              今日对话配额已用完（{{ settings.dailyChatUsed }}/{{ settings.dailyChatQuota }}），明日自动重置。
            </div>
            <div ref="scrollEl" class="ai-msgs" @scroll="onMsgsScroll" @click="onMsgsClick">
              <div v-if="!messages.length && !running && settings.enabled" class="ai-empty-guide">
                <p class="ai-empty-lead">可以从这些事问起</p>
                <div class="ai-suggests">
                  <button
                    v-for="q in suggestPrompts"
                    :key="q"
                    type="button"
                    class="ai-suggest"
                    @click="useSuggest(q)"
                  >{{ q }}</button>
                </div>
              </div>
              <div
                v-for="block in displayBlocks"
                :key="block.id"
                class="ai-msg"
                :class="block.type === 'tools' ? 'tool' : [block.msg.role, { error: isErrorMsg(block.msg), paused: isPausedMsg(block.msg), interrupted: !!block.msg.interrupted }]"
              >
                <template v-if="block.type === 'tools'">
                  <div class="ai-timeline-rail" aria-hidden="true" />
                  <button
                    type="button"
                    class="ai-tool-group-chip"
                    @click="toggleToolGroup(block.id)"
                  >
                    <span class="ai-tool-chip-label">本轮调用了 {{ block.items.length }} 个工具</span>
                    <span class="ai-tool-chip-hint">{{ isToolGroupOpen(block.id) ? '收起' : '展开' }}</span>
                  </button>
                  <div v-if="isToolGroupOpen(block.id)" class="ai-tool-group">
                    <div v-for="tm in block.items" :key="tm.id" class="ai-tool-group-item" :data-tool-id="tm.id">
                      <button
                        type="button"
                        class="ai-tool-chip"
                        :class="{ pending: isToolPending(tm), approval: toolNeedsApproval(tm) }"
                        @click="toggleToolExpand(tm.id)"
                      >
                        <span v-if="isToolPending(tm)" class="ai-run-pulse sm" aria-hidden="true" />
                        <span class="ai-tool-chip-label">工具 · {{ tm.tool || '未知' }}</span>
                        <span class="ai-tool-chip-hint">{{ toolHint(tm) }}</span>
                      </button>
                      <div v-if="tm.toolArgs" class="ai-tool-args" :title="tm.toolArgs">{{ clipArgs(tm.toolArgs) }}</div>
                      <div v-if="toolNeedsApproval(tm) || tm.approvalId" class="ai-approval-hint">
                        {{ tm.approvalId ? `等待审批 #${shortId(tm.approvalId)}` : '需要人工审批' }}
                        <el-button link type="primary" size="small" @click.stop="goApprovals">去审批</el-button>
                      </div>
                      <pre v-if="isToolExpanded(tm.id) && !isToolPending(tm)" class="ai-body ai-tool-body">{{ tm.content || '（无输出）' }}</pre>
                    </div>
                  </div>
                </template>
                <template v-else-if="block.msg.role === 'tool'">
                  <div class="ai-timeline-rail" aria-hidden="true" />
                  <button
                    type="button"
                    class="ai-tool-chip"
                    :data-tool-id="block.msg.id"
                    :class="{ pending: isToolPending(block.msg), approval: toolNeedsApproval(block.msg) }"
                    @click="toggleToolExpand(block.msg.id)"
                  >
                    <span v-if="isToolPending(block.msg)" class="ai-run-pulse sm" aria-hidden="true" />
                    <span class="ai-tool-chip-label">工具 · {{ block.msg.tool || '未知' }}</span>
                    <span class="ai-tool-chip-hint">{{ toolHint(block.msg) }}</span>
                  </button>
                  <div v-if="block.msg.toolArgs" class="ai-tool-args" :title="block.msg.toolArgs">{{ clipArgs(block.msg.toolArgs) }}</div>
                  <div v-if="toolNeedsApproval(block.msg) || block.msg.approvalId" class="ai-approval-hint">
                    {{ block.msg.approvalId ? `等待审批 #${shortId(block.msg.approvalId)}` : '需要人工审批' }}
                    <el-button link type="primary" size="small" @click.stop="goApprovals">去审批</el-button>
                  </div>
                  <pre v-if="isToolExpanded(block.msg.id) && !isToolPending(block.msg)" class="ai-body ai-tool-body">{{ block.msg.content || '（无输出）' }}</pre>
                  <div v-if="isToolExpanded(block.msg.id) && !isToolPending(block.msg)" class="ai-msg-actions">
                    <el-tooltip content="复制结果" placement="top">
                      <button type="button" class="ai-act" aria-label="复制结果" @click="copyText(block.msg.content)">
                        <el-icon :size="14"><CopyDocument /></el-icon>
                      </button>
                    </el-tooltip>
                  </div>
                </template>
                <template v-else>
                  <div class="ai-msg-meta">
                    <span v-if="block.msg.interrupted" class="ai-interrupted-badge">已中断</span>
                    <span v-if="block.msg.at" class="ai-msg-time">{{ formatMsgTime(block.msg.at) }}</span>
                  </div>
                  <button
                    v-if="block.msg.role === 'assistant' && block.msg.reasoning"
                    type="button"
                    class="ai-reason-chip"
                    @click="toggleReasonExpand(block.msg.id)"
                  >
                    <span class="ai-reason-chip-label">思考</span>
                    <span class="ai-reason-chip-hint">{{ isReasonExpanded(block.msg.id) ? '收起' : '展开' }}</span>
                  </button>
                  <pre
                    v-if="block.msg.role === 'assistant' && block.msg.reasoning && isReasonExpanded(block.msg.id)"
                    class="ai-body ai-reason-body"
                  >{{ block.msg.reasoning }}</pre>
                  <div
                    v-if="editingId === block.msg.id"
                    class="ai-edit-box"
                  >
                    <el-input v-model="editDraft" type="textarea" :autosize="{ minRows: 2, maxRows: 10 }" />
                    <div class="ai-msg-actions on">
                      <el-button size="small" @click="cancelEdit">取消</el-button>
                      <el-button size="small" type="primary" :loading="editing" @click="commitEdit(block.msg)">保存并发送</el-button>
                    </div>
                  </div>
                  <template v-else>
                    <div
                      v-if="isMarkdownRole(block.msg.role)"
                      class="ai-body ai-md"
                      v-html="renderMarkdown(block.msg.content)"
                    />
                    <pre v-else class="ai-body">{{ block.msg.content }}</pre>
                  </template>
                  <div v-if="editingId !== block.msg.id" class="ai-msg-actions">
                    <el-tooltip content="复制" placement="top">
                      <button type="button" class="ai-act" aria-label="复制" @click="copyText(block.msg.content)">
                        <el-icon :size="14"><CopyDocument /></el-icon>
                      </button>
                    </el-tooltip>
                    <el-tooltip v-if="block.msg.role === 'assistant' && block.msg.reasoning" content="复制思考" placement="top">
                      <button type="button" class="ai-act" aria-label="复制思考" @click="copyText(block.msg.reasoning)">
                        <el-icon :size="14"><Notebook /></el-icon>
                      </button>
                    </el-tooltip>
                    <el-tooltip v-if="block.msg.role === 'assistant' && !running" content="重新生成" placement="top">
                      <button type="button" class="ai-act" aria-label="重新生成" @click="regenerate(block.msg)">
                        <el-icon :size="14"><RefreshRight /></el-icon>
                      </button>
                    </el-tooltip>
                    <el-tooltip v-if="block.msg.role === 'user' && !running" content="编辑重发" placement="top">
                      <button type="button" class="ai-act" aria-label="编辑重发" @click="startEdit(block.msg)">
                        <el-icon :size="14"><EditPen /></el-icon>
                      </button>
                    </el-tooltip>
                    <el-tooltip v-if="isPausedMsg(block.msg) && !running" content="继续（保留上下文）" placement="top">
                      <button type="button" class="ai-act" aria-label="继续" @click="continueChat">
                        <el-icon :size="14"><VideoPlay /></el-icon>
                      </button>
                    </el-tooltip>
                    <el-tooltip v-if="(isErrorMsg(block.msg) || isPausedMsg(block.msg)) && !running" content="重试（从头再来）" placement="top">
                      <button type="button" class="ai-act" aria-label="重试" @click="retryLast">
                        <el-icon :size="14"><Refresh /></el-icon>
                      </button>
                    </el-tooltip>
                  </div>
                </template>
              </div>
              <div v-if="streamingReasoning || streamingText" class="ai-msg assistant">
                <button
                  v-if="streamingReasoning"
                  type="button"
                  class="ai-reason-chip live"
                  @click="streamReasonOpen = !streamReasonOpen"
                >
                  <span class="ai-run-pulse sm" aria-hidden="true" />
                  <span class="ai-reason-chip-label">思考</span>
                  <span class="ai-reason-chip-hint">{{ streamReasonOpen ? '收起' : '展开' }}</span>
                </button>
                <pre
                  v-if="streamingReasoning && streamReasonOpen"
                  class="ai-body ai-reason-body live"
                >{{ streamingReasoning }}</pre>
                <div v-if="streamingText" class="ai-body ai-md ai-streaming">
                  <div v-html="renderMarkdown(streamingText)" />
                  <span class="ai-caret" aria-hidden="true" />
                </div>
                <div v-else-if="!streamingText && streamingReasoning" class="ai-think-chip">
                  <span class="ai-run-pulse sm" aria-hidden="true" />
                  <span>{{ thinkingHint }}</span>
                </div>
              </div>
              <div v-else-if="running" class="ai-msg assistant">
                <div class="ai-think-chip">
                  <span class="ai-run-pulse sm" aria-hidden="true" />
                  <span>{{ thinkingHint }}</span>
                </div>
              </div>
              <button
                v-if="showJumpBottom"
                type="button"
                class="ai-jump-bottom"
                @click="forceScrollBottom"
              >回到底部</button>
            </div>
            <div v-if="running" class="ai-run-bar">
              <div class="ai-run-bar-main">
                <span class="ai-run-pulse" aria-hidden="true" />
                <div class="ai-run-bar-copy">
                  <strong>{{ runStatusLabel }}</strong>
                  <span>已用时 {{ elapsedLabel }}</span>
                </div>
              </div>
              <el-button size="small" plain :disabled="!draft.trim()" @click="enqueueFromDraft">加入队列</el-button>
              <el-button type="danger" size="small" plain @click="stop">停止</el-button>
            </div>
            <div v-else-if="showContinueBar" class="ai-run-bar ai-continue-bar">
              <div class="ai-run-bar-main">
                <div class="ai-run-bar-copy">
                  <strong>{{ continueBarTitle }}</strong>
                  <span>继续会保留已有工具结果；重试会丢掉本轮并从头发送</span>
                </div>
              </div>
              <el-button type="primary" size="small" @click="continueChat">继续</el-button>
              <el-button size="small" plain @click="retryLast">重试</el-button>
            </div>
            <div v-if="activeQueue.length" class="ai-queue">
              <div class="ai-queue-head">
                <span>待发送队列 · {{ activeQueue.length }}</span>
                <div class="ai-queue-head-actions">
                  <el-button link type="primary" size="small" :disabled="!!sendingQueueId || dispatching" @click="sendAllQueuedNow">全部发送</el-button>
                  <el-button link type="danger" size="small" @click="clearQueue">清空</el-button>
                </div>
              </div>
              <div v-for="(item, idx) in activeQueue" :key="item.id" class="ai-queue-item">
                <span class="ai-queue-idx">{{ idx + 1 }}</span>
                <el-input
                  v-if="queueEditId === item.id"
                  v-model="queueEditText"
                  size="small"
                  class="ai-queue-edit"
                  @keydown.enter.prevent="commitQueueEdit(item.id)"
                  @blur="commitQueueEdit(item.id)"
                />
                <span
                  v-else
                  class="ai-queue-text"
                  :title="item.text"
                  @dblclick="startQueueEdit(item)"
                >{{ item.text }}</span>
                <el-tooltip content="上移" placement="top">
                  <el-button class="ai-queue-icon-btn" text size="small" :disabled="idx === 0" @click="moveQueue(idx, -1)">↑</el-button>
                </el-tooltip>
                <el-tooltip content="下移" placement="top">
                  <el-button class="ai-queue-icon-btn" text size="small" :disabled="idx === activeQueue.length - 1" @click="moveQueue(idx, 1)">↓</el-button>
                </el-tooltip>
                <el-tooltip content="马上发送" placement="top">
                  <el-button
                    class="ai-queue-icon-btn"
                    text
                    type="primary"
                    size="small"
                    :disabled="!settings.enabled || !!sendingQueueId"
                    :loading="sendingQueueId === item.id"
                    @click="sendQueuedNow(item.id)"
                  >
                    <el-icon :size="16"><VideoPlay /></el-icon>
                  </el-button>
                </el-tooltip>
                <el-tooltip content="移除" placement="top">
                  <el-button
                    class="ai-queue-icon-btn"
                    text
                    size="small"
                    @click="removeQueued(item.id)"
                  >
                    <el-icon :size="16"><Close /></el-icon>
                  </el-button>
                </el-tooltip>
              </div>
            </div>
            <div class="ai-composer">
              <el-input
                v-model="draft"
                type="textarea"
                :autosize="{ minRows: 2, maxRows: 8 }"
                :placeholder="composerPlaceholder"
                :disabled="!settings.enabled"
                @keydown="onKeydown"
              />
              <div class="ai-composer-actions">
                <el-button
                  v-if="running"
                  size="small"
                  :disabled="!canQueue"
                  @click="enqueueFromDraft"
                >加入队列</el-button>
                <el-button
                  v-else
                  type="primary"
                  size="small"
                  :disabled="!canSend"
                  :loading="dispatching"
                  @click="send"
                >发送</el-button>
              </div>
            </div>
          </section>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import {
  Close,
  CopyDocument,
  DArrowLeft,
  DArrowRight,
  EditPen,
  Notebook,
  Refresh,
  RefreshRight,
  Star,
  StarFilled,
  VideoPlay,
} from '@element-plus/icons-vue'
import { codeTextFromCopyButton, renderMarkdown } from '../utils/markdown'
import { ElMessage, ElMessageBox } from 'element-plus'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { friendlyError } from '../utils/errorMessage'
import BuiltinAISettingsPanel from '../components/builtin-ai/BuiltinAISettingsPanel.vue'
import * as App from '@/api/app'

const props = defineProps({ active: { type: Boolean, default: false } })
const emit = defineEmits(['navigate'])

const defaultSuggests = [
  '列出已配置的服务器并看一眼系统概况',
  '帮我看看最近的流水线运行是否有失败',
  '解释一下当前待审批里在等什么',
]
const suggestPrompts = ref([...defaultSuggests])

const QUEUE_KEY = 't-nexus-builtin-ai-queue'
const CONN_KEY = 't-nexus-builtin-ai-conn'
const panel = ref('chat')
const sessSearchRef = ref(null)
const lastModelSeen = ref('')
const connState = ref(null) // { ok, message, at }
const liveBySession = ref({})
const expandedToolGroups = ref({})
const modelToastAt = ref(0)
const settings = reactive({
  enabled: false,
  baseUrl: '',
  model: '',
  apiKey: '',
  hasApiKey: false,
  allowTools: true,
  allowMutating: false,
  maxRounds: 8,
  roundTimeoutSecs: 120,
  totalTimeoutSecs: 600,
  dailyChatQuota: 0,
  dailyChatUsed: 0,
  systemPrompt: '',
  maxMessages: 200,
  maxSessions: 40,
  defaultSystemPrompt: '',
})
const form = reactive({ ...settings })
const promptPreviewOpen = ref(false)
const sessCollapsed = ref(false)
const sessQuery = ref('')
const stickToBottom = ref(true)
const showJumpBottom = ref(false)
const renaming = ref(false)
const renameDraft = ref('')
const editingId = ref('')
const editDraft = ref('')
const editing = ref(false)
const queueEditId = ref('')
const queueEditText = ref('')
const quotaLabel = computed(() => {
  if (!(settings.dailyChatQuota > 0)) return ''
  return `今日 ${settings.dailyChatUsed || 0}/${settings.dailyChatQuota}`
})
const saving = ref(false)
const testing = ref(false)
const sessions = ref([])
const activeId = ref('')
const messages = ref([])
const draft = ref('')
const running = ref(false)
const streamingText = ref('')
const streamingReasoning = ref('')
const streamReasonOpen = ref(false)
const runPhase = ref('') // thinking | streaming | reasoning | tool
const activeToolName = ref('')
const runElapsedSec = ref(0)
const runGen = ref(0)
const queueBySession = ref({})
const dispatching = ref(false)
const sendingQueueId = ref('')
const scrollEl = ref(null)
const selectMode = ref(false)
const selectedIds = ref([])
const deleting = ref(false)
const expandedTools = ref({})
const expandedReasons = ref({})
const apiKeyDirty = ref(false)
const API_KEY_MASK = '********'
let offEvent = null
let runTimer = null
let pumping = false
let awaitingFreshGen = false

const canSend = computed(() => settings.enabled && !!activeId.value && !!draft.value.trim() && !running.value && !dispatching.value)
const canQueue = computed(() => settings.enabled && !!activeId.value && !!draft.value.trim() && !sendingQueueId.value)
const allSelected = computed(() => sessions.value.length > 0 && selectedIds.value.length === sessions.value.length)
const someSelected = computed(() => selectedIds.value.length > 0)
const activeQueue = computed(() => queueBySession.value[activeId.value] || [])
const elapsedLabel = computed(() => formatElapsed(runElapsedSec.value))
const composerPlaceholder = computed(() => {
  if (!settings.enabled) return '请先启用内置 AI'
  if (running.value) return '生成中也可输入，Enter 入队 · Esc 停止'
  return 'Enter 发送 · Shift+Enter 换行 · ⌘/Ctrl+Enter 也可 · ⌘/Ctrl+K 搜会话'
})
const runStatusLabel = computed(() => {
  if (!running.value) return ''
  if (runPhase.value === 'tool' && activeToolName.value) {
    return `正在调用工具 · ${activeToolName.value}`
  }
  if (runPhase.value === 'streaming' || streamingText.value) return '正在生成回复'
  if (runPhase.value === 'reasoning' || streamingReasoning.value) return '正在思考'
  return '正在思考'
})
const thinkingHint = computed(() => {
  if (runPhase.value === 'tool' && activeToolName.value) {
    return `正在调用 ${activeToolName.value}`
  }
  if (streamingReasoning.value) return '正在思考'
  if (runElapsedSec.value >= 20) return '仍在处理，请稍候'
  return '正在思考'
})
const activeSession = computed(() => sessions.value.find((s) => s.id === activeId.value) || null)
const filteredSessions = computed(() => {
  const q = sessQuery.value.trim().toLowerCase()
  if (!q) return sessions.value
  return sessions.value.filter((s) => {
    const hay = `${s.title || ''} ${s.preview || ''}`.toLowerCase()
    return hay.includes(q)
  })
})
const quotaExhausted = computed(() => {
  const lim = Number(settings.dailyChatQuota) || 0
  if (lim <= 0) return false
  return (Number(settings.dailyChatUsed) || 0) >= lim
})
const effectiveSystemPrompt = computed(() => {
  const custom = String(form.systemPrompt || '').trim()
  return custom || settings.defaultSystemPrompt || '（内置默认提示）'
})
const contextUsageLabel = computed(() => {
  const used = Number(activeSession.value?.msgCount) || messages.value.length || 0
  const max = Number(settings.maxMessages) || 200
  return `${used}/${max}`
})
const connChip = computed(() => {
  const c = connState.value
  if (!c) return null
  if (c.ok) return { ok: true, label: '连通正常', detail: c.message || '' }
  return { ok: false, label: '连通异常', detail: c.message || '测连失败' }
})
const displayBlocks = computed(() => {
  const out = []
  const msgs = messages.value || []
  let i = 0
  while (i < msgs.length) {
    if (msgs[i].role === 'tool') {
      const items = []
      while (i < msgs.length && msgs[i].role === 'tool') {
        items.push(msgs[i])
        i += 1
      }
      if (items.length >= 2) {
        out.push({ type: 'tools', id: `tg-${items[0].id}`, items })
      } else {
        out.push({ type: 'msg', id: items[0].id, msg: items[0] })
      }
    } else {
      out.push({ type: 'msg', id: msgs[i].id, msg: msgs[i] })
      i += 1
    }
  }
  return out
})

async function onSaveAs(cmd) {
  if (!activeId.value) return
  try {
    if (cmd === 'skill') {
      const { value } = await ElMessageBox.prompt('Skill 名称（英文短名）', '沉淀为 Skill', {
        inputValue: `chat-${Date.now().toString(36).slice(-6)}`,
        confirmButtonText: '保存',
        cancelButtonText: '取消',
      })
      const name = await App.SaveBuiltinAIChatAsSkill(activeId.value, String(value || '').trim())
      ElMessage.success(`已保存 Skill：${name}`)
    } else if (cmd === 'pipeline') {
      const { value } = await ElMessageBox.prompt('流水线名称', '沉淀为流水线草稿', {
        inputValue: activeSession.value?.title || '对话草稿',
        confirmButtonText: '保存',
        cancelButtonText: '取消',
      })
      const p = await App.SaveBuiltinAIChatAsPipelineDraft(activeId.value, String(value || '').trim())
      ElMessage.success(`已保存流水线草稿：${p?.name || p?.id || 'ok'}（默认未启用）`)
    }
  } catch (e) {
    if (e === 'cancel' || e === 'close') return
    ElMessage.error(friendlyError(e, '沉淀失败'))
  }
}

function isMarkdownRole(role) {
  return role === 'assistant' || role === 'system'
}

function isErrorMsg(m) {
  return m?.role === 'system' && String(m.content || '').startsWith('生成失败')
}

function isPausedMsg(m) {
  return m?.role === 'system' && String(m.content || '').startsWith('已暂停')
}

const showContinueBar = computed(() => {
  if (running.value || panel.value !== 'chat') return false
  const list = messages.value || []
  if (!list.length) return false
  return isPausedMsg(list[list.length - 1])
})

const continueBarTitle = computed(() => '工具轮次已用尽，可继续或重试')

function toolNeedsApproval(m) {
  if (m?.approvalId) return true
  const t = String(m?.content || '')
  return t.includes('[approval]') || t.includes('需人工审批') || t.includes('等待审批') || t.includes('审批超时')
}

function clipArgs(text) {
  const t = String(text || '').replace(/\s+/g, ' ').trim()
  if (!t) return ''
  return t.length > 96 ? `${t.slice(0, 96)}…` : t
}

function shortId(id) {
  const s = String(id || '')
  return s.length > 8 ? s.slice(0, 8) : s
}

function formatSessTime(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const now = new Date()
  const sameDay = d.toDateString() === now.toDateString()
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  if (sameDay) return `${hh}:${mm}`
  return `${d.getMonth() + 1}/${d.getDate()} ${hh}:${mm}`
}

function formatMsgTime(iso) {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  const ss = String(d.getSeconds()).padStart(2, '0')
  return `${hh}:${mm}:${ss}`
}

function isToolGroupOpen(id) {
  return !!expandedToolGroups.value[id]
}

function toggleToolGroup(id) {
  expandedToolGroups.value = { ...expandedToolGroups.value, [id]: !expandedToolGroups.value[id] }
}

function goSettings() {
  panel.value = 'settings'
}

function loadConnState() {
  try {
    const raw = sessionStorage.getItem(CONN_KEY)
    if (!raw) return
    connState.value = JSON.parse(raw)
  } catch {
    connState.value = null
  }
}

function saveConnState(next) {
  connState.value = next
  try {
    if (next) sessionStorage.setItem(CONN_KEY, JSON.stringify(next))
    else sessionStorage.removeItem(CONN_KEY)
  } catch { /* ignore */ }
}

function loadQueues() {
  try {
    const raw = localStorage.getItem(QUEUE_KEY)
    queueBySession.value = raw ? JSON.parse(raw) : {}
  } catch {
    queueBySession.value = {}
  }
}

function persistQueues() {
  try {
    localStorage.setItem(QUEUE_KEY, JSON.stringify(queueBySession.value || {}))
  } catch { /* ignore */ }
}

function patchLive(sessionId, patch) {
  if (!sessionId) return
  const prev = liveBySession.value[sessionId] || {}
  liveBySession.value = {
    ...liveBySession.value,
    [sessionId]: { ...prev, ...patch },
  }
}

function clearLive(sessionId) {
  if (!sessionId || !liveBySession.value[sessionId]) return
  const next = { ...liveBySession.value }
  delete next[sessionId]
  liveBySession.value = next
}

async function refreshSuggests() {
  const list = [...defaultSuggests]
  try {
    const servers = (await App.ListServers()) || []
    if (servers.length) {
      const alias = servers[0].alias || servers[0].name || ''
      if (alias) list.unshift(`看一下服务器 ${alias} 的系统概况`)
    }
  } catch { /* ignore */ }
  try {
    const pipes = (await App.ListPipelines()) || []
    if (pipes.length) {
      const name = pipes[0].name || ''
      if (name) list.splice(1, 0, `检查流水线「${name}」最近一次运行`)
    }
  } catch { /* ignore */ }
  suggestPrompts.value = [...new Set(list)].slice(0, 5)
}

async function copyText(text) {
  const v = String(text || '')
  if (!v) {
    ElMessage.warning('没有可复制的内容')
    return
  }
  try {
    await navigator.clipboard.writeText(v)
    ElMessage.success('已复制')
  } catch {
    ElMessage.error('复制失败')
  }
}

function goApprovals() {
  emit('navigate', { view: 'approvals', from: 'ai' })
}

function useSuggest(q) {
  draft.value = q
  nextTick(() => send())
}

function restoreDefaultPrompt() {
  form.systemPrompt = settings.defaultSystemPrompt || ''
  persistOther()
  ElMessage.success('已填入默认提示，离开输入框会保存')
}

function onMsgsClick(ev) {
  const btn = ev.target?.closest?.('[data-md-copy]')
  if (!btn) return
  const text = codeTextFromCopyButton(btn)
  copyText(text)
}

function onMsgsScroll() {
  const el = scrollEl.value
  if (!el) return
  const dist = el.scrollHeight - el.scrollTop - el.clientHeight
  stickToBottom.value = dist < 48
  showJumpBottom.value = !stickToBottom.value && (running.value || messages.value.length > 4)
}

function forceScrollBottom() {
  stickToBottom.value = true
  showJumpBottom.value = false
  scrollBottom()
}

function formatElapsed(sec) {
  const n = Math.max(0, Number(sec) || 0)
  const m = Math.floor(n / 60)
  const s = n % 60
  if (m <= 0) return `${s} 秒`
  return `${m} 分 ${String(s).padStart(2, '0')} 秒`
}

function isToolPending(m) {
  return !!m && (m.content === '调用中' || m.pending === true)
}

function toolHint(m) {
  if (isToolPending(m)) return '进行中'
  return isToolExpanded(m.id) ? '收起' : '查看结果'
}

function startRunClock() {
  stopRunClock()
  runElapsedSec.value = 0
  runPhase.value = 'thinking'
  activeToolName.value = ''
  const started = Date.now()
  runTimer = setInterval(() => {
    runElapsedSec.value = Math.floor((Date.now() - started) / 1000)
  }, 1000)
}

function stopRunClock() {
  if (runTimer) {
    clearInterval(runTimer)
    runTimer = null
  }
  runPhase.value = ''
  activeToolName.value = ''
  runElapsedSec.value = 0
}

function setRunning(on, { resume = false } = {}) {
  const next = !!on
  if (next === running.value && !(next && resume)) {
    if (!next) stopRunClock()
    return
  }
  running.value = next
  if (next) startRunClock()
  else stopRunClock()
}

function syncApiKeyField() {
  apiKeyDirty.value = false
  form.apiKey = settings.hasApiKey ? API_KEY_MASK : ''
}

function onApiKeyFocus() {
  if (!apiKeyDirty.value && form.apiKey === API_KEY_MASK) {
    form.apiKey = ''
  }
}

function onApiKeyInput() {
  apiKeyDirty.value = true
}

/** 掩码/未改动 → 保留；「-」→ 清空；其它 → 新密钥 */
function apiKeyForSave() {
  const v = String(form.apiKey || '').trim()
  if (!apiKeyDirty.value || v === '' || v === API_KEY_MASK) return ''
  return v
}

async function onApiKeyBlur() {
  const v = String(form.apiKey || '').trim()
  if (!apiKeyDirty.value || v === '' || v === API_KEY_MASK) {
    syncApiKeyField()
    return
  }
  const clearing = v === '-'
  try {
    await ElMessageBox.confirm(
      clearing ? '确定清空已保存的 API Key？' : '是否保存新的 API Key？',
      clearing ? '清空密钥' : '保存密钥',
      { type: 'warning', confirmButtonText: clearing ? '清空' : '保存', cancelButtonText: '取消' },
    )
  } catch {
    syncApiKeyField()
    return
  }
  await saveSettings({ toast: true })
}

function isToolExpanded(id) {
  return !!expandedTools.value[id]
}

function toggleToolExpand(id) {
  expandedTools.value = { ...expandedTools.value, [id]: !expandedTools.value[id] }
}

function isReasonExpanded(id) {
  return !!expandedReasons.value[id]
}

function toggleReasonExpand(id) {
  expandedReasons.value = { ...expandedReasons.value, [id]: !expandedReasons.value[id] }
}

function clearStreamBuffers() {
  streamingText.value = ''
  streamingReasoning.value = ''
  streamReasonOpen.value = false
}

function flushStreamingAssistant() {
  if (!streamingText.value && !streamingReasoning.value) return
  const id = `as-${Date.now()}`
  messages.value = [...messages.value, {
    id,
    role: 'assistant',
    content: streamingText.value || '',
    reasoning: streamingReasoning.value || '',
    at: new Date().toISOString(),
  }]
  if (streamingReasoning.value) {
    expandedReasons.value = { ...expandedReasons.value, [id]: false }
  }
  clearStreamBuffers()
}

async function loadSettings() {
  try {
    const s = (await App.GetBuiltinAISettings()) || {}
    applySettings(s)
    Object.assign(form, { ...settings })
    syncApiKeyField()
  } catch (e) {
    ElMessage.error(friendlyError(e, '读取设置失败'))
  }
}

function applySettings(s) {
  Object.assign(settings, {
    enabled: !!s.enabled,
    baseUrl: s.baseUrl || '',
    model: s.model || '',
    apiKey: '',
    hasApiKey: !!s.hasApiKey,
    allowTools: s.allowTools !== false,
    allowMutating: !!s.allowMutating,
    maxRounds: s.maxRounds || 8,
    roundTimeoutSecs: s.roundTimeoutSecs || 120,
    totalTimeoutSecs: s.totalTimeoutSecs ?? 600,
    dailyChatQuota: Number(s.dailyChatQuota) || 0,
    dailyChatUsed: Number(s.dailyChatUsed) || 0,
    systemPrompt: s.systemPrompt || '',
    maxMessages: Number(s.maxMessages) || 200,
    maxSessions: Number(s.maxSessions) || 40,
    defaultSystemPrompt: s.defaultSystemPrompt || '',
  })
}

async function saveSettings({ toast = false, includeApiKey = true } = {}) {
  if (saving.value) return false
  saving.value = true
  try {
    const saved = await App.SaveBuiltinAISettings({
      enabled: !!form.enabled,
      baseUrl: form.baseUrl.trim(),
      model: form.model.trim(),
      apiKey: includeApiKey ? apiKeyForSave() : '',
      allowTools: !!form.allowTools,
      allowMutating: !!form.allowMutating,
      maxRounds: form.maxRounds,
      roundTimeoutSecs: form.roundTimeoutSecs || 120,
      totalTimeoutSecs: form.totalTimeoutSecs || 0,
      dailyChatQuota: form.dailyChatQuota || 0,
      systemPrompt: form.systemPrompt,
    })
    applySettings(saved)
    Object.assign(form, { ...settings })
    syncApiKeyField()
    if (toast) ElMessage.success('已保存')
    return true
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
    return false
  } finally {
    saving.value = false
  }
}

/** 其它项变更即落盘，不改动 API Key */
async function persistOther() {
  await saveSettings({ toast: false, includeApiKey: false })
}

async function testConn() {
  if (apiKeyDirty.value) {
    const v = String(form.apiKey || '').trim()
    if (v && v !== API_KEY_MASK) {
      ElMessage.warning('API Key 尚未确认保存，请先离开输入框并确认')
      return
    }
  }
  testing.value = true
  try {
    const ok = await saveSettings({ toast: false, includeApiKey: false })
    if (!ok) return
    const res = await App.TestBuiltinAI()
    const at = new Date().toISOString()
    if (res?.ok) {
      saveConnState({ ok: true, message: `${res.message || '连通正常'} · ${res.model || ''} · ${res.latencyMs || 0}ms`, at })
      ElMessage.success(`${res.message} · ${res.model || ''} · ${res.latencyMs || 0}ms`)
    } else {
      saveConnState({ ok: false, message: res?.message || '测连失败', at })
      ElMessage.warning(res?.message || '测连失败')
    }
  } catch (e) {
    saveConnState({ ok: false, message: friendlyError(e, '测连失败'), at: new Date().toISOString() })
    ElMessage.error(friendlyError(e, '测连失败'))
  } finally {
    testing.value = false
  }
}

async function refreshSessions() {
  try {
    sessions.value = (await App.ListBuiltinAISessions()) || []
    if (!activeId.value && sessions.value.length) {
      await selectSession(sessions.value[0].id)
    }
  } catch {
    sessions.value = []
  }
}

async function newSession() {
  try {
    const s = await App.NewBuiltinAISession()
    await refreshSessions()
    await selectSession(s.id)
  } catch (e) {
    ElMessage.error(friendlyError(e, '新建失败'))
  }
}

async function selectSession(id) {
  activeId.value = id
  clearStreamBuffers()
  expandedTools.value = {}
  expandedReasons.value = {}
  expandedToolGroups.value = {}
  try {
    const s = await App.GetBuiltinAISession(id)
    messages.value = s?.messages || []
    const live = liveBySession.value[id]
    const stillRunning = !!(s?.running || live?.running)
    setRunning(stillRunning, { resume: true })
    if (stillRunning && live) {
      streamingText.value = live.text || ''
      streamingReasoning.value = live.reasoning || ''
      runPhase.value = live.phase || runPhase.value
      activeToolName.value = live.tool || ''
      if (live.gen) runGen.value = live.gen
    } else {
      runGen.value = 0
    }
    sessions.value = sessions.value.map((x) => (x.id === id ? {
      ...x,
      running: stillRunning,
      msgCount: s?.msgCount ?? x.msgCount,
      lastError: s?.lastError,
      truncated: s?.truncated,
    } : x))
  } catch (e) {
    messages.value = []
    setRunning(false)
    ElMessage.error(friendlyError(e))
  }
  await nextTick()
  scrollBottom()
}

function enterSelectMode() {
  selectMode.value = true
  selectedIds.value = []
}

function exitSelectMode() {
  selectMode.value = false
  selectedIds.value = []
}

function onSessionClick(id) {
  if (selectMode.value) {
    toggleSelect(id, !selectedIds.value.includes(id))
    return
  }
  selectSession(id)
}

function toggleSelect(id, on) {
  const set = new Set(selectedIds.value)
  if (on) set.add(id)
  else set.delete(id)
  selectedIds.value = [...set]
}

function toggleSelectAll(on) {
  selectedIds.value = on ? sessions.value.map((s) => s.id) : []
}

async function removeSelected() {
  const ids = [...selectedIds.value]
  if (!ids.length) return
  try {
    await ElMessageBox.confirm(`删除选中的 ${ids.length} 个对话？不可恢复。`, '确认删除', { type: 'warning' })
  } catch {
    return
  }
  deleting.value = true
  try {
    await App.DeleteBuiltinAISessions(ids)
    if (ids.includes(activeId.value)) {
      activeId.value = ''
      messages.value = []
      clearStreamBuffers()
      setRunning(false)
    }
    selectedIds.value = []
    selectMode.value = false
    await refreshSessions()
    if (!activeId.value && sessions.value.length) {
      await selectSession(sessions.value[0].id)
    }
    ElMessage.success(`已删除 ${ids.length} 个对话`)
  } catch (e) {
    ElMessage.error(friendlyError(e, '删除失败'))
  } finally {
    deleting.value = false
  }
}

function scrollBottom() {
  if (!stickToBottom.value) {
    showJumpBottom.value = true
    return
  }
  const el = scrollEl.value
  if (el) el.scrollTop = el.scrollHeight
  showJumpBottom.value = false
}

function enqueueFromDraft() {
  enqueueDraft()
}

function startRename() {
  if (!activeSession.value) return
  renameDraft.value = activeSession.value.title || ''
  renaming.value = true
}

async function commitRename() {
  if (!renaming.value || !activeId.value) return
  renaming.value = false
  const title = renameDraft.value.trim()
  if (!title || title === activeSession.value?.title) return
  try {
    const s = await App.RenameBuiltinAISession(activeId.value, title)
    sessions.value = sessions.value.map((x) => (x.id === s.id ? { ...x, ...s } : x))
  } catch (e) {
    ElMessage.error(friendlyError(e, '重命名失败'))
  }
}

async function togglePin(s) {
  try {
    const next = await App.SetBuiltinAISessionPinned(s.id, !s.pinned)
    await refreshSessions()
    if (next?.id === activeId.value) {
      /* keep selection */
    }
  } catch (e) {
    ElMessage.error(friendlyError(e, '置顶失败'))
  }
}

function startEdit(m) {
  editingId.value = m.id
  editDraft.value = m.content || ''
}

function cancelEdit() {
  editingId.value = ''
  editDraft.value = ''
}

async function commitEdit(m) {
  const text = editDraft.value.trim()
  if (!text) {
    ElMessage.warning('请输入内容')
    return
  }
  editing.value = true
  try {
    editingId.value = ''
    await App.EditAndResendBuiltinAIChat(activeId.value, m.id, text)
    stickToBottom.value = true
    const s = await App.GetBuiltinAISession(activeId.value)
    messages.value = s?.messages || []
    setRunning(!!s?.running, { resume: true })
    awaitingFreshGen = true
    runGen.value = 0
  } catch (e) {
    ElMessage.error(friendlyError(e, '编辑发送失败'))
  } finally {
    editing.value = false
  }
}

async function regenerate(m) {
  try {
    stickToBottom.value = true
    awaitingFreshGen = true
    runGen.value = 0
    setRunning(true)
    await App.RegenerateBuiltinAIChat(activeId.value, m.id)
    const s = await App.GetBuiltinAISession(activeId.value)
    messages.value = s?.messages || []
  } catch (e) {
    setRunning(false)
    ElMessage.error(friendlyError(e, '重新生成失败'))
  }
}

async function retryLast() {
  try {
    stickToBottom.value = true
    awaitingFreshGen = true
    runGen.value = 0
    setRunning(true)
    await App.RetryBuiltinAIChat(activeId.value)
    const s = await App.GetBuiltinAISession(activeId.value)
    messages.value = s?.messages || []
  } catch (e) {
    setRunning(false)
    ElMessage.error(friendlyError(e, '重试失败'))
  }
}

async function continueChat() {
  try {
    stickToBottom.value = true
    awaitingFreshGen = true
    runGen.value = 0
    setRunning(true)
    const note = draft.value.trim()
    if (note) draft.value = ''
    await App.ContinueBuiltinAIChat(activeId.value, note)
    const s = await App.GetBuiltinAISession(activeId.value)
    messages.value = s?.messages || []
  } catch (e) {
    setRunning(false)
    ElMessage.error(friendlyError(e, '继续失败'))
  }
}

function startQueueEdit(item) {
  queueEditId.value = item.id
  queueEditText.value = item.text
}

function commitQueueEdit(id) {
  if (queueEditId.value !== id) return
  const text = queueEditText.value.trim()
  queueEditId.value = ''
  if (!text || !activeId.value) return
  setQueue(activeId.value, queueOf(activeId.value).map((x) => (x.id === id ? { ...x, text } : x)))
}

function moveQueue(idx, delta) {
  if (!activeId.value) return
  const list = [...queueOf(activeId.value)]
  const j = idx + delta
  if (j < 0 || j >= list.length) return
  const tmp = list[idx]
  list[idx] = list[j]
  list[j] = tmp
  setQueue(activeId.value, list)
}

function queueOf(sessionId) {
  return queueBySession.value[sessionId] || []
}

function setQueue(sessionId, list) {
  queueBySession.value = { ...queueBySession.value, [sessionId]: list }
  persistQueues()
}

function enqueue(sessionId, text) {
  const item = {
    id: `q-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    text,
  }
  setQueue(sessionId, [...queueOf(sessionId), item])
  return item
}

function removeQueued(id) {
  if (!activeId.value) return
  setQueue(activeId.value, queueOf(activeId.value).filter((x) => x.id !== id))
}

function clearQueue() {
  if (!activeId.value) return
  setQueue(activeId.value, [])
}

function enqueueDraft() {
  if (!canQueue.value) return
  if (!activeId.value) return
  const text = draft.value.trim()
  if (!text) return
  draft.value = ''
  enqueue(activeId.value, text)
  ElMessage.success('已加入队列，当前回复结束后自动发送')
}

async function send() {
  if (!canSend.value && !(settings.enabled && draft.value.trim() && !running.value)) return
  if (!activeId.value) await newSession()
  const text = draft.value.trim()
  if (!text) return
  draft.value = ''
  await dispatchChat(text, { interrupt: false })
}

async function sendAllQueuedNow() {
  if (!activeId.value || !settings.enabled || !activeQueue.value.length) return
  if (running.value) {
    const [first, ...rest] = activeQueue.value
    setQueue(activeId.value, rest)
    sendingQueueId.value = first.id
    try {
      await dispatchChat(first.text, { interrupt: true })
    } finally {
      sendingQueueId.value = ''
    }
    return
  }
  await pumpQueue()
}

async function sendQueuedNow(queueId) {
  if (!activeId.value || !settings.enabled || sendingQueueId.value) return
  const item = queueOf(activeId.value).find((x) => x.id === queueId)
  if (!item) return
  removeQueued(queueId)
  sendingQueueId.value = queueId
  try {
    if (running.value) await dispatchChat(item.text, { interrupt: true })
    else await dispatchChat(item.text, { interrupt: false })
  } finally {
    sendingQueueId.value = ''
  }
}

async function dispatchChat(text, { interrupt = false } = {}) {
  const sid = activeId.value
  if (!sid || !text) return
  dispatching.value = true
  clearStreamBuffers()
  runGen.value = 0
  awaitingFreshGen = true
  setRunning(true)
  // 自己刚发出去，理应看到后续回复：把跟随底部重新拉回开启态
  stickToBottom.value = true
  messages.value = [...messages.value, {
    id: `local-${Date.now()}`,
    role: 'user',
    content: text,
    at: new Date().toISOString(),
  }]
  markSessionRunning(sid, true)
  await nextTick()
  scrollBottom()
  try {
    if (interrupt) await App.StartBuiltinAIChatNow(sid, text)
    else await App.StartBuiltinAIChat(sid, text)
  } catch (e) {
    awaitingFreshGen = false
    setRunning(false)
    markSessionRunning(sid, false)
    ElMessage.error(friendlyError(e, '发送失败'))
  } finally {
    dispatching.value = false
  }
}

async function pumpQueue() {
  if (pumping || running.value || dispatching.value || sendingQueueId.value) return
  const sid = activeId.value
  if (!sid || !settings.enabled) return
  const q = queueOf(sid)
  if (!q.length) return
  pumping = true
  try {
    const [next, ...rest] = q
    setQueue(sid, rest)
    await dispatchChat(next.text, { interrupt: false })
  } finally {
    pumping = false
  }
}

async function stop() {
  if (!activeId.value) return
  try {
    await App.CancelBuiltinAIChat(activeId.value)
  } catch (_) { /* ignore */ }
  clearStreamBuffers()
  setRunning(false)
  markSessionRunning(activeId.value, false)
  try {
    const s = await App.GetBuiltinAISession(activeId.value)
    messages.value = s?.messages || []
  } catch (_) { /* ignore */ }
  await nextTick()
  pumpQueue()
}

function markSessionRunning(id, on) {
  if (!id) return
  sessions.value = sessions.value.map((s) => (s.id === id ? { ...s, running: !!on } : s))
}

function onKeydown(e) {
  // 中文等输入法选词确认时也会触发 Enter，此时不应发送
  if (e.isComposing || e.keyCode === 229) return
  const meta = e.metaKey || e.ctrlKey
  if (e.key === 'Enter' && meta) {
    e.preventDefault()
    if (running.value) enqueueDraft()
    else send()
    return
  }
  if (e.key === 'Enter' && !e.shiftKey) {
    e.preventDefault()
    if (running.value) enqueueDraft()
    else send()
  }
}

function onGlobalKeydown(e) {
  if (e.isComposing || e.keyCode === 229) return
  if (!props.active) return
  const meta = e.metaKey || e.ctrlKey
  if (e.key === 'Escape' && running.value && panel.value === 'chat') {
    e.preventDefault()
    stop()
    return
  }
  if (meta && (e.key === 'f' || e.key === 'F') && panel.value === 'chat') {
    e.preventDefault()
    sessCollapsed.value = false
    nextTick(() => sessSearchRef.value?.focus?.())
  }
}

function acceptEventGen(ev) {
  const g = Number(ev.gen || 0)
  if (awaitingFreshGen) {
    if (ev.type === 'cancelled') return false
    if (!g) return false
    runGen.value = g
    awaitingFreshGen = false
    return true
  }
  if (!g) return true
  if (!runGen.value) {
    runGen.value = g
    return true
  }
  return g === runGen.value
}

function finishRun(sessionId, { pump = true, keepStream = false } = {}) {
  clearLive(sessionId)
  markSessionRunning(sessionId, false)
  const isActive = sessionId === activeId.value
  if (isActive) {
    awaitingFreshGen = false
    // 流式缓冲交给 settleRun 在持久化消息到位后再清。
    // 这里提前清会有一段时间只剩用户自己那句话（回答凭空消失）。
    if (!keepStream) clearStreamBuffers()
    setRunning(false)
  }
  refreshSessions()
  loadSettings()
  nextTick(() => {
    if (isActive) {
      scrollBottom()
      if (pump) pumpQueue()
    }
  })
}

// 一轮生成结束后的收尾：把界面上的「流式气泡」换成持久化消息。
// 顺序必须先「取回会话消息并渲染」再「清流式缓冲、滚到底」：
// 反过来会有一段空档——流式内容已清掉，而 messages 里还没这条回答，
// 界面看起来就只剩自己刚发的那句话；消息整体替换后若不再滚一次，
// 可视区也会停在用户消息附近。
function settleRun(sessionId, ev, { lastError } = {}) {
  // 先记下生成期间是否在跟随底部：流式气泡换成整段消息时 scrollHeight 突增，
  // 由此触发的 scroll 事件会被 onMsgsScroll 误判成「用户上滚了」，
  // 于是换完消息后停在用户那句话的位置，下面的回答就看不见了。
  const follow = stickToBottom.value
  const settle = () => {
    if (sessionId !== activeId.value) return
    clearStreamBuffers()
    nextTick(() => {
      stickToBottom.value = follow
      scrollBottom()
    })
  }
  if (sessionId !== activeId.value) return
  const applySession = (s) => {
    if (!s) return false
    messages.value = s.messages || []
    const err = lastError === undefined ? undefined : (s.lastError || lastError)
    sessions.value = sessions.value.map((x) => (x.id === s.id
      ? {
        ...x,
        msgCount: s.msgCount,
        truncated: s.truncated,
        ...(err === undefined ? {} : { lastError: err }),
      }
      : x))
    return true
  }
  // 详情拉取失败时用事件带回的正文补齐，别让这条回答凭空消失
  const appendFromEvent = () => {
    const text = String(ev?.content || '')
    if (!text) return
    if (ev?.messageId && messages.value.some((m) => m.id === ev.messageId)) return
    messages.value = [...messages.value, {
      id: ev.messageId || `ai-${Date.now()}`,
      role: 'assistant',
      content: text,
      reasoning: ev.reasoning || '',
      at: new Date().toISOString(),
    }]
  }
  App.GetBuiltinAISession(sessionId)
    .then((s) => { if (!applySession(s)) appendFromEvent() })
    .catch(appendFromEvent)
    .finally(settle)
}

function findToolMsgIndex(ev) {
  if (ev.toolCallId) {
    const byCall = messages.value.findIndex(
      (m) => m.role === 'tool' && m.toolCallId === ev.toolCallId,
    )
    if (byCall >= 0) return byCall
  }
  return messages.value.findIndex(
    (m) => m.role === 'tool' && m.tool === ev.tool && isToolPending(m),
  )
}

function onAIEvent(ev) {
  if (!ev?.sessionId) return
  const isActive = ev.sessionId === activeId.value
  if (isActive && !acceptEventGen(ev)) return
  if (!isActive && awaitingFreshGen && ev.type === 'cancelled') return

  markSessionRunning(ev.sessionId, !['done', 'cancelled', 'error', 'paused'].includes(ev.type))

  if (ev.type === 'reasoning') {
    const live = liveBySession.value[ev.sessionId] || {}
    patchLive(ev.sessionId, {
      running: true,
      gen: ev.gen || live.gen,
      phase: 'reasoning',
      tool: '',
      reasoning: (live.reasoning || '') + (ev.reasoning || ''),
      text: live.text || '',
    })
    if (!isActive) return
    if (!running.value) setRunning(true)
    if (!streamingText.value) runPhase.value = 'reasoning'
    activeToolName.value = ''
    streamingReasoning.value += ev.reasoning || ''
    nextTick(scrollBottom)
  } else if (ev.type === 'delta') {
    const live = liveBySession.value[ev.sessionId] || {}
    patchLive(ev.sessionId, {
      running: true,
      gen: ev.gen || live.gen,
      phase: 'streaming',
      tool: '',
      text: (live.text || '') + (ev.content || ''),
      reasoning: live.reasoning || '',
    })
    if (!isActive) return
    if (!running.value) setRunning(true)
    runPhase.value = 'streaming'
    activeToolName.value = ''
    streamingText.value += ev.content || ''
    nextTick(scrollBottom)
  } else if (ev.type === 'approval') {
    patchLive(ev.sessionId, {
      running: true,
      gen: ev.gen,
      phase: 'tool',
      tool: ev.tool || '',
    })
    if (!isActive) return
    if (!running.value) setRunning(true)
    runPhase.value = 'tool'
    activeToolName.value = ev.tool || ''
    const idx = findToolMsgIndex(ev)
    if (idx >= 0) {
      const next = [...messages.value]
      next[idx] = {
        ...next[idx],
        approvalId: ev.approvalId || next[idx].approvalId,
        pending: true,
        content: next[idx].content === '调用中' ? '调用中' : next[idx].content,
      }
      messages.value = next
    }
    nextTick(scrollBottom)
  } else if (ev.type === 'tool') {
    const live = liveBySession.value[ev.sessionId] || {}
    const pending = (ev.content || '') === '调用中'
    patchLive(ev.sessionId, {
      running: true,
      gen: ev.gen || live.gen,
      phase: pending ? 'tool' : 'thinking',
      tool: pending ? (ev.tool || '') : '',
      text: live.text || '',
      reasoning: live.reasoning || '',
    })
    if (!isActive) return
    if (!running.value) setRunning(true)
    flushStreamingAssistant()
    if (pending) {
      runPhase.value = 'tool'
      activeToolName.value = ev.tool || ''
      const existIdx = findToolMsgIndex(ev)
      if (existIdx >= 0) {
        const next = [...messages.value]
        next[existIdx] = {
          ...next[existIdx],
          id: ev.messageId || next[existIdx].id,
          toolCallId: ev.toolCallId || next[existIdx].toolCallId,
          toolArgs: ev.toolArgs || next[existIdx].toolArgs,
          approvalId: ev.approvalId || next[existIdx].approvalId,
          content: '调用中',
          pending: true,
        }
        messages.value = next
      } else {
        messages.value = [...messages.value, {
          id: ev.messageId || `tool-${Date.now()}`,
          role: 'tool',
          tool: ev.tool,
          toolCallId: ev.toolCallId,
          toolArgs: ev.toolArgs || '',
          approvalId: ev.approvalId || '',
          content: '调用中',
          pending: true,
          at: new Date().toISOString(),
        }]
      }
    } else {
      runPhase.value = 'thinking'
      activeToolName.value = ''
      const existIdx = findToolMsgIndex(ev)
      if (existIdx >= 0) {
        const next = [...messages.value]
        next[existIdx] = {
          ...next[existIdx],
          id: ev.messageId || next[existIdx].id,
          toolCallId: ev.toolCallId || next[existIdx].toolCallId,
          toolArgs: ev.toolArgs || next[existIdx].toolArgs,
          approvalId: ev.approvalId || next[existIdx].approvalId,
          content: ev.content || '',
          pending: false,
        }
        messages.value = next
      } else {
        messages.value = [...messages.value, {
          id: ev.messageId || `tool-${Date.now()}`,
          role: 'tool',
          tool: ev.tool,
          toolCallId: ev.toolCallId,
          toolArgs: ev.toolArgs || '',
          approvalId: ev.approvalId || '',
          content: ev.content || '',
          at: new Date().toISOString(),
        }]
      }
    }
    nextTick(scrollBottom)
  } else if (ev.type === 'done') {
    clearLive(ev.sessionId)
    settleRun(ev.sessionId, ev, { lastError: '' })
    finishRun(ev.sessionId, { pump: isActive, keepStream: true })
  } else if (ev.type === 'cancelled') {
    clearLive(ev.sessionId)
    settleRun(ev.sessionId, ev)
    finishRun(ev.sessionId, { pump: isActive, keepStream: true })
  } else if (ev.type === 'error') {
    clearLive(ev.sessionId)
    if (isActive) ElMessage.error(ev.error || '生成失败')
    settleRun(ev.sessionId, ev, { lastError: ev.error || '生成失败' })
    finishRun(ev.sessionId, { pump: isActive, keepStream: true })
  } else if (ev.type === 'paused') {
    clearLive(ev.sessionId)
    if (isActive) ElMessage.warning(ev.error || '工具轮次已用尽，可继续或重试')
    settleRun(ev.sessionId, ev, { lastError: ev.error || '工具轮次已用尽' })
    finishRun(ev.sessionId, { pump: false, keepStream: true })
  }
}

watch(() => props.active, async (v) => {
  if (!v) return
  await loadSettings()
  await refreshSessions()
  await refreshSuggests()
  if (!sessions.value.length && settings.enabled) await newSession()
}, { immediate: true })

watch(() => settings.model, (n, o) => {
  if (!n) return
  if (!lastModelSeen.value) {
    lastModelSeen.value = n
    return
  }
  if (n !== lastModelSeen.value && panel.value === 'chat' && Date.now() - modelToastAt.value > 800) {
    modelToastAt.value = Date.now()
    ElMessage.success(`已切换到 ${n}`)
  }
  lastModelSeen.value = n
})

watch(panel, async (p, prev) => {
  if (prev === 'settings' && p === 'chat') {
    await loadSettings()
  }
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
})
</script>

<style scoped>
.ai-page { height: 100%; display: flex; flex-direction: column; min-height: 0; }
.page-scroll {
  flex: 1;
  min-height: 0;
  width: 100%;
  position: relative;
  overflow: hidden;
  padding: 0;
  box-sizing: border-box;
}
.ai-pane {
  position: absolute;
  inset: 0;
  box-sizing: border-box;
  padding: var(--app-space-panel-body);
  min-width: 0;
  min-height: 0;
}
.ai-pane--scroll {
  overflow: auto;
}
.ai-pane--chat {
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.ai-pane--chat .ai-chat-layout {
  flex: 1;
  min-height: 0;
  height: auto;
}
.setting-item-stack .setting-desc { max-width: 100%; }
.ai-quota-chip,
.ai-conn-chip {
  font-size: 12px;
  color: var(--app-text-muted);
  padding: 4px 8px;
  border-radius: 6px;
  border: 1px solid var(--app-border);
  margin-right: 4px;
}
.ai-conn-chip.ok {
  color: var(--el-color-success);
  border-color: color-mix(in oklch, var(--el-color-success) 40%, var(--app-border));
}
.ai-conn-chip.bad {
  color: var(--el-color-danger);
  border-color: color-mix(in oklch, var(--el-color-danger) 40%, var(--app-border));
}
.ai-run-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--accent, #409eff);
  padding: 4px 10px;
  border-radius: 6px;
  border: 1px solid color-mix(in oklch, var(--accent) 35%, var(--app-border));
  background: color-mix(in oklch, var(--accent) 10%, transparent);
  margin-right: 4px;
  max-width: min(360px, 42vw);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ai-run-pulse {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--accent, #409eff);
  box-shadow: 0 0 0 0 color-mix(in oklch, var(--accent) 55%, transparent);
  animation: ai-pulse 1.4s ease-out infinite;
}
.ai-run-pulse.sm { width: 7px; height: 7px; }
@keyframes ai-pulse {
  0% { transform: scale(0.92); box-shadow: 0 0 0 0 color-mix(in oklch, var(--accent) 45%, transparent); }
  70% { transform: scale(1); box-shadow: 0 0 0 8px transparent; }
  100% { transform: scale(0.92); box-shadow: 0 0 0 0 transparent; }
}
.ai-chat-layout {
  display: grid;
  grid-template-columns: 240px 1fr;
  gap: 12px;
  flex: 1;
  min-height: 0;
  width: 100%;
  height: 100%;
}
.ai-chat-layout.sess-collapsed {
  grid-template-columns: 1fr;
}
.ai-chat-layout.sess-collapsed .ai-sess { display: none; }
.ai-sess {
  border: 1px solid var(--app-border);
  border-radius: 8px;
  padding: 10px;
  overflow: auto;
  background: var(--app-panel-bg, transparent);
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.ai-sess-toolbar { display: flex; gap: 6px; margin-bottom: 8px; align-items: center; }
.ai-new { flex: 1; }
.ai-sess-search { margin-bottom: 8px; }
.ai-sess-collapse, .ai-sess-expand { font-size: 16px; min-width: 28px; }
.ai-sess-batch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  margin-bottom: 8px;
  padding: 0 2px;
}
.ai-sess-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px;
  border-radius: 6px;
  cursor: pointer;
  transition:
    background var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.ai-sess-item:hover { background: color-mix(in oklch, var(--accent) 8%, transparent); }
.ai-sess-item:active { transform: scale(0.99); }
.ai-sess-item.on,
.ai-sess-item.picked { background: color-mix(in oklch, var(--accent) 14%, transparent); }
.ai-sess-item.err { box-shadow: inset 2px 0 0 color-mix(in oklch, var(--el-color-danger) 70%, transparent); }
.ai-sess-main { flex: 1; min-width: 0; }
.ai-sess-title-row { display: flex; align-items: center; gap: 4px; }
.ai-sess-title { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; }
.ai-sess-meta {
  display: flex;
  /* 时间与摘要各占一行：时间不再被摘要挤到折行，摘要自己吃满宽度后省略 */
  flex-direction: column;
  gap: 1px;
  margin-top: 2px;
  font-size: 11px;
  color: var(--app-text-muted);
  min-width: 0;
}
.ai-sess-time { white-space: nowrap; font-variant-numeric: tabular-nums; }
.ai-sess-preview { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ai-pin { color: var(--accent); flex-shrink: 0; }
.ai-sess-pin-btn {
  border: none;
  background: transparent;
  color: var(--app-text-muted);
  cursor: pointer;
  padding: 2px;
  opacity: 0.55;
  display: inline-flex;
  align-items: center;
}
.ai-sess-item:hover .ai-sess-pin-btn { opacity: 1; }
.ai-sess-pin-btn:hover { color: var(--accent); }
.ai-sess-run {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--accent, #409eff);
  animation: ai-pulse 1.4s ease-out infinite;
}
.ai-sess-err {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--el-color-danger);
}
.ai-empty { color: var(--app-text-muted); font-size: 12px; margin: 12px 4px; }
.ai-main { display: flex; flex-direction: column; min-height: 0; padding: 0; overflow: hidden; }
.ai-main-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--app-border);
  min-width: 0;
}
.ai-main-title-wrap { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.ai-main-title {
  border: none;
  background: transparent;
  text-align: left;
  font-size: 14px;
  font-weight: 650;
  color: var(--app-text);
  cursor: pointer;
  padding: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ai-main-title:disabled { cursor: default; opacity: 0.7; }
.ai-main-sub { font-size: 11.5px; color: var(--app-text-muted); }
.ai-rename-input {
  width: 100%;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  padding: 4px 8px;
  font-size: 14px;
  background: var(--app-inset-bg, transparent);
  color: var(--app-text);
}
.ai-banner {
  padding: 10px 12px;
  border-bottom: 1px solid var(--app-border);
  font-size: 13px;
  color: var(--app-text-muted);
}
.ai-banner.warn {
  color: var(--el-color-warning-dark-2, #a15c00);
  background: color-mix(in oklch, var(--el-color-warning) 12%, transparent);
}
.ai-msgs { flex: 1; overflow: auto; padding: 14px; display: flex; flex-direction: column; gap: 14px; position: relative; }
.ai-empty-guide { margin: 24px auto; max-width: 420px; text-align: center; }
.ai-empty-lead { color: var(--app-text-muted); font-size: 13px; margin: 0 0 12px; }
.ai-suggests { display: flex; flex-direction: column; gap: 8px; }
.ai-suggest {
  text-align: left;
  border: 1px solid var(--app-border);
  border-radius: 8px;
  padding: 10px 12px;
  background: color-mix(in oklch, var(--accent) 5%, transparent);
  color: var(--app-text);
  cursor: pointer;
  font-size: 13px;
  transition:
    border-color var(--dur-fast) var(--ease-out),
    background var(--dur-fast) var(--ease-out),
    transform var(--dur-press) var(--ease-out);
}
.ai-suggest:hover { border-color: color-mix(in oklch, var(--accent) 40%, var(--app-border)); }
.ai-suggest:active { transform: scale(0.99); }
.ai-msg { max-width: min(720px, 94%); position: relative; }
.ai-msg.user { align-self: flex-end; }
.ai-msg.assistant, .ai-msg.tool, .ai-msg.system { align-self: flex-start; }
.ai-msg.user .ai-body {
  background: color-mix(in oklch, var(--accent) 18%, transparent);
  border-color: color-mix(in oklch, var(--accent) 36%, transparent);
  box-shadow: 0 1px 0 color-mix(in oklch, var(--accent) 12%, transparent);
}
.ai-msg.assistant .ai-body.ai-md,
.ai-msg.assistant > .ai-body:not(.ai-thinking):not(.ai-reason-body):not(.ai-think-chip) {
  background: color-mix(in oklch, var(--app-text-muted) 7%, var(--app-panel-bg, transparent));
  border-color: color-mix(in oklch, var(--app-text-muted) 22%, var(--app-border));
}
.ai-msg.interrupted .ai-body {
  border-style: dashed;
  opacity: 0.92;
}
.ai-msg.error .ai-body {
  border-color: color-mix(in oklch, var(--el-color-danger) 45%, var(--app-border));
  color: var(--el-color-danger);
}
.ai-msg.paused .ai-body {
  border-color: color-mix(in oklch, var(--el-color-warning) 45%, var(--app-border));
  color: var(--el-color-warning);
}
.ai-msg-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 4px;
  min-height: 16px;
}
.ai-msg.user .ai-msg-meta { justify-content: flex-end; }
.ai-msg-time {
  font-size: 11px;
  color: var(--app-text-muted);
  opacity: 0.8;
}
.ai-interrupted-badge {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 999px;
  border: 1px solid color-mix(in oklch, var(--el-color-warning) 45%, var(--app-border));
  color: var(--el-color-warning-dark-2, #a15c00);
  background: color-mix(in oklch, var(--el-color-warning) 12%, transparent);
}
.ai-msg-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px;
  margin-top: 4px;
  opacity: 0.42;
  transition: opacity var(--dur-fast) var(--ease-out);
}
.ai-msg-actions.on,
.ai-msg:hover .ai-msg-actions,
.ai-msg:focus-within .ai-msg-actions { opacity: 1; }
.ai-msg.user .ai-msg-actions { justify-content: flex-end; }
.ai-act {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--app-text-muted);
  cursor: pointer;
  padding: 0;
}
.ai-act:hover {
  color: var(--accent);
  background: color-mix(in oklch, var(--accent) 10%, transparent);
}
.ai-edit-box { display: flex; flex-direction: column; gap: 8px; min-width: 280px; }
.ai-approval-hint {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--el-color-warning-dark-2, #a15c00);
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.ai-timeline-rail {
  position: absolute;
  left: -10px;
  top: 0;
  bottom: 0;
  width: 2px;
  background: color-mix(in oklch, var(--accent) 28%, transparent);
  border-radius: 1px;
}
.ai-jump-bottom {
  position: sticky;
  bottom: 8px;
  align-self: center;
  z-index: 2;
  border: 1px solid var(--app-border);
  border-radius: 999px;
  padding: 6px 12px;
  background: var(--app-panel-bg, #fff);
  box-shadow: var(--shadow-pop, 0 4px 16px rgba(0,0,0,.08));
  cursor: pointer;
  font-size: 12px;
  color: var(--app-text);
}
.ai-tool-chip {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  max-width: 100%;
  padding: 6px 10px;
  border-radius: 6px;
  border: 1px solid var(--app-border);
  background: color-mix(in oklch, var(--accent) 6%, transparent);
  color: var(--app-text-muted);
  font-size: 12px;
  cursor: pointer;
}
.ai-tool-chip:hover { border-color: color-mix(in oklch, var(--accent) 35%, var(--app-border)); }
.ai-tool-chip.pending {
  border-color: color-mix(in oklch, var(--accent) 40%, var(--app-border));
  background: color-mix(in oklch, var(--accent) 12%, transparent);
  color: var(--accent, #409eff);
}
.ai-tool-chip.approval {
  border-color: color-mix(in oklch, var(--el-color-warning) 50%, var(--app-border));
}
.ai-tool-chip-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--app-text, inherit);
}
.ai-tool-chip-hint { flex-shrink: 0; opacity: 0.75; }
.ai-tool-args {
  margin: 4px 0 0;
  font-size: 11px;
  color: var(--app-text-muted);
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}
.ai-tool-group-chip {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  max-width: 100%;
  padding: 6px 10px;
  border-radius: 6px;
  border: 1px dashed color-mix(in oklch, var(--accent) 35%, var(--app-border));
  background: color-mix(in oklch, var(--accent) 5%, transparent);
  color: var(--app-text-muted);
  font-size: 12px;
  cursor: pointer;
}
.ai-tool-group { display: flex; flex-direction: column; gap: 8px; margin-top: 8px; padding-left: 6px; }
.ai-tool-group-item { display: flex; flex-direction: column; align-items: flex-start; }
.ai-think-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 6px 10px;
  border-radius: 999px;
  border: 1px solid var(--app-border);
  background: color-mix(in oklch, var(--app-text-muted) 6%, transparent);
  color: var(--app-text-muted);
  font-size: 12px;
}
.ai-body {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: inherit;
  font-size: 13px;
  line-height: 1.55;
  padding: 10px 12px;
  border-radius: 8px;
  background: var(--surface-2, color-mix(in oklch, var(--accent) 6%, transparent));
  border: 1px solid var(--app-border);
}
.ai-body.ai-md {
  white-space: normal;
}
.ai-md :deep(h1),
.ai-md :deep(h2),
.ai-md :deep(h3),
.ai-md :deep(h4) {
  margin: 0.7em 0 0.35em;
  font-weight: 650;
  line-height: 1.35;
  color: var(--app-text, inherit);
}
.ai-md :deep(h1) { font-size: 1.2em; }
.ai-md :deep(h2) { font-size: 1.1em; }
.ai-md :deep(h3),
.ai-md :deep(h4) { font-size: 1.02em; }
.ai-md :deep(h1:first-child),
.ai-md :deep(h2:first-child),
.ai-md :deep(h3:first-child),
.ai-md :deep(h4:first-child) { margin-top: 0; }
.ai-md :deep(p),
.ai-md :deep(ul),
.ai-md :deep(ol),
.ai-md :deep(blockquote),
.ai-md :deep(pre) {
  margin: 0.45em 0;
}
.ai-md :deep(p:first-child),
.ai-md :deep(ul:first-child),
.ai-md :deep(ol:first-child),
.ai-md :deep(pre:first-child),
.ai-md :deep(blockquote:first-child) { margin-top: 0; }
.ai-md :deep(p:last-child),
.ai-md :deep(ul:last-child),
.ai-md :deep(ol:last-child),
.ai-md :deep(pre:last-child),
.ai-md :deep(blockquote:last-child) { margin-bottom: 0; }
.ai-md :deep(ul),
.ai-md :deep(ol) { padding-left: 1.4em; }
.ai-md :deep(li) { margin: 0.2em 0; }
.ai-md :deep(li > p) { margin: 0.2em 0; }
.ai-md :deep(blockquote) {
  padding: 0.15em 0 0.15em 0.85em;
  border-left: 3px solid color-mix(in oklch, var(--accent) 35%, var(--app-border));
  color: var(--app-text-muted);
}
.ai-md :deep(hr) {
  margin: 0.75em 0;
  border: none;
  border-top: 1px solid var(--app-border);
}
.ai-md :deep(a) {
  color: var(--accent, #409eff);
  text-decoration: none;
}
.ai-md :deep(a:hover) { text-decoration: underline; }
.ai-md :deep(strong) { font-weight: 650; }
.ai-md :deep(code) {
  padding: 0.1em 0.35em;
  border-radius: 4px;
  background: color-mix(in oklch, var(--app-text-muted, #909399) 16%, transparent);
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 0.92em;
}
.ai-md :deep(pre) {
  padding: 10px 12px;
  overflow: auto;
  border-radius: 6px;
  border: 1px solid var(--app-border);
  background: color-mix(in oklch, var(--app-text-muted, #909399) 10%, transparent);
}
.ai-md :deep(pre code) {
  padding: 0;
  background: transparent;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre;
}
.ai-md :deep(table) {
  width: 100%;
  border-collapse: collapse;
  margin: 0.5em 0;
  font-size: 12.5px;
  overflow: auto;
  display: block;
}
.ai-md :deep(th),
.ai-md :deep(td) {
  border: 1px solid var(--app-border);
  padding: 6px 8px;
  text-align: left;
}
.ai-md :deep(th) {
  background: color-mix(in oklch, var(--accent) 8%, transparent);
  font-weight: 600;
}
.ai-tool-body {
  margin-top: 6px;
  max-height: 280px;
  overflow: auto;
  font-size: 12px;
  opacity: 0.92;
}
.ai-reason-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin: 0 0 6px;
  padding: 3px 8px;
  border: 1px solid var(--app-border);
  border-radius: 999px;
  background: color-mix(in oklch, var(--app-text-muted) 8%, transparent);
  color: var(--app-text-muted);
  font-size: 11.5px;
  cursor: pointer;
}
.ai-reason-chip.live {
  border-color: color-mix(in oklch, var(--accent) 35%, var(--app-border));
  color: var(--app-text);
}
.ai-reason-chip-label { font-weight: 600; }
.ai-reason-chip-hint { opacity: 0.7; }
.ai-reason-body {
  margin: 0 0 8px;
  max-height: 220px;
  overflow: auto;
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
  color: var(--app-text-muted);
  background: color-mix(in oklch, var(--app-text-muted) 6%, transparent);
}
.ai-reason-body.live {
  border-color: color-mix(in oklch, var(--accent) 22%, var(--app-border));
}
.ai-thinking {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  color: var(--app-text-muted);
  white-space: nowrap;
}
.ai-dots {
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
.ai-dots i {
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: currentColor;
  opacity: 0.35;
  animation: ai-dot 1.2s ease-in-out infinite;
}
.ai-dots i:nth-child(2) { animation-delay: 0.15s; }
.ai-dots i:nth-child(3) { animation-delay: 0.3s; }
@keyframes ai-dot {
  0%, 80%, 100% { opacity: 0.28; transform: translateY(0); }
  40% { opacity: 1; transform: translateY(-2px); }
}
.ai-streaming { position: relative; }
.ai-caret {
  display: inline-block;
  width: 2px;
  height: 1em;
  margin-left: 2px;
  vertical-align: -0.12em;
  background: var(--accent, #409eff);
  animation: ai-caret 1s steps(1, end) infinite;
}
@keyframes ai-caret {
  0%, 45% { opacity: 1; }
  50%, 100% { opacity: 0; }
}
.ai-run-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-top: 1px solid color-mix(in oklch, var(--accent) 28%, var(--app-border));
  background: color-mix(in oklch, var(--accent) 8%, transparent);
}
.ai-continue-bar {
  border-top-color: color-mix(in oklch, var(--el-color-warning) 35%, var(--app-border));
  background: color-mix(in oklch, var(--el-color-warning) 10%, transparent);
  flex-wrap: wrap;
}
.ai-run-bar-main {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.ai-run-bar-copy {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  font-size: 12px;
  color: var(--app-text-muted);
}
.ai-run-bar-copy strong {
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text, inherit);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ai-queue {
  border-top: 1px solid var(--app-border);
  padding: 8px 12px;
  background: color-mix(in oklch, var(--accent) 5%, transparent);
  max-height: 140px;
  overflow: auto;
}
.ai-queue-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: var(--app-text-muted);
  margin-bottom: 6px;
}
.ai-queue-head-actions { display: inline-flex; align-items: center; gap: 4px; }
.ai-queue-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 0;
  font-size: 12px;
}
.ai-queue-idx {
  flex-shrink: 0;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in oklch, var(--accent) 14%, transparent);
  color: var(--accent, #409eff);
  font-size: 11px;
}
.ai-queue-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ai-queue-icon-btn {
  padding: 4px !important;
  min-height: auto;
  height: auto;
}
.ai-composer { border-top: 1px solid var(--app-border); padding: 10px 12px; }
.ai-composer-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 8px; flex-wrap: wrap; }
.ai-queue-edit { flex: 1; min-width: 0; }
.ai-md :deep(.md-code-wrap) {
  position: relative;
  margin: 0.55em 0;
}
.ai-md :deep(.md-code-copy) {
  position: absolute;
  top: 6px;
  right: 6px;
  z-index: 1;
  border: 1px solid var(--app-border);
  border-radius: 4px;
  background: var(--app-panel-bg, #fff);
  color: var(--app-text-muted);
  font-size: 11px;
  padding: 2px 6px;
  cursor: pointer;
  opacity: 0;
}
.ai-md :deep(.md-code-wrap:hover .md-code-copy) { opacity: 1; }
.ai-md :deep(.md-table-wrap) {
  overflow-x: auto;
  max-width: 100%;
  margin: 0.55em 0;
}
.ai-md :deep(.md-link) {
  overflow-wrap: anywhere;
  word-break: break-word;
}
@media (max-width: 860px) {
  .ai-chat-layout {
    grid-template-columns: 1fr;
    grid-template-rows: auto 1fr;
    height: auto;
    min-height: 420px;
    overflow: auto;
  }
  .ai-sess { max-height: 180px; }
  .ai-msg-actions { opacity: 1; }
}
</style>
