<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">服务器</h2>
          <p class="page-desc">别名 + 凭证加密落盘 · 可配代理与 AI 策略</p>
        </div>
        <div class="head-actions">
          <el-button
            size="small"
            :disabled="!selectedAliases.length"
            :loading="batchTesting"
            @click="batchTestSelected"
          >批量测连 ({{ selectedAliases.length }})</el-button>
          <el-button size="small" :disabled="!selectedAliases.length" @click="tplOpen = true">
            策略模板 ({{ selectedAliases.length }})
          </el-button>
          <el-button size="small" @click="openOutbound">出站白名单</el-button>
          <el-button size="small" @click="openDanger">危险黑名单</el-button>
          <el-button type="primary" size="small" @click="openCreate">+ 新增服务器</el-button>
        </div>
      </div>
    </header>
    <div class="page-scroll">
      <div v-if="!servers.length" class="app-empty">
        <div class="app-empty-title">还没有登记服务器</div>
        <div class="app-empty-desc">添加 SSH 服务器后，AI 只能通过别名受控访问，凭据加密落盘永不外泄。</div>
        <el-button type="primary" size="small" @click="openCreate">+ 新增第一台服务器</el-button>
      </div>
      <template v-else>
        <div class="filter-bar">
          <el-input v-model="filterQuery" size="small" clearable placeholder="搜索别名、主机、用户或跳板机…" style="width: 240px" />
          <el-select v-model="filterPolicy" size="small" clearable placeholder="全部策略" style="width: 130px">
            <el-option label="禁止" value="disabled" />
            <el-option label="只读" value="readonly" />
            <el-option label="审批" value="approval" />
            <el-option label="白名单" value="allowlist" />
            <el-option label="信任" value="trusted" />
          </el-select>
          <span v-if="filterQuery || filterPolicy" class="filter-count">{{ filteredServers.length }} / {{ servers.length }}</span>
        </div>
        <ServerTable
          :servers="filteredServers"
          :testing-alias="testingAlias"
          :test-status="testStatus"
          @edit="openEdit"
          @selection="onSelectionChange"
          @policy="openPolicy"
          @remove="remove"
          @test="onTestOne"
        />
      </template>
    </div>

    <ServerFormDialog
      v-model:open="dialogOpen"
      :editing="editing"
      :form="form"
      :servers="servers"
      :saving="saving"
      :proxy-testing="proxyTesting"
      :testing-alias="testingAlias"
      @reset="resetForm"
      @set="setFormField"
      @save="save"
      @test-proxy="testProxy"
      @test-conn="testConn"
      @pick-key="pickKeyFile"
      @secret-focus="onFormSecretFocus"
      @secret-blur="onFormSecretBlur"
    />

    <ServerPolicyTemplateDialog
      v-model:open="tplOpen"
      :templates="policyTemplates"
      :count="selectedAliases.length"
      :applying="tplApplying"
      @apply="applyTemplate"
    />

    <ServerPolicyDialog
      v-model:open="policyOpen"
      :form="policyForm"
      :saving="policySaving"
      @set="(k, v) => (policyForm[k] = v)"
      @save="savePolicy"
    />

    <ServerOutboundDialog
      v-model:open="outboundOpen"
      :loading="outboundLoading"
      :saving="outboundSaving"
      :disabled="outboundDisabled"
      :hosts-text="outboundHostsText"
      @update:disabled="(v) => (outboundDisabled = v)"
      @update:hosts-text="(v) => (outboundHostsText = v)"
      @save="saveOutbound"
    />

    <ServerDangerDialog
      v-model:open="dangerOpen"
      v-model:batch-open="batchDangerOpen"
      :loading="dangerLoading"
      :saving="dangerSaving"
      :validating="dangerValidating"
      :builtin-danger="builtinDanger"
      :custom-danger-list="customDangerList"
      :single-input="dangerSingleInput"
      :batch-text="batchDangerText"
      @update:single-input="(v) => (dangerSingleInput = v)"
      @update:batch-text="(v) => (batchDangerText = v)"
      @add-one="addCustomDangerOne"
      @open-batch="openBatchDanger"
      @add-batch="addCustomDangerBatch"
      @edit="editCustomDanger"
      @remove="removeCustomDanger"
      @save="saveDanger"
    />
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { onSecretBlur, onSecretFocus } from '../utils/secretMask'
import { filterServers } from '../utils/resourceFilter'
import { useSelection } from '../composables/useSelection'
import { usePolicyTemplate } from '../composables/usePolicyTemplate'
import { useServerList } from '../composables/useServerList'
import { useDangerPatterns, useOutboundSettings, useServerPolicyEditor } from '../composables/useServerGuards'
import * as App from '@/api/app'
import ServerTable from '../components/servers/ServerTable.vue'
import ServerFormDialog from '../components/servers/ServerFormDialog.vue'
import ServerPolicyTemplateDialog from '../components/servers/ServerPolicyTemplateDialog.vue'
import ServerPolicyDialog from '../components/servers/ServerPolicyDialog.vue'
import ServerOutboundDialog from '../components/servers/ServerOutboundDialog.vue'
import ServerDangerDialog from '../components/servers/ServerDangerDialog.vue'

// 服务器页只做装配：列表与编辑、策略编辑、出站与黑名单各一个 composable，
// 五块对话框各一个组件。页面自己只剩「刷新时机」与「字段回抛转存」。
const props = defineProps({ active: { type: Boolean, default: false } })

const { selected: selectedAliases, onSelectionChange } = useSelection()

const {
  servers,
  saving,
  proxyTesting,
  testingAlias,
  dialogOpen,
  editing,
  form,
  resetForm,
  openCreate,
  openEdit,
  load,
  pickKeyFile,
  save,
  testProxy,
  testConn,
  testRow,
  remove,
} = useServerList()

const { policyOpen, policySaving, policyForm, openPolicy, savePolicy } = useServerPolicyEditor({ onSaved: load })

const {
  outboundOpen,
  outboundLoading,
  outboundSaving,
  outboundDisabled,
  outboundHostsText,
  openOutbound,
  saveOutbound,
} = useOutboundSettings()

const {
  dangerOpen,
  dangerLoading,
  dangerSaving,
  dangerValidating,
  builtinDanger,
  customDangerList,
  dangerSingleInput,
  batchDangerOpen,
  batchDangerText,
  openDanger,
  addCustomDangerOne,
  openBatchDanger,
  addCustomDangerBatch,
  editCustomDanger,
  removeCustomDanger,
  saveDanger,
} = useDangerPatterns()

const { tplOpen, tplApplying, policyTemplates, loadPolicyTemplates, applyTemplate } = usePolicyTemplate({
  selected: selectedAliases,
  listTemplates: App.ListPolicyTemplates,
  apply: App.ApplyServerPolicyTemplate,
  unit: '台服务器',
  reload: load,
})

/**
 * 表单字段回抛：编辑对话框不持状态，改动都回到这里的 reactive form
 * @param {string} key 字段名
 * @param {*} value 新值
 */
function setFormField(key, value) {
  form[key] = value
}

/**
 * 聚焦密文框时抹掉掩码，方便直接输入新值
 * @param {string} key 字段名
 */
function onFormSecretFocus(key) {
  onSecretFocus(form, key)
}

/**
 * 失焦且没输入时恢复掩码，避免看起来像「清空了密码」
 * @param {string} key 字段名
 */
function onFormSecretBlur(key) {
  const flagMap = {
    password: 'hasPassword',
    keyPassphrase: 'hasKeyPassphrase',
    proxyPassword: 'proxyHasPassword',
  }
  onSecretBlur(form, key, !!form[flagMap[key]])
}

watch(
  () => props.active,
  (v) => {
    if (!v) return
    load()
    loadPolicyTemplates()
  },
  { immediate: true },
)

let offServersChanged = null
onMounted(() => {
  offServersChanged = EventsOn('servers:changed', load)
})
onUnmounted(() => {
  offServersChanged?.()
})

const filterQuery = ref('')
const filterPolicy = ref('')
const batchTesting = ref(false)
const testStatus = reactive({})
const filteredServers = computed(() =>
  filterServers(servers.value, { query: filterQuery.value, policy: filterPolicy.value }),
)

async function onTestOne(alias) {
  await testRow(alias)
}

async function batchTestSelected() {
  const list = [...selectedAliases.value]
  if (!list.length) return
  batchTesting.value = true
  let okCount = 0
  let failCount = 0
  try {
    for (const alias of list) {
      try {
        const res = await App.TestServerConnection(alias)
        if (res?.ok) {
          testStatus[alias] = { ok: true, msg: `连通正常 · ${res.os || ''}` }
          okCount += 1
        } else {
          testStatus[alias] = { ok: false, msg: res?.error || '测连失败' }
          failCount += 1
        }
      } catch (e) {
        testStatus[alias] = { ok: false, msg: e?.message || String(e) || '测连失败' }
        failCount += 1
      }
    }
    if (failCount === 0) ElMessage.success(`批量测连完成：${okCount} 台全部连通`)
    else ElMessage.warning(`批量测连完成：成功 ${okCount} 台，失败 ${failCount} 台`)
    await load()
  } finally {
    batchTesting.value = false
  }
}

defineExpose({ reload: load })
</script>

<style scoped>
.filter-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 10px;
}
.filter-count {
  font-size: 12px;
  color: var(--app-text-muted);
}
</style>
