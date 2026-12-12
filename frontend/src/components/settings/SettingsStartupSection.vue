<template>
  <SettingSection id="settings-startup" title="启动">
    <SettingRow label="开机自启" :desc="description">
      <el-switch
        :model-value="autoStart.enabled"
        size="small"
        :loading="saving"
        :disabled="!autoStart.supported"
        active-text="登录后自动打开"
        @change="(v) => emit('change', v)"
      />
      <template #below>
        <el-button
          v-if="autoStart.needsApproval"
          link
          type="primary"
          size="small"
          class="setting-action"
          @click="emit('open-settings')"
        >
          打开系统登录项设置
        </el-button>
      </template>
    </SettingRow>
  </SettingSection>
</template>

<script setup>
import SettingSection from './SettingSection.vue'
import SettingRow from './SettingRow.vue'
import { computed } from 'vue'
import { autoStartDescription } from '../../utils/settingsDigest'

// 启动区块：文案全由纯函数按后端状态决定（不支持的平台、待系统批准等分支都在那里）。
const props = defineProps({
  autoStart: { type: Object, required: true },
  saving: { type: Boolean, default: false },
})
const emit = defineEmits(['change', 'open-settings'])

const description = computed(() => autoStartDescription(props.autoStart))
</script>
