<template>
  <div class="view-page">
    <header class="page-head">
      <h2 class="hub-main-title">设置</h2>
      <p class="page-desc">外观、凭据库、窗口与升级</p>
    </header>
    <div class="page-scroll">
      <section class="settings-block">
        <h3 class="section-title">外观</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">外观模式</span>
              <div class="setting-control">
                <el-select v-model="form.mode" size="small" style="width:200px" @change="persist">
                  <el-option label="浅色" value="light" />
                  <el-option label="深色" value="dark" />
                  <el-option label="跟随系统" value="system" />
                </el-select>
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
        <h3 class="section-title">窗口</h3>
        <div class="app-card">
          <div class="setting-item">
            <div class="setting-head">
              <span class="setting-label">点击关闭按钮</span>
              <div class="setting-control">
                <el-select v-model="appSettings.closeAction" size="small" style="width:200px" @change="saveAppSettings">
                  <el-option label="最小化窗口" value="minimize" />
                  <el-option label="退出应用" value="quit" />
                </el-select>
              </div>
            </div>
            <p class="setting-desc">仅影响窗口关闭按钮（macOS 红绿灯红色按钮）。菜单「退出」、快捷键与程序坞右键退出始终退出应用（会二次确认）。</p>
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
</style>
