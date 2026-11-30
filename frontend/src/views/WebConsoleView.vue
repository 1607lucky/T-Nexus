<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div class="head-title">
          <h2 class="hub-main-title">远程审核</h2>
          <p class="page-desc">浏览器审批 · 卡点 · 通知</p>
        </div>
        <div class="head-status">
          <span class="status-pill" :class="{ on: status.online }">
            <span class="dot" :class="status.online ? 'on' : 'off'" />
            {{ status.online ? '在线' : '离线' }}
          </span>
          <code v-if="status.url" class="mono head-url" :title="status.url">{{ status.url }}</code>
          <el-button circle size="small" @click="refresh"><el-icon><Refresh /></el-icon></el-button>
        </div>
      </div>
    </header>

    <div class="page-scroll">
      <section class="app-card svc-card">
        <div class="svc-line">
          <el-switch v-model="form.enabled" size="small" active-text="启用" @change="saveSettings" />
          <span class="vdivider" />
          <span class="hint">端口</span>
          <el-input-number
            v-model="form.httpPort"
            :min="1024"
            :max="65535"
            size="small"
            controls-position="right"
            @change="saveSettings"
          />
          <span class="vdivider" />
          <el-switch v-model="form.bindLan" size="small" active-text="局域网" @change="saveSettings" />
          <el-button link size="small" class="adv-toggle" @click="showAdvanced = !showAdvanced">
            {{ showAdvanced ? '收起高级' : '高级' }}
          </el-button>
        </div>

        <div v-if="showAdvanced" class="adv-grid">
          <label class="field">
            <span>监听 IP</span>
            <el-input
              v-model="form.bindHost"
              size="small"
              clearable
              placeholder="留空按局域网开关"
              @change="saveSettings"
            />
          </label>
          <label class="field">
            <span>对外地址</span>
            <el-input
              v-model="form.publicOrigin"
              size="small"
              clearable
              placeholder="https://review.example.com"
              @change="saveSettings"
            />
          </label>
          <label class="field">
            <span>通行密钥主机名</span>
            <el-input
              v-model="form.rpId"
              size="small"
              clearable
              placeholder="通常留空"
              @change="saveSettings"
            />
          </label>
          <div class="field switch-field">
            <span>强制通行密钥</span>
            <el-switch v-model="form.requirePasskey" size="small" @change="saveSettings" />
          </div>
        </div>
      </section>

      <section class="users-block">
        <div class="section-bar">
          <h3 class="section-title">用户</h3>
          <el-button type="primary" size="small" @click="openCreate">新建</el-button>
        </div>

        <div v-if="!users.length" class="app-card empty-hint">暂无用户</div>
        <div v-else class="user-list">
          <div v-for="u in users" :key="u.id" class="app-card user-card">
            <div class="user-top">
              <div class="user-id">
                <strong>{{ u.displayName || u.username }}</strong>
                <span class="tag">{{ u.username }}</span>
                <span v-if="u.isAdmin" class="tag admin">管理员</span>
                <span v-if="!u.enabled" class="tag off">停用</span>
                <span v-if="u.hasWebAuthn" class="tag ok">通行密钥</span>
              </div>
              <div class="user-actions">
                <el-button size="small" @click="openEdit(u)">编辑</el-button>
                <el-button size="small" :disabled="!u.webhookUrl" :loading="testingId === u.id" @click="testHook(u)">测通知</el-button>
                <el-button size="small" plain @click="kickSessions(u)">踢下线</el-button>
                <el-button size="small" type="danger" plain @click="removeUser(u)">删除</el-button>
              </div>
            </div>
            <div class="user-meta">
              <span>{{ u.webhookUrl ? '已配通知' : '未配通知' }}</span>
              <span v-if="u.hasWebhookSecret">· 已签名</span>
              <span>· 审批 {{ u.notifyOnApproval ? '开' : '关' }}</span>
              <span>· 卡点 {{ u.notifyOnGate ? '开' : '关' }}</span>
            </div>
          </div>
        </div>
      </section>
    </div>

    <el-dialog v-model="dlg.visible" :title="dlg.mode === 'create' ? '新建用户' : '编辑用户'" width="440px" destroy-on-close>
      <el-form label-position="top" size="small">
        <el-form-item v-if="dlg.mode === 'create'" label="用户名">
          <el-input v-model="dlg.username" autocomplete="off" />
        </el-form-item>
        <el-form-item label="显示名">
          <el-input v-model="dlg.displayName" />
        </el-form-item>
        <el-form-item :label="dlg.mode === 'create' ? '密码' : '密码（已保存）'">
          <el-input
            v-model="dlg.password"
            type="password"
            show-password
            autocomplete="new-password"
            :placeholder="dlg.mode === 'edit' ? '已保存' : ''"
            @focus="onSecretFocus(dlg, 'password')"
            @blur="onSecretBlur(dlg, 'password', dlg.mode === 'edit')"
          />
        </el-form-item>
        <el-form-item label="通知地址">
          <el-input v-model="dlg.webhookUrl" placeholder="https://…" />
        </el-form-item>
        <el-form-item label="选项">
          <div class="dlg-opts">
            <el-checkbox v-model="dlg.enabled">启用</el-checkbox>
            <el-checkbox v-model="dlg.isAdmin">管理员</el-checkbox>
            <el-checkbox v-model="dlg.notifyOnApproval">审批通知</el-checkbox>
            <el-checkbox v-model="dlg.notifyOnGate">卡点通知</el-checkbox>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dlg.visible = false">取消</el-button>
        <el-button type="primary" :loading="dlg.saving" @click="saveUser">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref, watch } from 'vue'
import { Refresh } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '@/api/app'
import { friendlyError } from '../utils/errorMessage'
import { displaySecret, secretForSave, onSecretFocus, onSecretBlur } from '../utils/secretMask'

const props = defineProps({ active: { type: Boolean, default: false } })

const status = ref({})
const users = ref([])
const showAdvanced = ref(false)
const form = reactive({
  enabled: false,
  httpPort: 18767,
  bindLan: false,
  bindHost: '',
  publicOrigin: '',
  rpId: '',
  requirePasskey: false,
})
const testingId = ref('')
const dlg = reactive({
  visible: false,
  mode: 'create',
  id: '',
  username: '',
  displayName: '',
  password: '',
  webhookUrl: '',
  enabled: true,
  isAdmin: false,
  notifyOnApproval: true,
  notifyOnGate: true,
  saving: false,
})

async function refresh() {
  try {
    const st = (await App.GetWebConsoleSettings()) || {}
    Object.assign(form, {
      enabled: !!st.enabled,
      httpPort: st.httpPort || 18767,
      bindLan: !!st.bindLan,
      bindHost: st.bindHost || '',
      publicOrigin: st.publicOrigin || '',
      rpId: st.rpId || '',
      requirePasskey: !!st.requirePasskey,
    })
    status.value = (await App.GetWebConsoleStatus()) || {}
    users.value = (await App.ListWebUsers()) || []
  } catch (e) {
    ElMessage.error(friendlyError(e, '加载失败'))
  }
}

async function saveSettings() {
  try {
    const saved = await App.UpdateWebConsoleSettings({
      enabled: form.enabled,
      httpPort: form.httpPort,
      bindLan: form.bindLan,
      bindHost: (form.bindHost || '').trim(),
      publicOrigin: form.publicOrigin,
      rpId: form.rpId,
      requirePasskey: form.requirePasskey,
    })
    Object.assign(form, {
      enabled: !!saved.enabled,
      httpPort: saved.httpPort || 18767,
      bindLan: !!saved.bindLan,
      bindHost: saved.bindHost || '',
      publicOrigin: saved.publicOrigin || '',
      rpId: saved.rpId || '',
      requirePasskey: !!saved.requirePasskey,
    })
    status.value = (await App.GetWebConsoleStatus()) || {}
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
    await refresh()
  }
}

function openCreate() {
  Object.assign(dlg, {
    visible: true, mode: 'create', id: '', username: '', displayName: '',
    password: '', webhookUrl: '', enabled: true, isAdmin: false,
    notifyOnApproval: true, notifyOnGate: true, saving: false,
  })
}

function openEdit(u) {
  Object.assign(dlg, {
    visible: true, mode: 'edit', id: u.id, username: u.username,
    displayName: u.displayName || '', password: displaySecret(true), webhookUrl: u.webhookUrl || '',
    enabled: !!u.enabled, isAdmin: !!u.isAdmin,
    notifyOnApproval: !!u.notifyOnApproval, notifyOnGate: !!u.notifyOnGate, saving: false,
  })
}

async function saveUser() {
  dlg.saving = true
  try {
    const password = secretForSave(dlg.password)
    if (dlg.mode === 'create') {
      await App.CreateWebUser(dlg.username, password, dlg.displayName, dlg.isAdmin)
      if (dlg.webhookUrl || !dlg.notifyOnApproval || !dlg.notifyOnGate) {
        const list = await App.ListWebUsers()
        const u = (list || []).find((x) => x.username === dlg.username.trim())
        if (u) {
          await App.UpdateWebUser(
            u.id, dlg.displayName, '', dlg.webhookUrl,
            dlg.enabled, dlg.isAdmin, dlg.notifyOnApproval, dlg.notifyOnGate,
          )
        }
      }
    } else {
      await App.UpdateWebUser(
        dlg.id, dlg.displayName, password, dlg.webhookUrl,
        dlg.enabled, dlg.isAdmin, dlg.notifyOnApproval, dlg.notifyOnGate,
      )
    }
    dlg.visible = false
    ElMessage.success('已保存')
    await refresh()
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存用户失败'))
  } finally {
    dlg.saving = false
  }
}

async function removeUser(u) {
  try {
    await ElMessageBox.confirm(`删除用户「${u.username}」？`, '删除', { type: 'warning' })
    await App.DeleteWebUser(u.id)
    ElMessage.success('已删除')
    await refresh()
  } catch (e) {
    if (e === 'cancel' || e === 'close') return
    ElMessage.error(friendlyError(e, '删除失败'))
  }
}

async function testHook(u) {
  testingId.value = u.id
  try {
    await App.TestWebUserWebhook(u.id)
    ElMessage.success('已发送')
  } catch (e) {
    ElMessage.error(friendlyError(e, '测试失败'))
  } finally {
    testingId.value = ''
  }
}

async function kickSessions(u) {
  try {
    const sessions = (await App.ListWebUserSessions(u.id)) || []
    const n = sessions.length
    await ElMessageBox.confirm(
      n > 0 ? `踢掉「${u.username}」的 ${n} 个会话？` : `「${u.username}」当前无在线会话。`,
      '踢下线',
      { type: 'warning' },
    )
    await App.RevokeWebUserSessions(u.id)
    ElMessage.success(n > 0 ? `已踢下线 ${n} 个` : '已清空')
  } catch (e) {
    if (e === 'cancel' || e === 'close') return
    ElMessage.error(friendlyError(e, '操作失败'))
  }
}

watch(() => props.active, (v) => { if (v) refresh() })
onMounted(() => { if (props.active) refresh() })
</script>

<style scoped>
.head-row { display: flex; justify-content: space-between; gap: 12px; align-items: flex-start; flex-wrap: wrap; }
.head-status { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.status-pill {
  display: inline-flex; align-items: center; gap: 6px;
  padding: 4px 10px; border-radius: 999px; font-size: 12px;
  background: var(--el-fill-color); color: var(--el-text-color-secondary);
}
.status-pill.on { color: var(--el-color-success); }
.dot { width: 7px; height: 7px; border-radius: 50%; background: var(--el-text-color-disabled); }
.dot.on { background: var(--el-color-success); }
.head-url { font-size: 12px; max-width: 280px; overflow: hidden; text-overflow: ellipsis; }
.svc-card { padding: 12px 16px; margin-bottom: 16px; }
.svc-line {
  display: flex; align-items: center; gap: 10px; flex-wrap: wrap;
}
.vdivider {
  width: 1px; height: 16px; background: var(--el-border-color-lighter);
}
.hint { font-size: 12px; color: var(--el-text-color-secondary); }
.adv-toggle { margin-left: auto; }
.adv-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
  margin-top: 14px;
  padding-top: 14px;
  border-top: 1px solid var(--el-border-color-lighter);
}
.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.switch-field {
  flex-direction: row;
  align-items: center;
  justify-content: space-between;
  min-height: 54px;
}
.section-bar {
  display: flex; justify-content: space-between; align-items: center;
  margin-bottom: 10px;
}
.section-title { margin: 0; font-size: 14px; font-weight: 600; }
.user-list { display: flex; flex-direction: column; gap: 8px; }
.user-card { padding: 12px 14px; }
.user-top { display: flex; justify-content: space-between; gap: 10px; flex-wrap: wrap; align-items: center; }
.user-id { display: flex; align-items: center; flex-wrap: wrap; gap: 2px 0; }
.user-actions { display: flex; gap: 6px; flex-wrap: wrap; }
.user-meta {
  margin-top: 6px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.tag {
  display: inline-block; margin-left: 6px; font-size: 11px; padding: 1px 7px;
  border-radius: 999px; background: var(--el-fill-color); color: var(--el-text-color-secondary);
}
.tag.admin { color: var(--el-color-primary); }
.tag.off { color: var(--el-color-danger); }
.tag.ok { color: var(--el-color-success); }
.empty-hint { color: var(--el-text-color-secondary); padding: 16px; }
.dlg-opts { display: flex; flex-wrap: wrap; gap: 8px 16px; }
.mono {
  font-family: var(--mono, ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace);
}
</style>
