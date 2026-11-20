<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">服务器</h2>
          <p class="page-desc">登记别名、凭证、出站代理与 AI 策略；密码加密落盘，MCP 永不回传明文</p>
        </div>
        <div class="head-actions">
          <el-button size="small" :disabled="!selectedAliases.length" @click="tplOpen = true">策略模板 ({{ selectedAliases.length }})</el-button>
          <el-button size="small" @click="openOutbound">出站白名单</el-button>
          <el-button size="small" @click="openDanger">危险黑名单</el-button>
          <el-button type="primary" size="small" @click="openCreate">+ 新增服务器</el-button>
        </div>
      </div>
    </header>
    <div class="page-scroll">
      <section class="app-card">
        <el-table
          :data="servers"
          size="small"
          empty-text="暂无服务器"
          row-key="alias"
          @row-click="openEdit"
          @selection-change="onSelServers"
        >
          <el-table-column type="selection" width="40" />
          <el-table-column prop="alias" label="别名" min-width="140" show-overflow-tooltip class-name="col-nowrap" />
          <el-table-column prop="host" label="主机" min-width="140" show-overflow-tooltip class-name="col-nowrap" />
          <el-table-column prop="port" label="端口" width="70" />
          <el-table-column prop="user" label="用户" width="90" />
          <el-table-column prop="os" label="OS" width="90" />
          <el-table-column label="代理" width="80">
            <template #default="{ row }">{{ row.proxy?.mode === 'manual' ? '是' : '—' }}</template>
          </el-table-column>
          <el-table-column label="AI 策略" width="100">
            <template #default="{ row }">{{ policyShort(row.aiPolicy) }}</template>
          </el-table-column>
          <el-table-column label="密码" width="70">
            <template #default="{ row }">{{ row.hasPassword ? '已存' : '—' }}</template>
          </el-table-column>
          <el-table-column label="操作" width="200" fixed="right">
            <template #default="{ row }">
              <el-button
                link
                type="primary"
                :loading="testingAlias === row.alias"
                @click.stop="testRow(row.alias)"
              >测连</el-button>
              <el-button link type="primary" @click.stop="openPolicy(row)">策略</el-button>
              <el-button link type="danger" @click.stop="remove(row.alias)">删除</el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>
    </div>

    <el-dialog
      v-model="dialogOpen"
      :title="editing ? '编辑服务器' : '新增服务器'"
      width="620px"
      append-to-body
      destroy-on-close
      @closed="resetForm"
    >
      <el-form label-position="top" size="small">
        <div class="form-grid">
          <el-form-item label="别名" required>
            <el-input v-model="form.alias" placeholder="唯一别名，可修改" />
          </el-form-item>
          <el-form-item label="主机" required>
            <el-input v-model="form.host" placeholder="IP 或域名" />
          </el-form-item>
          <el-form-item label="端口">
            <el-input-number v-model="form.port" :min="1" :max="65535" controls-position="right" style="width:100%" />
          </el-form-item>
          <el-form-item label="用户" required>
            <el-input v-model="form.user" />
          </el-form-item>
          <el-form-item :label="form.hasPassword ? '密码（已保存）' : '密码'">
            <el-input
              v-model="form.password"
              type="password"
              show-password
              :placeholder="form.hasPassword ? '已保存' : ''"
              @focus="onSecretFocus(form, 'password')"
              @blur="onSecretBlur(form, 'password', form.hasPassword)"
            />
          </el-form-item>
          <el-form-item label="私钥路径" class="full-row">
            <div class="path-pick">
              <el-input v-model="form.keyFile" placeholder="可选，选择私钥文件" readonly />
              <el-button size="small" @click="pickKeyFile">选择</el-button>
              <el-button v-if="form.keyFile" size="small" text @click="form.keyFile = ''">清除</el-button>
            </div>
          </el-form-item>
          <el-form-item :label="form.hasKeyPassphrase ? '私钥口令（已保存）' : '私钥口令'">
            <el-input
              v-model="form.keyPassphrase"
              type="password"
              show-password
              :placeholder="form.hasKeyPassphrase ? '已保存' : '可选'"
              @focus="onSecretFocus(form, 'keyPassphrase')"
              @blur="onSecretBlur(form, 'keyPassphrase', form.hasKeyPassphrase)"
            />
          </el-form-item>
          <el-form-item label="AI 策略">
            <el-select v-model="form.aiPolicy" style="width:100%">
              <el-option v-for="p in policies" :key="p.value" :label="p.label" :value="p.value" />
            </el-select>
          </el-form-item>
          <el-form-item v-if="form.aiPolicy === 'allowlist'" label="AI 白名单" class="full-row">
            <el-input
              v-model="form.aiAllowlistText"
              type="textarea"
              :rows="3"
              placeholder="每行一条命令前缀或正则；只读命中才 auto，改动仍审批"
            />
          </el-form-item>
          <el-form-item label="sudo">
            <el-switch v-model="form.aiAllowSudo" active-text="允许" inactive-text="禁止" />
          </el-form-item>

          <el-form-item label="出站代理" class="full-row">
            <el-select v-model="form.proxyMode" style="width:100%">
              <el-option label="直连" value="none" />
              <el-option label="HTTP / SOCKS" value="manual" />
            </el-select>
          </el-form-item>
          <template v-if="form.proxyMode === 'manual'">
            <el-form-item label="代理类型">
              <el-select v-model="form.proxyType" style="width:100%">
                <el-option label="HTTP" value="http" />
                <el-option label="SOCKS5" value="socks" />
              </el-select>
            </el-form-item>
            <el-form-item label="代理主机" required>
              <el-input v-model="form.proxyHost" placeholder="127.0.0.1" />
            </el-form-item>
            <el-form-item label="代理端口" required>
              <el-input-number v-model="form.proxyPort" :min="1" :max="65535" controls-position="right" style="width:100%" />
            </el-form-item>
            <el-form-item label="代理用户">
              <el-input v-model="form.proxyUser" placeholder="可选" />
            </el-form-item>
            <el-form-item :label="form.proxyHasPassword ? '代理密码（已保存）' : '代理密码'">
              <el-input
                v-model="form.proxyPassword"
                type="password"
                show-password
                :placeholder="form.proxyHasPassword ? '已保存' : '可选'"
                @focus="onSecretFocus(form, 'proxyPassword')"
                @blur="onSecretBlur(form, 'proxyPassword', form.proxyHasPassword)"
              />
            </el-form-item>
          </template>
        </div>
      </el-form>
      <template #footer>
        <el-button
          size="small"
          :disabled="form.proxyMode !== 'manual'"
          :loading="proxyTesting"
          @click="testProxy"
        >测代理</el-button>
        <el-button
          size="small"
          :disabled="!form.alias"
          :loading="!!testingAlias && testingAlias === form.alias"
          @click="testConn"
        >测连</el-button>
        <el-button @click="dialogOpen = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="tplOpen" title="套用策略模板" width="520px" append-to-body destroy-on-close>
      <p class="field-hint">将选中的 {{ selectedAliases.length }} 台服务器统一设为下列预设之一。</p>
      <div class="tpl-list">
        <button
          v-for="t in policyTemplates"
          :key="t.id"
          type="button"
          class="tpl-card"
          :disabled="tplApplying"
          @click="applyTemplate(t.id)"
        >
          <strong>{{ t.label }}</strong>
          <span>{{ t.hint }}</span>
        </button>
      </div>
      <template #footer>
        <el-button @click="tplOpen = false">取消</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="policyOpen" title="AI 策略" width="480px" append-to-body destroy-on-close>
      <el-form label-position="top" size="small">
        <el-form-item label="服务器">
          <el-input :model-value="policyForm.alias" disabled />
        </el-form-item>
        <el-form-item label="AI 策略">
          <el-select v-model="policyForm.aiPolicy" style="width:100%">
            <el-option v-for="p in policies" :key="p.value" :label="p.label" :value="p.value" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="policyForm.aiPolicy === 'allowlist'" label="AI 白名单">
          <el-input
            v-model="policyForm.aiAllowlistText"
            type="textarea"
            :rows="4"
            placeholder="每行一条命令前缀或正则；只读命中才 auto，改动仍审批"
          />
        </el-form-item>
        <el-form-item label="sudo">
          <el-switch v-model="policyForm.aiAllowSudo" active-text="允许" inactive-text="禁止" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="policyOpen = false">取消</el-button>
        <el-button type="primary" :loading="policySaving" @click="savePolicy">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="outboundOpen" title="出站白名单" width="560px" append-to-body>
      <div v-loading="outboundLoading">
        <el-checkbox v-model="outboundDisabled">关闭出站白名单检查</el-checkbox>
        <p class="field-hint">每行一个 host（不含协议）；拦截 curl/wget 等访问未列出主机</p>
        <el-input v-model="outboundHostsText" type="textarea" :rows="10" placeholder="github.com&#10;registry.npmjs.org" />
      </div>
      <template #footer>
        <el-button size="small" @click="outboundOpen = false">取消</el-button>
        <el-button size="small" type="primary" :loading="outboundSaving" @click="saveOutbound">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="dangerOpen" title="危险黑名单" width="760px" append-to-body>
      <div v-loading="dangerLoading">
        <h4 class="mini-title">内置（只读）</h4>
        <el-table :data="builtinDanger" size="small" max-height="200" empty-text="无">
          <el-table-column prop="kind" label="类型" width="80" />
          <el-table-column prop="label" label="说明" width="160" show-overflow-tooltip />
          <el-table-column prop="pattern" label="规则" show-overflow-tooltip />
        </el-table>

        <h4 class="mini-title" style="margin-top:14px">自定义正则</h4>
        <p class="field-hint">命中后强制人工审批（非永久拦截）。使用 Go regexp 语法，添加时即时校验。</p>
        <el-table :data="customDangerRows" size="small" max-height="200" empty-text="暂无自定义规则">
          <el-table-column type="index" label="#" width="48" />
          <el-table-column label="正则" min-width="280" show-overflow-tooltip>
            <template #default="{ row }"><code class="mono-cell">{{ row.pattern }}</code></template>
          </el-table-column>
          <el-table-column label="操作" width="120" fixed="right">
            <template #default="{ row, $index }">
              <el-button link type="primary" @click="editCustomDanger($index)">改</el-button>
              <el-button link type="danger" @click="removeCustomDanger($index)">删</el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="danger-add-row">
          <el-input
            v-model="dangerSingleInput"
            size="small"
            clearable
            placeholder="输入一条 Go 正则，如 (?i)\brm\s+-rf\s+/tmp/"
            @keyup.enter="addCustomDangerOne"
          />
          <el-button size="small" type="primary" :loading="dangerValidating" @click="addCustomDangerOne">添加一条</el-button>
          <el-button size="small" @click="openBatchDanger">批量添加</el-button>
        </div>
      </div>
      <template #footer>
        <el-button size="small" @click="dangerOpen = false">取消</el-button>
        <el-button size="small" type="primary" :loading="dangerSaving" @click="saveDanger">保存自定义</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="batchDangerOpen" title="批量添加危险正则" width="560px" append-to-body>
      <p class="field-hint">每行一条；全部通过 Go regexp 校验后才会加入列表。任一条无效则整批不添加。</p>
      <el-input
        v-model="batchDangerText"
        type="textarea"
        :rows="10"
        placeholder="(?i)\brm\s+-rf\s+/data/&#10;(?i)\bmkfs\b"
      />
      <template #footer>
        <el-button size="small" @click="batchDangerOpen = false">取消</el-button>
        <el-button size="small" type="primary" :loading="dangerValidating" @click="addCustomDangerBatch">校验并添加</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { displaySecret, secretForSave, onSecretFocus, onSecretBlur } from '../utils/secretMask'
import { useSelection } from '../composables/useSelection'
import { usePolicyTemplate } from '../composables/usePolicyTemplate'
import { useCrudDialog } from '../composables/useCrudDialog'
import * as App from '@/api/app'

const props = defineProps({ active: { type: Boolean, default: false } })
const policies = [
  { value: 'disabled', label: 'disabled · 不对 AI 开放' },
  { value: 'readonly', label: 'readonly · 只读 auto，改动拒绝' },
  { value: 'approval', label: 'approval · 非元工具一律审批' },
  { value: 'allowlist', label: 'allowlist · 只读白名单 auto，改动一律审批' },
  { value: 'trusted', label: 'trusted · 只读 auto，改动一律审批' },
]
const servers = ref([])
const { selected: selectedAliases, onSelectionChange } = useSelection()
const { tplOpen, tplApplying, policyTemplates, loadPolicyTemplates, applyTemplate } = usePolicyTemplate({
  selected: selectedAliases,
  listTemplates: App.ListPolicyTemplates,
  apply: App.ApplyServerPolicyTemplate,
  unit: '台服务器',
  reload: load,
})
function onSelServers(rows) {
  onSelectionChange(rows)
}
function policyShort(v) {
  const map = { disabled: '禁止', readonly: '只读', approval: '审批', allowlist: '白名单', trusted: '信任' }
  return map[v] || v || '禁止'
}
const testingAlias = ref('')
const saving = ref(false)
const proxyTesting = ref(false)
const policyOpen = ref(false)
const policySaving = ref(false)
const policyForm = reactive({
  alias: '',
  host: '',
  port: 22,
  user: '',
  keyFile: '',
  os: '',
  aiPolicy: 'disabled',
  aiAllowSudo: false,
  aiAllowlistText: '',
})

const outboundOpen = ref(false)
const outboundLoading = ref(false)
const outboundSaving = ref(false)
const outboundDisabled = ref(false)
const outboundHostsText = ref('')
const dangerOpen = ref(false)
const dangerLoading = ref(false)
const dangerSaving = ref(false)
const dangerValidating = ref(false)
const builtinDanger = ref([])
const customDangerList = ref([])
const dangerSingleInput = ref('')
const batchDangerOpen = ref(false)
const batchDangerText = ref('')

const customDangerRows = computed(() =>
  (customDangerList.value || []).map((pattern) => ({ pattern })),
)

function allowlistToText(list) {
  return Array.isArray(list) ? list.filter(Boolean).join('\n') : ''
}

function textToAllowlist(text) {
  return String(text || '')
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
}

function blankForm() {
  return {
    alias: '',
    host: '',
    port: 22,
    user: '',
    password: '',
    keyFile: '',
    keyPassphrase: '',
    aiPolicy: 'disabled',
    aiAllowSudo: false,
    aiAllowlistText: '',
    hasPassword: false,
    hasKeyPassphrase: false,
    proxyMode: 'none',
    proxyType: 'http',
    proxyHost: '',
    proxyPort: 7890,
    proxyUser: '',
    proxyPassword: '',
    proxyHasPassword: false,
  }
}

const { dialogOpen, editing, originalAlias, form, resetForm, openCreate, openEdit } = useCrudDialog({
  blankForm,
  fromRow: (row) => {
    const p = row.proxy || {}
    const hasPassword = !!row.hasPassword
    const hasKeyPassphrase = !!row.hasKeyPassphrase
    const proxyHasPassword = !!p.hasPassword
    return {
      alias: row.alias || '',
      host: row.host || '',
      port: row.port || 22,
      user: row.user || '',
      keyFile: row.keyFile || '',
      aiPolicy: row.aiPolicy || 'disabled',
      aiAllowSudo: !!row.aiAllowSudo,
      aiAllowlistText: allowlistToText(row.aiAllowlist),
      hasPassword,
      hasKeyPassphrase,
      password: displaySecret(hasPassword),
      keyPassphrase: displaySecret(hasKeyPassphrase),
      proxyMode: p.mode === 'manual' ? 'manual' : 'none',
      proxyType: p.type === 'socks' ? 'socks' : 'http',
      proxyHost: p.host || '',
      proxyPort: p.port || 7890,
      proxyUser: p.user || '',
      proxyPassword: displaySecret(proxyHasPassword),
      proxyHasPassword,
    }
  },
})

function proxyPayload() {
  return {
    mode: form.proxyMode === 'manual' ? 'manual' : 'none',
    type: form.proxyType === 'socks' ? 'socks' : 'http',
    host: form.proxyHost || '',
    port: Number(form.proxyPort) || 0,
    user: form.proxyUser || '',
    password: secretForSave(form.proxyPassword),
  }
}

function serverPayload(extra = {}) {
  const policy = form.aiPolicy || 'disabled'
  return {
    alias: form.alias.trim(),
    previousAlias: editing.value ? originalAlias.value : '',
    host: form.host.trim(),
    port: form.port || 22,
    user: form.user.trim(),
    password: secretForSave(form.password),
    keyFile: form.keyFile || '',
    keyPassphrase: secretForSave(form.keyPassphrase),
    aiPolicy: policy,
    aiAllowSudo: !!form.aiAllowSudo,
    aiAllowlist: policy === 'allowlist' ? textToAllowlist(form.aiAllowlistText) : [],
    proxy: proxyPayload(),
    ...extra,
  }
}

async function load() {
  servers.value = await App.ListServers() || []
}

async function pickKeyFile() {
  try {
    const path = await App.SelectKeyFile()
    if (path) form.keyFile = path
  } catch (e) {
    const msg = String(e?.message || e || '')
    if (msg && msg !== '已取消') ElMessage.error(friendlyError(msg))
  }
}

function openPolicy(row) {
  Object.assign(policyForm, {
    alias: row.alias || '',
    host: row.host || '',
    port: row.port || 22,
    user: row.user || '',
    keyFile: row.keyFile || '',
    os: row.os || '',
    aiPolicy: row.aiPolicy || 'disabled',
    aiAllowSudo: !!row.aiAllowSudo,
    aiAllowlistText: allowlistToText(row.aiAllowlist),
  })
  policyOpen.value = true
}

async function savePolicy() {
  policySaving.value = true
  try {
    const policy = policyForm.aiPolicy || 'disabled'
    await App.SaveServer({
      alias: policyForm.alias,
      host: policyForm.host,
      port: policyForm.port,
      user: policyForm.user,
      keyFile: policyForm.keyFile,
      os: policyForm.os,
      aiPolicy: policy,
      aiAllowSudo: !!policyForm.aiAllowSudo,
      aiAllowlist: policy === 'allowlist' ? textToAllowlist(policyForm.aiAllowlistText) : [],
    })
    policyOpen.value = false
    await load()
    ElMessage.success('策略已更新')
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  } finally {
    policySaving.value = false
  }
}

async function save() {
  if (!form.alias?.trim() || !form.host?.trim() || !form.user?.trim()) {
    ElMessage.warning('请填写别名、主机与用户')
    return
  }
  if (form.proxyMode === 'manual' && (!form.proxyHost?.trim() || !form.proxyPort)) {
    ElMessage.warning('请填写代理主机与端口')
    return
  }
  saving.value = true
  try {
    await App.SaveServer(serverPayload())
    dialogOpen.value = false
    await load()
    ElMessage.success('已保存')
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  } finally {
    saving.value = false
  }
}

async function testProxy() {
  if (form.proxyMode !== 'manual') return
  if (!form.proxyHost?.trim() || !form.proxyPort) {
    ElMessage.warning('请填写代理主机与端口')
    return
  }
  proxyTesting.value = true
  try {
    await App.TestMCPProxy(proxyPayload(), 'https://www.baidu.com')
    ElMessage.success('代理连通正常')
  } catch (e) {
    ElMessage.error(friendlyError(e, '测代理失败'))
  } finally {
    proxyTesting.value = false
  }
}

async function testConn() {
  if (!form.alias?.trim()) return
  if (form.password || form.keyFile || form.proxyPassword || !editing.value) {
    await App.SaveServer(serverPayload())
  } else if (editing.value) {
    await App.SaveServer(serverPayload())
  }
  await testRow(form.alias.trim())
  await load()
}

async function testRow(alias) {
  testingAlias.value = alias
  try {
    let res = await App.TestServerConnection(alias)
    // 测连路径自动永久信任未知主机密钥，不再弹确认框
    if (res?.needsTrust) {
      await App.TrustHostKey(res.host, res.port || 22, res.fingerprint, true)
      ElMessage.info('已信任主机密钥，正在重试')
      res = await App.TestServerConnection(alias)
      if (res?.needsTrust) {
        ElMessage.error('信任后仍未通过主机密钥校验')
        return
      }
    }
    if (res?.ok === false) {
      ElMessage.error(friendlyError(res?.error, '测连失败'))
      return
    }
    ElMessage.success(`测连成功${res?.os ? ' · OS=' + res.os : ''}`)
  } catch (e) {
    ElMessage.error(friendlyError(e, '测连失败'))
  } finally {
    testingAlias.value = ''
  }
}

async function remove(alias) {
  try {
    await ElMessageBox.confirm(`删除服务器「${alias}」？`, '确认删除', { type: 'warning' })
  } catch {
    return
  }
  await App.DeleteServer(alias)
  await load()
}

async function openOutbound() {
  outboundOpen.value = true
  outboundLoading.value = true
  try {
    const s = await App.GetMCPSettings()
    outboundDisabled.value = !!s.outboundAllowlistDisabled
    outboundHostsText.value = (s.outboundHosts || []).join('\n')
  } catch (e) {
    ElMessage.error(friendlyError(e))
  } finally {
    outboundLoading.value = false
  }
}

async function saveOutbound() {
  outboundSaving.value = true
  try {
    const cur = await App.GetMCPSettings()
    const hosts = String(outboundHostsText.value || '').split(/\n+/).map((x) => x.trim()).filter(Boolean)
    await App.SaveMCPSettings({
      ...cur,
      outboundAllowlistDisabled: outboundDisabled.value,
      outboundHosts: hosts,
    })
    outboundOpen.value = false
    ElMessage.success('出站白名单已保存')
  } catch (e) {
    ElMessage.error(friendlyError(e))
  } finally {
    outboundSaving.value = false
  }
}

async function openDanger() {
  dangerOpen.value = true
  dangerLoading.value = true
  dangerSingleInput.value = ''
  try {
    builtinDanger.value = (await App.ListMCPBuiltinDangerPatterns()) || []
    customDangerList.value = (await App.ListMCPCustomDangerPatterns()) || []
  } catch (e) {
    ElMessage.error(friendlyError(e))
  } finally {
    dangerLoading.value = false
  }
}

async function validatePattern(pattern) {
  const p = String(pattern || '').trim()
  if (!p) return '正则不能为空'
  try {
    await App.ValidateMCPRegex(p)
    return ''
  } catch (e) {
    return String(e?.message || e || '无效正则')
  }
}

async function addCustomDangerOne() {
  const pat = String(dangerSingleInput.value || '').trim()
  if (!pat) {
    ElMessage.warning('请输入正则')
    return
  }
  if (customDangerList.value.includes(pat)) {
    ElMessage.warning('该规则已存在')
    return
  }
  dangerValidating.value = true
  try {
    const err = await validatePattern(pat)
    if (err) {
      ElMessage.error(friendlyError(err))
      return
    }
    customDangerList.value = [...customDangerList.value, pat]
    dangerSingleInput.value = ''
    ElMessage.success('已加入列表（保存后生效）')
  } finally {
    dangerValidating.value = false
  }
}

function openBatchDanger() {
  batchDangerText.value = ''
  batchDangerOpen.value = true
}

async function addCustomDangerBatch() {
  const lines = String(batchDangerText.value || '')
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
  if (!lines.length) {
    ElMessage.warning('请至少填写一条正则')
    return
  }
  dangerValidating.value = true
  try {
    const results = (await App.ValidateMCPRegexBatch(lines)) || []
    const bad = results.filter((r) => !r.ok)
    if (bad.length) {
      const msg = bad.slice(0, 5).map((r) => `${r.pattern || '(空)'} → ${r.error}`).join('\n')
      ElMessage.error({
        message: `有 ${bad.length} 条正则无效，整批未添加：\n${msg}`,
        duration: 8000,
        showClose: true,
      })
      return
    }
    const next = [...customDangerList.value]
    let added = 0
    for (const p of lines) {
      if (!next.includes(p)) {
        next.push(p)
        added++
      }
    }
    customDangerList.value = next
    batchDangerOpen.value = false
    ElMessage.success(added ? `已加入 ${added} 条（保存后生效）` : '规则均已存在，未新增')
  } catch (e) {
    ElMessage.error(friendlyError(e, '校验失败'))
  } finally {
    dangerValidating.value = false
  }
}

async function editCustomDanger(index) {
  const cur = customDangerList.value[index]
  if (cur == null) return
  try {
    const { value } = await ElMessageBox.prompt('修改自定义危险正则（Go regexp）', '编辑规则', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      inputValue: cur,
      inputPlaceholder: '(?i)\\brm\\s+-rf\\s+/data/',
    })
    const pat = String(value || '').trim()
    if (!pat) return
    const err = await validatePattern(pat)
    if (err) {
      ElMessage.error(friendlyError(err))
      return
    }
    if (customDangerList.value.some((x, i) => i !== index && x === pat)) {
      ElMessage.warning('该规则已存在')
      return
    }
    const next = [...customDangerList.value]
    next[index] = pat
    customDangerList.value = next
  } catch {
    /* cancel */
  }
}

function removeCustomDanger(index) {
  customDangerList.value = customDangerList.value.filter((_, i) => i !== index)
}

async function saveDanger() {
  dangerSaving.value = true
  try {
    // 保存前再校验一遍，防止列表被外部改坏
    const results = (await App.ValidateMCPRegexBatch(customDangerList.value)) || []
    const bad = results.filter((r) => !r.ok)
    if (bad.length) {
      ElMessage.error(`仍有 ${bad.length} 条无效正则，请先修正再保存`)
      return
    }
    await App.SaveMCPCustomDangerPatterns(customDangerList.value)
    dangerOpen.value = false
    ElMessage.success('自定义黑名单已保存')
  } catch (e) {
    ElMessage.error(friendlyError(e))
  } finally {
    dangerSaving.value = false
  }
}

watch(() => props.active, (v) => {
  if (v) {
    load()
    loadPolicyTemplates()
  }
}, { immediate: true })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: transparent; color: var(--app-text); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); }
.tpl-list { display: flex; flex-direction: column; gap: 8px; }
.tpl-card {
  text-align: left;
  border: 1px solid var(--app-border);
  border-radius: 8px;
  padding: 10px 12px;
  background: transparent;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 4px;
  color: var(--app-text);
}
.tpl-card:hover { border-color: color-mix(in oklch, var(--accent) 40%, var(--app-border)); }
.tpl-card strong { font-size: 13px; }
.tpl-card span { font-size: 12px; color: var(--app-text-muted); }
:deep(.col-nowrap .cell) {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.form-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 4px 12px; }
.form-grid :deep(.full-row) { grid-column: 1 / -1; }
.path-pick { display: flex; gap: 8px; width: 100%; align-items: center; }
.path-pick .el-input { flex: 1; min-width: 0; }
.danger-add-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 10px;
  align-items: center;
}
.danger-add-row .el-input { flex: 1; min-width: 200px; }
.mono-cell {
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 12px;
}
@media (max-width: 640px) {
  .form-grid { grid-template-columns: 1fr; }
}
</style>
