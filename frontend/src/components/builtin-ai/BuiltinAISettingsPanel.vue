<template>
  <div class="settings-panels">
    <section class="settings-block">
      <h3 class="section-title">接入</h3>
      <div class="app-card">
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">启用内置 AI</span>
            <div class="setting-control">
              <el-switch
                :model-value="form.enabled"
                size="small"
                @update:model-value="(v) => set('enabled', v, 'persist')"
              />
            </div>
          </div>
          <p class="setting-desc">关闭后对话不可用；配置仍保留。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">模型档案</span>
            <div class="setting-control vault-actions">
              <el-select
                :model-value="form.activeProfileId || ''"
                size="small"
                clearable
                placeholder="未选择档案"
                style="width:180px"
                @change="(v) => emit('selectProfile', v || '')"
              >
                <el-option
                  v-for="p in (form.profiles || [])"
                  :key="p.id"
                  :label="`${p.name} (${p.model})`"
                  :value="p.id"
                />
              </el-select>
              <el-button size="small" plain @click="emit('saveProfile')">另存档案</el-button>
              <el-button
                v-if="form.activeProfileId"
                size="small"
                type="danger"
                plain
                @click="emit('deleteProfile')"
              >删除</el-button>
            </div>
          </div>
          <p class="setting-desc">可保存多套接口与模型，在对话页顶部一键切换。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">接口地址</span>
            <div class="setting-control setting-control-wide">
              <el-input
                :model-value="form.baseUrl"
                size="small"
                placeholder="https://api.example.com/v1"
                @update:model-value="(v) => set('baseUrl', v)"
                @blur="emit('persist')"
              />
            </div>
          </div>
          <p class="setting-desc">兼容协议的 /v1 根地址，无需写到 chat/completions。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">模型</span>
            <div class="setting-control">
              <el-input
                :model-value="form.model"
                size="small"
                style="width:220px"
                placeholder="模型名"
                @update:model-value="(v) => set('model', v)"
                @blur="emit('persist')"
              />
            </div>
          </div>
          <p class="setting-desc">服务商侧的模型标识，按对方文档填写。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">API Key</span>
            <div class="setting-control setting-control-wide">
              <el-input
                :model-value="form.apiKey"
                type="password"
                show-password
                size="small"
                :placeholder="settings.hasApiKey ? '已保存' : '密钥'"
                @update:model-value="onKeyInput"
                @focus="emit('apiKeyFocus')"
                @blur="emit('apiKeyBlur')"
              />
            </div>
          </div>
          <p class="setting-desc">
            已配置时显示为掩码。离开输入框若有改动会询问是否保存；填 <code>-</code> 可清空。
          </p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">连接</span>
            <div class="setting-control vault-actions">
              <el-button size="small" :loading="testing" @click="emit('testConn')">测连</el-button>
            </div>
          </div>
          <p class="setting-desc">发一条极短请求验证当前配置是否可用。</p>
        </div>
      </div>
    </section>

    <section class="settings-block">
      <h3 class="section-title">工具</h3>
      <div class="app-card">
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">允许调用工具</span>
            <div class="setting-control">
              <el-switch
                :model-value="form.allowTools"
                size="small"
                @update:model-value="(v) => set('allowTools', v, 'persist')"
              />
            </div>
          </div>
          <p class="setting-desc">开启后模型可通过本机工具面操作，闸门与 MCP 相同。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">允许改动型工具</span>
            <div class="setting-control">
              <el-switch
                :model-value="form.allowMutating"
                size="small"
                :disabled="!form.allowTools"
                @update:model-value="(v) => set('allowMutating', v, 'persist')"
              />
            </div>
          </div>
          <p class="setting-desc">关闭则只暴露只读/元工具；开启后改动型仍须审批。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">工具最大轮次</span>
            <div class="setting-control">
              <el-input-number
                :model-value="form.maxRounds"
                :min="1"
                :max="24"
                size="small"
                controls-position="right"
                @update:model-value="(v) => set('maxRounds', v, 'persist')"
              />
            </div>
          </div>
          <p class="setting-desc">单次对话中「模型 ↔ 工具」循环上限，防止空转。</p>
        </div>
      </div>
    </section>

    <section class="settings-block">
      <h3 class="section-title">超时与配额</h3>
      <div class="app-card">
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">单轮超时</span>
            <div class="setting-control idle-lock">
              <el-input-number
                :model-value="form.roundTimeoutSecs"
                :min="15"
                :max="600"
                size="small"
                controls-position="right"
                @update:model-value="(v) => set('roundTimeoutSecs', v, 'persist')"
              />
              <span class="unit">秒</span>
            </div>
          </div>
          <p class="setting-desc">单次模型请求（含流式读完）的时限。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">总超时</span>
            <div class="setting-control idle-lock">
              <el-input-number
                :model-value="form.totalTimeoutSecs"
                :min="0"
                :max="3600"
                size="small"
                controls-position="right"
                @update:model-value="(v) => set('totalTimeoutSecs', v, 'persist')"
              />
              <span class="unit">秒</span>
            </div>
          </div>
          <p class="setting-desc">整次对话含工具调用；设为 0 表示不额外限制总时长。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">每日对话上限</span>
            <div class="setting-control idle-lock">
              <el-input-number
                :model-value="form.dailyChatQuota"
                :min="0"
                :max="10000"
                size="small"
                controls-position="right"
                @update:model-value="(v) => set('dailyChatQuota', v, 'persist')"
              />
              <span class="unit">次</span>
            </div>
          </div>
          <p class="setting-desc">按用户发送次数计；0 表示不限。明日自动重置。</p>
        </div>
        <div v-if="form.dailyChatQuota > 0" class="setting-item">
          <div class="setting-head">
            <span class="setting-label">今日用量</span>
            <div class="setting-control">
              <span class="quota-used">{{ settings.dailyChatUsed || 0 }} / {{ form.dailyChatQuota }}</span>
            </div>
          </div>
          <p class="setting-desc">当前自然日已发送的对话次数。</p>
        </div>
      </div>
    </section>

    <section class="settings-block">
      <h3 class="section-title">系统提示词</h3>
      <div class="app-card">
        <div class="setting-item setting-item-stack">
          <div class="setting-head">
            <span class="setting-label">自定义提示</span>
          </div>
          <p class="setting-desc">留空使用内置默认提示（角色、脱敏与工具纪律）。</p>
          <div class="setting-prompt-actions">
            <el-button size="small" plain @click="emit('restoreDefault')">恢复默认</el-button>
            <el-button size="small" link type="primary" @click="previewOpenLocal = !previewOpenLocal">
              {{ previewOpenLocal ? '收起预览' : '预览生效稿' }}
            </el-button>
          </div>
          <el-input
            :model-value="form.systemPrompt"
            type="textarea"
            :rows="6"
            size="small"
            class="setting-textarea"
            placeholder="留空使用默认提示"
            @update:model-value="(v) => set('systemPrompt', v)"
            @blur="emit('persist')"
          />
          <pre v-if="previewOpenLocal" class="ai-prompt-preview">{{ effectivePrompt }}</pre>
          <p class="setting-desc">单会话最多约 {{ settings.maxMessages || 200 }} 条消息，会话列表最多 {{ settings.maxSessions || 40 }} 个。</p>
        </div>
      </div>
    </section>
  </div>
</template>

<script setup>
import { computed } from 'vue'

// 模型设置面板：只负责表单呈现与事件上抛。
// 表单对象由父级持有，这里不直接改 props（否则同一份状态有两个写入者）。
// 所有改动都经 patch 事件回到父级，父级决定是否立即落盘。
const props = defineProps({
  form: { type: Object, required: true },
  settings: { type: Object, default: () => ({}) },
  testing: { type: Boolean, default: false },
  effectivePrompt: { type: String, default: '' },
  previewOpen: { type: Boolean, default: false },
})

const emit = defineEmits([
  'update:previewOpen',
  'patch',
  'persist',
  'testConn',
  'apiKeyFocus',
  'apiKeyInput',
  'apiKeyBlur',
  'restoreDefault',
  'selectProfile',
  'saveProfile',
  'deleteProfile',
])

const previewOpenLocal = computed({
  get: () => props.previewOpen,
  set: (v) => emit('update:previewOpen', v),
})

/**
 * 改一个字段并上抛给父级
 * @param {string} key 字段名
 * @param {*} value 新值
 * @param {''|'persist'} after 置为 persist 时父级会顺手落盘
 * @returns {void}
 */
function set(key, value, after = '') {
  emit('patch', { [key]: value })
  if (after === 'persist') emit('persist')
}

/**
 * Key 输入：先标记「已改动」，再回抛值（失焦时才确认保存）
 * @param {string} v 输入值
 * @returns {void}
 */
function onKeyInput(v) {
  emit('apiKeyInput')
  set('apiKey', v)
}
</script>

<style scoped>
/* 区块 / 行 / 说明的骨架已在 styles/settings-form.css 收口（.settings-panels 作用域），
   这里只留本面板独有的控件宽度与预览块。 */
.setting-textarea { margin-top: 10px; width: 100%; max-width: 720px; }
.quota-used { font-size: 13px; font-weight: 600; color: var(--app-text); }
.setting-prompt-actions { display: flex; gap: 8px; margin: 0 0 8px; }
.ai-prompt-preview {
  margin: 10px 0 0;
  padding: 10px 12px;
  max-height: 220px;
  overflow: auto;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  border: 1px solid var(--app-border);
  border-radius: 6px;
  background: var(--app-inset-bg, transparent);
  color: var(--app-text-muted);
}
</style>
