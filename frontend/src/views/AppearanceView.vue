<template>
  <div class="view-page">
    <header class="page-head">
      <h2 class="hub-main-title">设置</h2>
      <p class="page-desc">外观、安全、窗口与升级</p>
    </header>
    <div class="page-scroll">
      <section class="settings-block">
        <h3 class="section-title">外观</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">外观模式</span>
              <div class="setting-control">
                <el-radio-group v-model="form.mode" size="small" @change="persist">
                  <el-radio-button label="light">浅色</el-radio-button>
                  <el-radio-button label="dark">深色</el-radio-button>
                  <el-radio-button label="system">系统</el-radio-button>
                </el-radio-group>
              </div>
            </div>
            <p class="setting-desc">切换浅色、深色，或跟随操作系统外观。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">强调色</span>
              <div class="setting-control accents">
                <button
                  v-for="a in accents"
                  :key="a.id"
                  type="button"
                  class="accent-swatch"
                  :class="{ active: form.uiAccent === a.id }"
                  :style="{ background: isDark ? a.dark.accent : a.light.accent }"
                  :title="a.label"
                  @click="pickAccent(a.id)"
                />
              </div>
            </div>
            <p class="setting-desc">用于按钮、链接与高亮的主题色，与 FlashShell 预设一致。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">界面字体</span>
              <div class="setting-control">
                <el-select v-model="form.uiFontFamily" size="small" style="width:200px" @change="persist">
                  <el-option v-for="f in fonts" :key="f.id" :label="f.label" :value="f.id" />
                </el-select>
              </div>
            </div>
            <p class="setting-desc">设置页与列表等界面文字的字体族。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">界面字号</span>
              <div class="setting-control">
                <el-input-number v-model="form.uiFontSize" :min="12" :max="20" size="small" controls-position="right" @change="persist" />
              </div>
            </div>
            <p class="setting-desc">界面正文字号，范围 12–20。</p>
          </div>
        </div>
      </section>

      <section class="settings-block">
        <h3 class="section-title">凭据库安全</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">当前状态</span>
              <div class="setting-control vault-actions">
                <el-button v-if="vault.unlocked && vault.mode === 'master'" size="small" @click="lockVault">锁定</el-button>
                <el-button v-if="!vault.unlocked" type="primary" size="small" @click="unlockVault">解锁</el-button>
                <el-button v-if="vault.unlocked && vault.mode === 'basic'" size="small" @click="enableMaster">启用主密码</el-button>
                <el-button v-if="vault.unlocked && vault.mode === 'master'" size="small" type="danger" plain @click="disableMaster">关闭主密码</el-button>
              </div>
            </div>
            <p class="setting-desc">
              {{ vault.unlocked ? '已解锁' : '已锁定' }}
              · {{ vault.mode === 'master' ? '主密码模式' : '基础模式' }}
              · {{ vault.keyringBackend || '—' }}
            </p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">空闲自动锁定</span>
              <div class="setting-control idle-lock">
                <el-input-number
                  v-model="idleMinutes"
                  :min="0"
                  :max="1440"
                  size="small"
                  controls-position="right"
                  :disabled="vault.mode !== 'master'"
                  @change="saveIdleLock"
                />
                <span class="unit">分钟</span>
              </div>
            </div>
            <p class="setting-desc">主密码模式下，空闲达到设定分钟后自动锁定；设为 0 表示关闭。</p>
          </div>
          <div v-if="vault.unlocked && vault.mode === 'master'" class="setting-item">
            <div class="setting-head">
              <span class="setting-label">修改主密码</span>
              <div class="setting-control">
                <el-button size="small" type="primary" plain @click="changeMaster">修改</el-button>
              </div>
            </div>
            <p class="setting-desc">更换主密码后仍使用同一数据密钥（DEK），无需重加密全部凭据。</p>
          </div>
        </div>
      </section>

      <section class="settings-block">
        <h3 class="section-title">MCP 安全</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">出站白名单</span>
              <div class="setting-control">
                <el-button size="small" @click="openOutbound">管理</el-button>
              </div>
            </div>
            <p class="setting-desc">拦截 curl/wget 等访问未列出的外网主机；可临时关闭检查。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">危险黑名单</span>
              <div class="setting-control">
                <el-button size="small" @click="openDanger">管理</el-button>
              </div>
            </div>
            <p class="setting-desc">内置规则只读；可追加自定义正则，命中后永久拦截或强制审批。</p>
          </div>
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">SSH 出站代理</span>
              <div class="setting-control">
                <el-button size="small" @click="openProxy">管理</el-button>
              </div>
            </div>
            <p class="setting-desc">HTTP CONNECT / SOCKS5；SSH 与测连经代理拨号。密码加密落盘。</p>
          </div>
        </div>
      </section>

      <section class="settings-block">
        <h3 class="section-title">窗口</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">点击关闭按钮</span>
              <div class="setting-control">
                <el-radio-group v-model="appSettings.closeAction" size="small" @change="saveAppSettings">
                  <el-radio-button label="minimize">缩小</el-radio-button>
                  <el-radio-button label="quit">退出</el-radio-button>
                </el-radio-group>
              </div>
            </div>
            <p class="setting-desc">默认缩小到程序坞；选择「退出」时，每次关闭都会二次确认。</p>
          </div>
        </div>
      </section>

      <section class="settings-block">
        <h3 class="section-title">应用升级</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">当前版本 {{ appVersion }}</span>
              <div class="setting-control">
                <el-button type="primary" size="small" :loading="updating" @click="installLocalUpdate">
                  选择 DMG 升级
                </el-button>
              </div>
            </div>
            <p class="setting-desc">用本地 DMG 覆盖安装应用程序；配置与凭据目录 ~/.t-nexus 不会被删除。</p>
          </div>
        </div>
      </section>
    </div>

    <el-dialog v-model="outboundOpen" title="出站白名单" width="560px" append-to-body>
      <div v-loading="outboundLoading">
        <el-checkbox v-model="outboundDisabled">关闭出站白名单检查</el-checkbox>
        <p class="field-hint">每行一个 host（不含协议）</p>
        <el-input v-model="outboundHostsText" type="textarea" :rows="10" placeholder="github.com&#10;registry.npmjs.org" />
      </div>
      <template #footer>
        <el-button size="small" @click="outboundOpen = false">取消</el-button>
        <el-button size="small" type="primary" :loading="outboundSaving" @click="saveOutbound">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="dangerOpen" title="危险黑名单" width="720px" append-to-body>
      <div v-loading="dangerLoading">
        <h4 class="mini-title">内置（只读）</h4>
        <el-table :data="builtinDanger" size="small" max-height="220" empty-text="无">
          <el-table-column prop="kind" label="类型" width="80" />
          <el-table-column prop="label" label="说明" width="160" show-overflow-tooltip />
          <el-table-column prop="pattern" label="规则" show-overflow-tooltip />
        </el-table>
        <h4 class="mini-title" style="margin-top:12px">自定义正则</h4>
        <el-input v-model="customDangerText" type="textarea" :rows="6" placeholder="每行一条 Go 正则" />
      </div>
      <template #footer>
        <el-button size="small" @click="dangerOpen = false">取消</el-button>
        <el-button size="small" type="primary" :loading="dangerSaving" @click="saveDanger">保存自定义</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="proxyOpen" title="SSH 出站代理" width="480px" append-to-body>
      <el-form v-loading="proxyLoading" label-position="top" size="small">
        <el-form-item label="模式">
          <el-radio-group v-model="proxyForm.mode">
            <el-radio-button label="none">直连</el-radio-button>
            <el-radio-button label="manual">手动代理</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <template v-if="proxyForm.mode === 'manual'">
          <el-form-item label="类型">
            <el-radio-group v-model="proxyForm.type">
              <el-radio-button label="http">HTTP</el-radio-button>
              <el-radio-button label="socks">SOCKS5</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="主机" required>
            <el-input v-model="proxyForm.host" placeholder="127.0.0.1" />
          </el-form-item>
          <el-form-item label="端口" required>
            <el-input-number v-model="proxyForm.port" :min="1" :max="65535" controls-position="right" style="width:100%" />
          </el-form-item>
          <el-form-item label="用户名">
            <el-input v-model="proxyForm.user" placeholder="可选" />
          </el-form-item>
          <el-form-item :label="proxyForm.hasPassword ? '密码（留空保留）' : '密码'">
            <el-input v-model="proxyForm.password" type="password" show-password placeholder="可选" />
          </el-form-item>
          <el-form-item label="测试 URL">
            <el-input v-model="proxyTestURL" placeholder="https://www.baidu.com" />
          </el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button size="small" :disabled="proxyForm.mode !== 'manual'" :loading="proxyTesting" @click="testProxy">测连通</el-button>
        <el-button size="small" @click="proxyOpen = false">取消</el-button>
        <el-button size="small" type="primary" :loading="proxySaving" @click="saveProxy">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTheme } from '../composables/useTheme'
import { UI_ACCENTS, UI_FONTS } from '../utils/themePresets'
import * as App from '../../wailsjs/go/app/App'

const props = defineProps({ active: { type: Boolean, default: false } })
const { isDark, loadTheme, saveTheme, themeMode, uiAccent, uiFontFamily, uiFontSize } = useTheme()
const accents = UI_ACCENTS
const fonts = UI_FONTS

const form = reactive({
  mode: 'light',
  uiAccent: 'blue',
  uiFontFamily: 'system',
  uiFontSize: 14,
})

const vault = ref({ unlocked: true, mode: 'basic', keyringBackend: '', idleLockMinutes: 0 })
const idleMinutes = ref(0)
const appVersion = ref('v0.0.0')
const updating = ref(false)
const appSettings = reactive({ closeAction: 'minimize' })

const outboundOpen = ref(false)
const outboundLoading = ref(false)
const outboundSaving = ref(false)
const outboundDisabled = ref(false)
const outboundHostsText = ref('')
const dangerOpen = ref(false)
const dangerLoading = ref(false)
const dangerSaving = ref(false)
const builtinDanger = ref([])
const customDangerText = ref('')
const proxyOpen = ref(false)
const proxyLoading = ref(false)
const proxySaving = ref(false)
const proxyTesting = ref(false)
const proxyTestURL = ref('https://www.baidu.com')
const proxyForm = reactive({
  mode: 'none',
  type: 'http',
  host: '',
  port: 7890,
  user: '',
  password: '',
  hasPassword: false,
})

function syncFromComposable() {
  form.mode = themeMode.value
  form.uiAccent = uiAccent.value
  form.uiFontFamily = uiFontFamily.value
  form.uiFontSize = uiFontSize.value
}

async function refreshVault() {
  vault.value = (await App.GetVaultStatus()) || vault.value
  idleMinutes.value = vault.value.idleLockMinutes || 0
}

async function persist() {
  await saveTheme({
    mode: form.mode,
    uiAccent: form.uiAccent,
    uiFontFamily: form.uiFontFamily,
    uiFontSize: form.uiFontSize,
  })
  ElMessage.success('外观已保存')
}

function pickAccent(id) {
  form.uiAccent = id
  persist()
}

async function unlockVault() {
  const { value } = await ElMessageBox.prompt('请输入主密码', '解锁凭据库', {
    inputType: 'password',
    confirmButtonText: '解锁',
  })
  await App.UnlockVault(value || '')
  await refreshVault()
  ElMessage.success('已解锁')
}

async function lockVault() {
  await App.LockVault()
  await refreshVault()
  ElMessage.success('已锁定')
}

async function enableMaster() {
  const { value: p1 } = await ElMessageBox.prompt('设置主密码', '启用主密码', { inputType: 'password' })
  const { value: p2 } = await ElMessageBox.prompt('再次确认主密码', '启用主密码', { inputType: 'password' })
  await App.SetVaultMasterPassword(p1 || '', p2 || '')
  await refreshVault()
  ElMessage.success('已启用主密码')
}

async function disableMaster() {
  const { value } = await ElMessageBox.prompt('请输入主密码以关闭', '关闭主密码', { inputType: 'password' })
  await App.DisableVaultMasterPassword(value || '')
  await refreshVault()
  ElMessage.success('已关闭主密码')
}

async function changeMaster() {
  try {
    const { value: oldPass } = await ElMessageBox.prompt('当前主密码', '修改主密码', { inputType: 'password' })
    const { value: newPass } = await ElMessageBox.prompt('新主密码', '修改主密码', { inputType: 'password' })
    const { value: confirm } = await ElMessageBox.prompt('确认新主密码', '修改主密码', { inputType: 'password' })
    await App.ChangeVaultMasterPassword(oldPass || '', newPass || '', confirm || '')
    await refreshVault()
    ElMessage.success('主密码已修改')
  } catch (e) {
    if (e !== 'cancel') ElMessage.error(String(e?.message || e))
  }
}

async function openOutbound() {
  outboundOpen.value = true
  outboundLoading.value = true
  try {
    const s = await App.GetMCPSettings()
    outboundDisabled.value = !!s.outboundAllowlistDisabled
    outboundHostsText.value = (s.outboundHosts || []).join('\n')
  } catch (e) {
    ElMessage.error(String(e?.message || e))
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
    ElMessage.error(String(e?.message || e))
  } finally {
    outboundSaving.value = false
  }
}

async function openDanger() {
  dangerOpen.value = true
  dangerLoading.value = true
  try {
    builtinDanger.value = (await App.ListMCPBuiltinDangerPatterns()) || []
    const custom = (await App.ListMCPCustomDangerPatterns()) || []
    customDangerText.value = custom.join('\n')
  } catch (e) {
    ElMessage.error(String(e?.message || e))
  } finally {
    dangerLoading.value = false
  }
}

async function saveDanger() {
  dangerSaving.value = true
  try {
    const patterns = String(customDangerText.value || '').split(/\n+/).map((x) => x.trim()).filter(Boolean)
    await App.SaveMCPCustomDangerPatterns(patterns)
    dangerOpen.value = false
    ElMessage.success('自定义黑名单已保存')
  } catch (e) {
    ElMessage.error(String(e?.message || e))
  } finally {
    dangerSaving.value = false
  }
}

async function openProxy() {
  proxyOpen.value = true
  proxyLoading.value = true
  try {
    const s = await App.GetMCPSettings()
    const p = s?.proxy || {}
    Object.assign(proxyForm, {
      mode: p.mode === 'manual' ? 'manual' : 'none',
      type: p.type === 'socks' ? 'socks' : 'http',
      host: p.host || '',
      port: p.port || 7890,
      user: p.user || '',
      password: '',
      hasPassword: !!p.hasPassword,
    })
  } catch (e) {
    ElMessage.error(String(e?.message || e))
  } finally {
    proxyLoading.value = false
  }
}

async function saveProxy() {
  if (proxyForm.mode === 'manual' && (!proxyForm.host?.trim() || !proxyForm.port)) {
    ElMessage.warning('请填写代理主机与端口')
    return
  }
  proxySaving.value = true
  try {
    const cur = await App.GetMCPSettings()
    await App.SaveMCPSettings({
      ...cur,
      proxy: {
        mode: proxyForm.mode,
        type: proxyForm.type,
        host: proxyForm.host.trim(),
        port: Number(proxyForm.port) || 0,
        user: proxyForm.user || '',
        password: proxyForm.password || '',
      },
    })
    proxyOpen.value = false
    ElMessage.success('代理已保存')
  } catch (e) {
    ElMessage.error(String(e?.message || e))
  } finally {
    proxySaving.value = false
  }
}

async function testProxy() {
  proxyTesting.value = true
  try {
    // 先保存再测，确保使用最新配置
    const cur = await App.GetMCPSettings()
    await App.SaveMCPSettings({
      ...cur,
      proxy: {
        mode: proxyForm.mode,
        type: proxyForm.type,
        host: proxyForm.host.trim(),
        port: Number(proxyForm.port) || 0,
        user: proxyForm.user || '',
        password: proxyForm.password || '',
      },
    })
    proxyForm.password = ''
    proxyForm.hasPassword = true
    await App.TestMCPProxy(proxyTestURL.value || 'https://www.baidu.com')
    ElMessage.success('代理连通正常')
  } catch (e) {
    ElMessage.error(String(e?.message || e || '测连通失败'))
  } finally {
    proxyTesting.value = false
  }
}

async function saveIdleLock(v) {
  await App.SetVaultIdleLockMinutes(Number(v) || 0)
  await refreshVault()
  ElMessage.success('空闲锁定已更新')
}

async function refreshVersion() {
  try {
    appVersion.value = (await App.GetAppVersion()) || 'v0.0.0'
  } catch {
    appVersion.value = 'v0.0.0'
  }
}

async function refreshAppSettings() {
  try {
    const s = await App.GetAppSettings()
    appSettings.closeAction = s?.closeAction === 'quit' ? 'quit' : 'minimize'
  } catch {
    appSettings.closeAction = 'minimize'
  }
}

async function saveAppSettings() {
  try {
    await App.SaveAppSettings({
      closeAction: appSettings.closeAction === 'quit' ? 'quit' : 'minimize',
    })
    ElMessage.success('窗口设置已保存')
  } catch (e) {
    ElMessage.error(String(e?.message || e || '保存失败'))
  }
}

async function installLocalUpdate() {
  try {
    await ElMessageBox.confirm(
      '将用所选 DMG 覆盖当前应用程序（通常是 /Applications/T-Nexus.app）。配置与凭据目录 ~/.t-nexus 不会被删除。升级过程中应用会退出并自动重启。',
      '本地升级',
      { type: 'warning', confirmButtonText: '选择 DMG', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  updating.value = true
  try {
    const res = await App.InstallLocalUpdateAndRestart()
    if (!res?.success) {
      if (res?.message && res.message !== '已取消') {
        ElMessage.error(res.message)
      }
      return
    }
    ElMessage.success(res.message || '正在安装并重启…')
  } catch (e) {
    ElMessage.error(String(e?.message || e || '升级失败'))
  } finally {
    updating.value = false
  }
}

watch(() => props.active, async (v) => {
  if (!v) return
  await loadTheme()
  syncFromComposable()
  await refreshVault()
  await refreshVersion()
  await refreshAppSettings()
}, { immediate: true })

onMounted(async () => {
  await loadTheme()
  syncFromComposable()
  await refreshVault()
  await refreshVersion()
  await refreshAppSettings()
})
</script>

<style scoped>
.view-page {
  height: 100%;
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--app-bg);
  color: var(--app-text);
}
.page-head {
  padding: var(--app-space-panel-head);
  border-bottom: 1px solid var(--app-border);
  background: var(--app-panel-bg);
}
.hub-main-title { margin: 0; font-size: 15px; font-weight: 600; }
.page-desc { margin: 6px 0 0; font-size: 12px; color: var(--app-text-muted); }
.page-scroll {
  flex: 1;
  overflow: auto;
  padding: var(--app-space-panel-body);
  display: flex;
  flex-direction: column;
  gap: 22px;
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
.app-card {
  background: var(--app-panel-bg);
  border: 1px solid var(--app-border);
  border-radius: var(--app-radius-panel);
  padding: 4px 18px 8px;
  box-shadow: var(--app-surface-shadow);
  width: 100%;
}
.setting-item {
  padding: 14px 0;
  border-bottom: 1px solid var(--app-border);
}
.setting-item:last-child { border-bottom: none; }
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
.accents {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  max-width: 280px;
  justify-content: flex-end;
}
.accent-swatch {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  border: 2px solid transparent;
  cursor: pointer;
  padding: 0;
}
.accent-swatch.active {
  outline: 2px solid var(--app-accent-color);
  outline-offset: 1px;
}
.vault-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  justify-content: flex-end;
}
.idle-lock { gap: 8px; }
.unit { font-size: 12px; color: var(--app-text-muted); }
.field-hint { margin: 8px 0; font-size: 12px; color: var(--app-text-muted); }
.mini-title { margin: 0 0 8px; font-size: 13px; font-weight: 600; }
</style>
