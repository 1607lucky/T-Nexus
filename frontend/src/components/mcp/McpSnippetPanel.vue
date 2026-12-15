<template>
  <section class="app-card manual-access-card">
    <div class="section-bar manual-head">
      <div>
        <h3 class="block-label" style="margin:0">接入其它客户端（通用配置）</h3>
        <p class="section-hint" style="margin:4px 0 0">
          未出现在上方列表的编辑器或终端，优先用「让助手代配」一键接入；也可按表单或配置文件手动填入。
        </p>
      </div>
      <span v-if="copySource.hasToken" class="tag linked">已生成专属令牌</span>
      <span v-else class="tag off">未生成令牌</span>
    </div>

    <div class="manual-token-bar">
      <el-input
        :model-value="tokenName"
        size="small"
        clearable
        class="manual-name-input"
        placeholder="备注名（可选，如 其它编辑器）"
        @update:model-value="(v) => emit('update:tokenName', v)"
      />
      <el-button
        size="small"
        :type="copySource.hasToken ? 'default' : 'primary'"
        :plain="copySource.hasToken"
        :loading="issuing"
        @click="emit('issue-token')"
      >
        {{ copySource.hasToken ? '重新生成令牌' : '生成专属令牌' }}
      </el-button>
      <el-button
        v-if="copySource.hasToken"
        size="small"
        @click="emit('copy', copySource.token)"
      >
        复制专属令牌
      </el-button>
      <el-button
        v-if="copySource.hasToken"
        size="small"
        text
        @click="revealToken = !revealToken"
      >
        {{ revealToken ? '隐藏明文' : '显示明文' }}
      </el-button>
      <el-button
        v-if="copySource.hasToken"
        size="small"
        text
        @click="onClearToken"
      >
        清空
      </el-button>
    </div>

    <p v-if="copySource.hasToken" class="system-setting-hint manual-token-note">
      明文令牌仅存于本次页面内存，界面默认打码展示，复制时自动填入真实值；可在「Scoped Token」页随时吊销。
    </p>
    <p v-if="!online" class="system-setting-hint manual-warn-note">
      提示：当前 HTTP 服务未开启。若使用 HTTP 模式接入，请先开启上方「启用 HTTP」开关。
    </p>

    <el-tabs v-model="modeTab" class="manual-sub-tabs">
      <!-- 1) 第一项：让目标编辑器里的助手自动配置（默认保护令牌） -->
      <el-tab-pane label="让助手代配（提示词）" name="prompt">
        <div class="manual-prompt-toolbar">
          <div class="manual-dialect-bar" role="tablist" aria-label="代配传输方式">
            <button
              type="button"
              class="manual-dialect-btn"
              :class="{ active: promptTransport === 'http' }"
              @click="promptTransport = 'http'"
            >
              HTTP 模式（推荐）
            </button>
            <button
              type="button"
              class="manual-dialect-btn"
              :class="{ active: promptTransport === 'stdio' }"
              @click="promptTransport = 'stdio'"
            >
              stdio 模式
            </button>
          </div>
          <label class="manual-protect-toggle">
            <el-switch v-model="placeholderOnly" size="small" />
            <span>仅用占位符（不向助手发送明文）</span>
          </label>
        </div>

        <pre class="mono pre manual-prompt-pre">{{ promptPreviewText }}</pre>

        <div class="manual-actions">
          <el-button
            type="primary"
            size="small"
            :loading="issuing"
            @click="emit('one-click-prompt', { transport: promptTransport, placeholderOnly })"
          >
            {{ copySource.hasToken ? '一键复制接入提示词' : '一键生成令牌并复制提示词' }}
          </el-button>
          <el-button
            v-if="placeholderOnly && copySource.hasToken"
            size="small"
            plain
            @click="emit('copy', copySource.token)"
          >
            复制专属令牌
          </el-button>
          <span class="system-setting-hint">
            <template v-if="placeholderOnly">
              ① 发送提示词让助手写好配置 → ② 点「复制专属令牌」替换文件中的 &lt;TNEXUS_TOKEN&gt;，明文不进对话。
            </template>
            <template v-else>
              复制时自动带入真实令牌（界面保持打码、仅限本机访问，提示词已禁止助手回显明文，用完可随时吊销）。
            </template>
          </span>
        </div>
      </el-tab-pane>

      <!-- 2) 图形表单：逐项复制，适合提供 GUI 表单的客户端 -->
      <el-tab-pane label="图形表单" name="form">
        <div class="manual-form-groups">
          <div v-for="group in formGroups" :key="group.id" class="manual-form-group">
            <div class="manual-group-head">
              <strong>{{ group.title }}</strong>
              <span class="system-setting-hint">{{ group.hint }}</span>
            </div>
            <div class="manual-field-list">
              <div v-for="field in group.fields" :key="field.key" class="manual-field-row">
                <span class="manual-field-label">{{ field.label }}</span>
                <code class="mono manual-field-val" :class="{ placeholder: field.sensitive && !copySource.hasToken }">
                  {{ field.value }}
                </code>
                <el-button size="small" @click="emit('copy', field.copyValue)">复制</el-button>
              </div>
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- 3) 多方言配置文件：mcpServers JSON / servers JSON / TOML -->
      <el-tab-pane label="配置文件 (JSON / TOML)" name="config">
        <div class="manual-dialect-bar" role="tablist" aria-label="配置格式">
          <button
            v-for="cfg in displayConfigs"
            :key="cfg.key"
            type="button"
            class="manual-dialect-btn"
            :class="{ active: configDialect === cfg.key }"
            @click="configDialect = cfg.key"
          >
            {{ cfg.label }}
          </button>
        </div>
        <pre class="mono pre">{{ activeDisplayConfig.code }}</pre>
        <div class="manual-actions">
          <el-button type="primary" plain size="small" @click="emit('copy', activeCopyConfig.code)">
            复制{{ activeDisplayConfig.label }}
          </el-button>
          <span class="system-setting-hint">{{ activeDisplayConfig.hint }}</span>
        </div>
      </el-tab-pane>
    </el-tabs>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import {
  buildAISelfConfigPrompt,
  buildFormFieldGroups,
  buildUniversalConfigs,
  resolveManualSource,
} from '../../utils/mcpManualAccess'

// 通用接入展示组件：不直接调用后端 API，只消费 snippets / token 状态并回抛事件。
const props = defineProps({
  snippets: { type: Object, default: () => ({}) },
  token: { type: String, default: '' },
  tokenName: { type: String, default: '' },
  issuing: { type: Boolean, default: false },
  online: { type: Boolean, default: false },
})

const emit = defineEmits(['copy', 'issue-token', 'clear-token', 'one-click-prompt', 'update:tokenName'])

const modeTab = ref('prompt')
const configDialect = ref('mcpServersHttp')
const promptTransport = ref('http')
const placeholderOnly = ref(false)
const revealToken = ref(false)

const copySource = computed(() => resolveManualSource(props.snippets, props.token))
const displaySource = computed(() =>
  resolveManualSource(props.snippets, props.token, { masked: !revealToken.value }),
)
const formGroups = computed(() => buildFormFieldGroups(displaySource.value, copySource.value))
const displayConfigs = computed(() => buildUniversalConfigs(displaySource.value))
const copyConfigs = computed(() => buildUniversalConfigs(copySource.value))
const activeDisplayConfig = computed(
  () => displayConfigs.value.find((c) => c.key === configDialect.value) || displayConfigs.value[0],
)
const activeCopyConfig = computed(
  () => copyConfigs.value.find((c) => c.key === configDialect.value) || copyConfigs.value[0],
)
const promptPreviewText = computed(() =>
  buildAISelfConfigPrompt(displaySource.value, promptTransport.value, { placeholderOnly: placeholderOnly.value }),
)

function onClearToken() {
  revealToken.value = false
  emit('clear-token')
}
</script>
