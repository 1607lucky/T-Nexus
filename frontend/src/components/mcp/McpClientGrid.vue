<template>
  <section class="app-card">
    <div class="section-bar">
      <div>
        <h3 class="block-label" style="margin:0">接入编辑器</h3>
        <p class="section-hint" style="margin:4px 0 0">
          优先显示本机已安装的客户端；写入配置并签发令牌。本机对话用侧栏「内置 AI」。
        </p>
      </div>
    </div>
    <div class="client-grid">
      <div v-for="c in clients" :key="c.id" class="client-card" :class="{ dim: !c.installed && !c.linked }">
        <div class="client-top">
          <div class="client-name-row">
            <span class="client-avatar" :data-id="c.id">{{ avatarLetter(c.name) }}</span>
            <div>
              <div class="client-name-line">
                <strong>{{ c.name }}</strong>
                <span v-if="c.linked" class="tag linked">已接入</span>
                <span v-else-if="c.installed" class="tag host">已安装</span>
                <span v-else class="tag off">未检测到</span>
              </div>
              <p class="client-desc">{{ c.desc }}</p>
            </div>
          </div>
        </div>
        <div class="client-path-row">
          <el-input :model-value="c.configPath || c.config" readonly size="small" class="path-input" />
          <el-tooltip :content="guidanceTip(c)" placement="top">
            <button
              type="button"
              class="icon-btn guidance-btn"
              :class="{ stale: needsGuidance(c), ok: c.guidanceOk }"
              @click="emit('guidance', c)"
            >
              规则
              <span v-if="needsGuidance(c)" class="status-dot warn" aria-hidden="true" />
              <span v-else-if="c.guidanceOk" class="status-dot ok" aria-hidden="true" />
            </button>
          </el-tooltip>
          <template v-if="c.linked">
            <el-tooltip content="重新签发 Token 并刷新配置" placement="top">
              <button type="button" class="icon-btn" :disabled="!!busy" @click="emit('install', c)">
                <el-icon><Refresh /></el-icon>
              </button>
            </el-tooltip>
            <el-tooltip content="移除接入并删除专属 Token" placement="top">
              <button type="button" class="icon-btn danger" :disabled="!!busy" @click="emit('uninstall', c)">
                <el-icon><Delete /></el-icon>
              </button>
            </el-tooltip>
          </template>
          <el-button v-else type="primary" size="small" class="import-btn" :loading="busy === c.id" @click="emit('install', c)">
            + 接入
          </el-button>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup>
import { Refresh, Delete } from '@element-plus/icons-vue'
import { avatarLetter, guidanceTip, needsGuidance } from '../../utils/mcpCatalog'

// 客户端接入卡片：安装态、规则态、接入/移除三个动作。
// 判断（是否需要红点、提示怎么写）都在 utils/mcpCatalog 里，组件只渲染与回抛。
defineProps({
  clients: { type: Array, default: () => [] },
  busy: { type: String, default: '' },
})
const emit = defineEmits(['install', 'uninstall', 'guidance'])
</script>
