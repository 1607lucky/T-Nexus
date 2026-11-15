<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div class="head-title">
          <h2 class="hub-main-title">远程审核</h2>
          <p class="page-desc">多用户 Web 控制台 · 审批与流水线卡点 · 待办通知</p>
        </div>
        <div class="head-status">
          <span class="status-pill" :class="{ on: status.online }">
            <span class="dot" :class="status.online ? 'on' : 'off'" />
            {{ status.online ? '在线' : '离线' }}
          </span>
          <code v-if="status.url" class="mono head-url">{{ status.url }}</code>
          <el-button circle size="small" @click="refresh"><el-icon><Refresh /></el-icon></el-button>
        </div>
      </div>
    </header>

    <div class="page-scroll">
      <section class="settings-block">
        <h3 class="section-title">服务</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">启用远程审核</span>
              <div class="setting-control">
                <el-switch v-model="form.enabled" size="small" @change="saveSettings" />
              </div>
            </div>
            <p class="setting-desc">独立端口提供手机/浏览器审核页；不解密凭据，不直接执行命令。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">端口</span>
              <div class="setting-control">
                <el-input-number
                  v-model="form.httpPort"
                  :min="1024"
                  :max="65535"
                  size="small"
                  controls-position="right"
                  @change="saveSettings"
                />
              </div>
            </div>
            <p class="setting-desc">默认 18767，与 MCP 端口分离。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">允许局域网访问</span>
              <div class="setting-control">
                <el-switch v-model="form.bindLan" size="small" @change="saveSettings" />
              </div>
            </div>
            <p class="setting-desc">开启且未指定监听 IP 时绑定全部网卡；公网请自备反向代理，并填写下方对外地址。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">监听 IP</span>
              <div class="setting-control" style="flex:1;max-width:360px">
                <el-input
                  v-model="form.bindHost"
                  size="small"
                  clearable
                  placeholder="留空按上方开关；可填 192.168.x.x"
                  @change="saveSettings"
                />
              </div>
            </div>
            <p class="setting-desc">可绑定本机某一网卡地址；留空则关=仅本机、开=全部网卡。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">对外访问地址</span>
              <div class="setting-control" style="flex:1;max-width:360px">
                <el-input
                  v-model="form.publicOrigin"
                  size="small"
                  placeholder="https://review.example.com"
                  @change="saveSettings"
                />
              </div>
            </div>
            <p class="setting-desc">用于通知深链与通行密钥；须与浏览器实际访问来源一致。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">通行密钥主机名</span>
              <div class="setting-control" style="flex:1;max-width:360px">
                <el-input
                  v-model="form.rpId"
                  size="small"
                  placeholder="留空则从对外地址解析"
                  @change="saveSettings"
                />
              </div>
            </div>
            <p class="setting-desc">一般留空即可；仅在特殊反代场景需要单独指定。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">强制通行密钥</span>
              <div class="setting-control">
                <el-switch v-model="form.requirePasskey" size="small" @change="saveSettings" />
              </div>
            </div>
            <p class="setting-desc">开启后，已登记通行密钥的账号须用通行密钥登录，不能再用密码。</p>
          </div>
        </div>
      </section>

      <section class="settings-block">
        <div class="section-bar">
          <h3 class="section-title" style="margin:0">审核用户</h3>
          <el-button type="primary" size="small" @click="openCreate">新建用户</el-button>
        </div>
        <div v-if="!users.length" class="app-card empty-hint">尚未创建用户。请先新建至少一个账号再开启远程登录。</div>
        <div v-else class="user-list">
          <div v-for="u in users" :key="u.id" class="app-card user-card">
            <div class="user-top">
              <div>
                <strong>{{ u.displayName || u.username }}</strong>
                <span class="tag">{{ u.username }}</span>
                <span v-if="u.isAdmin" class="tag admin">管理员</span>
                <span v-if="!u.enabled" class="tag off">已停用</span>
                <span v-if="u.hasWebAuthn" class="tag ok">通行密钥</span>
              </div>
              <div class="user-actions">
                <el-button size="small" @click="openEdit(u)">编辑</el-button>
                <el-button size="small" :disabled="!u.webhookUrl" :loading="testingId === u.id" @click="testHook(u)">测试通知</el-button>
                <el-button size="small" plain @click="kickSessions(u)">踢下线</el-button>
                <el-button size="small" type="danger" plain @click="removeUser(u)">删除</el-button>
              </div>
            </div>
            <p class="setting-desc">
              通知地址：{{ u.webhookUrl || '未配置' }}
              · 签名 {{ u.hasWebhookSecret ? '已配置' : '未配置' }}
              · 审批通知 {{ u.notifyOnApproval ? '开' : '关' }}
              · 卡点通知 {{ u.notifyOnGate ? '开' : '关' }}
            </p>
          </div>
        </div>
      </section>
    </div>

    <el-dialog v-model="dlg.visible" :title="dlg.mode === 'create' ? '新建用户' : '编辑用户'" width="480px" destroy-on-close>
      <el-form label-position="top">
        <el-form-item v-if="dlg.mode === 'create'" label="用户名">
          <el-input v-model="dlg.username" autocomplete="off" />
        </el-form-item>
        <el-form-item label="显示名">
          <el-input v-model="dlg.displayName" />
        </el-form-item>
        <el-form-item :label="dlg.mode === 'create' ? '密码' : '新密码（留空不改）'">
          <el-input v-model="dlg.password" type="password" show-password autocomplete="new-password" />
        </el-form-item>
        <el-form-item label="通知地址">
          <el-input v-model="dlg.webhookUrl" placeholder="https://… 待办时 POST JSON" />
        </el-form-item>
        <el-form-item label="选项">
          <div class="dlg-opts">
            <el-checkbox v-model="dlg.enabled">启用</el-checkbox>
            <el-checkbox v-model="dlg.isAdmin">管理员</el-checkbox>
            <el-checkbox v-model="dlg.notifyOnApproval">审批入队通知</el-checkbox>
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

const props = defineProps({ active: { type: Boolean, default: false } })

const status = ref({})
const users = ref([])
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
    ElMessage.success('已保存')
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
    displayName: u.displayName || '', password: '', webhookUrl: u.webhookUrl || '',
    enabled: !!u.enabled, isAdmin: !!u.isAdmin,
    notifyOnApproval: !!u.notifyOnApproval, notifyOnGate: !!u.notifyOnGate, saving: false,
  })
}

async function saveUser() {
  dlg.saving = true
  try {
    if (dlg.mode === 'create') {
      await App.CreateWebUser(dlg.username, dlg.password, dlg.displayName, dlg.isAdmin)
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
        dlg.id, dlg.displayName, dlg.password, dlg.webhookUrl,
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
    await ElMessageBox.confirm(`确定删除用户「${u.username}」？`, '删除用户', { type: 'warning' })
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
    ElMessage.success('已发送测试通知')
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
      n > 0
        ? `确定踢掉「${u.username}」的 ${n} 个在线会话？对方需重新登录。`
        : `「${u.username}」当前没有在线会话，仍可清空残留登记。`,
      '踢下线',
      { type: 'warning' },
    )
    await App.RevokeWebUserSessions(u.id)
    ElMessage.success(n > 0 ? `已踢下线 ${n} 个会话` : '已清空')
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
.section-bar { display: flex; justify-content: space-between; align-items: center; margin-bottom: 10px; }
.user-list { display: flex; flex-direction: column; gap: 10px; }
.user-top { display: flex; justify-content: space-between; gap: 10px; flex-wrap: wrap; align-items: center; }
.user-actions { display: flex; gap: 6px; flex-wrap: wrap; }
.tag {
  display: inline-block; margin-left: 6px; font-size: 11px; padding: 1px 7px;
  border-radius: 999px; background: var(--el-fill-color); color: var(--el-text-color-secondary);
}
.tag.admin { color: var(--el-color-primary); }
.tag.off { color: var(--el-color-danger); }
.tag.ok { color: var(--el-color-success); }
.empty-hint { color: var(--el-text-color-secondary); }
.dlg-opts { display: flex; flex-direction: column; gap: 6px; }
</style>
