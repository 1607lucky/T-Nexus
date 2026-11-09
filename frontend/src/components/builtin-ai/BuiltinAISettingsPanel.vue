<template>
  <div class="settings-panels">
    <section class="settings-block">
      <h3 class="section-title">接入</h3>
      <div class="app-card">
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">启用内置 AI</span>
            <div class="setting-control">
              <el-switch v-model="form.enabled" size="small" @change="emit('persist')" />
            </div>
          </div>
          <p class="setting-desc">关闭后对话不可用；配置仍保留。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">接口地址</span>
            <div class="setting-control setting-control-wide">
              <el-input
                v-model="form.baseUrl"
                size="small"
                placeholder="https://api.example.com/v1"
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
                v-model="form.model"
                size="small"
                style="width:220px"
                placeholder="模型名"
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
                v-model="form.apiKey"
                type="password"
                show-password
                size="small"
                :placeholder="settings.hasApiKey ? '已保存' : '密钥'"
                @focus="emit('apiKeyFocus')"
                @input="emit('apiKeyInput')"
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
              <el-switch v-model="form.allowTools" size="small" @change="emit('persist')" />
            </div>
          </div>
          <p class="setting-desc">开启后模型可通过本机工具面操作，闸门与 MCP 相同。</p>
        </div>
        <div class="setting-item">
          <div class="setting-head">
            <span class="setting-label">允许改动型工具</span>
            <div class="setting-control">
              <el-switch
                v-model="form.allowMutating"
                size="small"
                :disabled="!form.allowTools"
                @change="emit('persist')"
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
                v-model="form.maxRounds"
                :min="1"
                :max="24"
                size="small"
                controls-position="right"
                @change="emit('persist')"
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
                v-model="form.roundTimeoutSecs"
                :min="15"
                :max="600"
                size="small"
                controls-position="right"
                @change="emit('persist')"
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
                v-model="form.totalTimeoutSecs"
                :min="0"
                :max="3600"
                size="small"
                controls-position="right"
                @change="emit('persist')"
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
                v-model="form.dailyChatQuota"
                :min="0"
                :max="10000"
                size="small"
                controls-position="right"
                @change="emit('persist')"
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
            v-model="form.systemPrompt"
            type="textarea"
            :rows="6"
            size="small"
            class="setting-textarea"
            placeholder="留空使用默认提示"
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
// 表单对象由父级持有（v-model 直接改其属性），这里不复制状态，避免两边不同步。
const props = defineProps({
  form: { type: Object, required: true },
  settings: { type: Object, default: () => ({}) },
  testing: { type: Boolean, default: false },
  effectivePrompt: { type: String, default: '' },
  previewOpen: { type: Boolean, default: false },
})

const emit = defineEmits([
  'update:previewOpen',
  'persist',
  'testConn',
  'apiKeyFocus',
  'apiKeyInput',
  'apiKeyBlur',
  'restoreDefault',
])

const previewOpenLocal = computed({
  get: () => props.previewOpen,
  set: (v) => emit('update:previewOpen', v),
})
</script>

<style scoped>
.settings-panels {
  display: flex;
  flex-direction: column;
  gap: 22px;
  width: 100%;
}
.settings-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: 100%;
}
.section-title {
  margin: 0;
  padding: 0 2px;
  font-size: 16px;
  font-weight: 650;
  letter-spacing: 0.01em;
  color: var(--app-text);
}
.setting-item {
  padding: 14px 0;
  border-bottom: 1px solid var(--app-border);
}
.setting-item:last-child { border-bottom: none; }
.setting-item-stack .setting-desc { max-width: 100%; }
.setting-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
}
.setting-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text);
  min-width: 0;
}
.setting-desc {
  margin: 8px 0 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--app-text-muted);
  max-width: 72%;
}
.setting-control {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: flex-end;
}
.setting-control-wide {
  flex: 1;
  max-width: 420px;
  min-width: 200px;
}
.vault-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  justify-content: flex-end;
}
.idle-lock { gap: 8px; }
.unit { font-size: 12px; color: var(--app-text-muted); }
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
