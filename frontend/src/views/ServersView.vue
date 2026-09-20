<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">服务器</h2>
          <p class="page-desc">登记别名、凭证与 AI 策略；密码加密落盘，MCP 永不回传明文</p>
        </div>
        <el-button type="primary" size="small" @click="openCreate">+ 新增服务器</el-button>
      </div>
    </header>
    <div class="page-scroll">
      <section class="app-card">
        <el-table :data="servers" size="small" empty-text="暂无服务器" @row-click="openEdit">
          <el-table-column prop="alias" label="别名" width="110" />
          <el-table-column prop="host" label="主机" />
          <el-table-column prop="port" label="端口" width="70" />
          <el-table-column prop="user" label="用户" width="90" />
          <el-table-column prop="os" label="OS" width="90" />
          <el-table-column prop="aiPolicy" label="AI 策略" width="100" />
          <el-table-column label="密码" width="70">
            <template #default="{ row }">{{ row.hasPassword ? '已存' : '—' }}</template>
          </el-table-column>
          <el-table-column label="操作" width="200" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" @click.stop="testRow(row.alias)">测连</el-button>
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
      width="560px"
      append-to-body
      destroy-on-close
      @closed="resetForm"
    >
      <el-form label-position="top" size="small">
        <div class="form-grid">
          <el-form-item label="别名" required>
            <el-input v-model="form.alias" :disabled="editing" placeholder="唯一别名" />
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
          <el-form-item :label="form.hasPassword ? '密码（留空保留）' : '密码'">
            <el-input v-model="form.password" type="password" show-password />
          </el-form-item>
          <el-form-item label="私钥路径">
            <el-input v-model="form.keyFile" placeholder="可选" />
          </el-form-item>
          <el-form-item label="私钥口令">
            <el-input v-model="form.keyPassphrase" type="password" show-password placeholder="可选" />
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
              :rows="4"
              placeholder="每行一条命令前缀或正则；只读命中才 auto，改动仍审批"
            />
          </el-form-item>
          <el-form-item label="sudo">
            <el-switch v-model="form.aiAllowSudo" active-text="允许" inactive-text="禁止" />
          </el-form-item>
        </div>
      </el-form>
      <template #footer>
        <el-button size="small" :disabled="!form.alias" :loading="testing" @click="testConn">测连</el-button>
        <el-button @click="dialogOpen = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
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
  </div>
</template>

<script setup>
import { reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '../../wailsjs/go/app/App'

const props = defineProps({ active: { type: Boolean, default: false } })
const policies = [
  { value: 'disabled', label: 'disabled · 不对 AI 开放' },
  { value: 'readonly', label: 'readonly · 只读 auto，改动拒绝' },
  { value: 'approval', label: 'approval · 非元工具一律审批' },
  { value: 'allowlist', label: 'allowlist · 只读白名单 auto，改动一律审批' },
  { value: 'trusted', label: 'trusted · 只读 auto，改动一律审批' },
]
const servers = ref([])
const testing = ref(false)
const saving = ref(false)
const dialogOpen = ref(false)
const editing = ref(false)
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
  }
}

const form = reactive(blankForm())

async function load() {
  servers.value = await App.ListServers() || []
}

function resetForm() {
  Object.assign(form, blankForm())
  editing.value = false
}

function openCreate() {
  resetForm()
  dialogOpen.value = true
}

function openEdit(row) {
  Object.assign(form, blankForm(), {
    alias: row.alias || '',
    host: row.host || '',
    port: row.port || 22,
    user: row.user || '',
    keyFile: row.keyFile || '',
    aiPolicy: row.aiPolicy || 'disabled',
    aiAllowSudo: !!row.aiAllowSudo,
    aiAllowlistText: allowlistToText(row.aiAllowlist),
    hasPassword: !!row.hasPassword,
    password: '',
    keyPassphrase: '',
  })
  editing.value = true
  dialogOpen.value = true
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
    ElMessage.error(String(e?.message || e || '保存失败'))
  } finally {
    policySaving.value = false
  }
}

async function save() {
  if (!form.alias?.trim() || !form.host?.trim() || !form.user?.trim()) {
    ElMessage.warning('请填写别名、主机与用户')
    return
  }
  saving.value = true
  try {
    const policy = form.aiPolicy || 'disabled'
    await App.SaveServer({
      alias: form.alias.trim(),
      host: form.host.trim(),
      port: form.port || 22,
      user: form.user.trim(),
      password: form.password || '',
      keyFile: form.keyFile || '',
      keyPassphrase: form.keyPassphrase || '',
      aiPolicy: policy,
      aiAllowSudo: !!form.aiAllowSudo,
      aiAllowlist: policy === 'allowlist' ? textToAllowlist(form.aiAllowlistText) : [],
    })
    dialogOpen.value = false
    await load()
    ElMessage.success('已保存')
  } catch (e) {
    ElMessage.error(String(e?.message || e || '保存失败'))
  } finally {
    saving.value = false
  }
}

async function testConn() {
  if (!form.alias?.trim()) return
  if (form.password || form.keyFile || !editing.value) {
    const policy = form.aiPolicy || 'disabled'
    await App.SaveServer({
      alias: form.alias.trim(),
      host: form.host.trim(),
      port: form.port || 22,
      user: form.user.trim(),
      password: form.password || '',
      keyFile: form.keyFile || '',
      keyPassphrase: form.keyPassphrase || '',
      aiPolicy: policy,
      aiAllowSudo: !!form.aiAllowSudo,
      aiAllowlist: policy === 'allowlist' ? textToAllowlist(form.aiAllowlistText) : [],
    })
  }
  await testRow(form.alias.trim())
  await load()
}

async function testRow(alias) {
  testing.value = true
  try {
    const res = await App.TestServerConnection(alias)
    if (res?.needsTrust) {
      try {
        await ElMessageBox.confirm(
          `主机 ${res.host}:${res.port}\n指纹：${res.fingerprint}\n\n是否永久信任该 Host Key？`,
          '未知主机密钥',
          { confirmButtonText: '永久信任并重试', cancelButtonText: '取消', type: 'warning' },
        )
        await App.TrustHostKey(res.host, res.port || 22, res.fingerprint, true)
        const res2 = await App.TestServerConnection(alias)
        if (res2?.ok) {
          ElMessage.success(`测连成功${res2?.os ? ' · OS=' + res2.os : ''}`)
        } else if (res2?.needsTrust) {
          ElMessage.error('信任后仍未通过 Host Key 校验')
        } else {
          ElMessage.success('已信任')
        }
      } catch {
        ElMessage.info('已取消信任')
      }
      return
    }
    if (res?.ok === false) {
      ElMessage.error(res?.error || '测连失败')
      return
    }
    ElMessage.success(`测连成功${res?.os ? ' · OS=' + res.os : ''}`)
  } catch (e) {
    ElMessage.error(String(e?.message || e || '测连失败'))
  } finally {
    testing.value = false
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

watch(() => props.active, (v) => { if (v) load() }, { immediate: true })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: var(--app-bg); color: var(--app-text); }
.page-head { padding: var(--app-space-panel-head); border-bottom: 1px solid var(--app-border); background: var(--app-panel-bg); }
.head-row { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; }
.hub-main-title { margin: 0; font-size: 15px; font-weight: 600; }
.page-desc { margin: 6px 0 0; font-size: 12px; color: var(--app-text-muted); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); }
.app-card { background: var(--app-panel-bg); border: 1px solid var(--app-border); border-radius: var(--app-radius-panel); padding: 14px 16px; box-shadow: var(--app-surface-shadow); }
.form-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 4px 12px; }
.form-grid :deep(.full-row) { grid-column: 1 / -1; }
@media (max-width: 640px) {
  .form-grid { grid-template-columns: 1fr; }
}
</style>
