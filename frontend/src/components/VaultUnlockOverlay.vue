<template>
  <div v-if="visible" class="vault-unlock-overlay" @keydown.escape.prevent>
    <div class="vault-unlock-card">
      <template v-if="mode === 'unlock'">
        <h2>解锁凭据库</h2>
        <p class="desc">
          已启用主密码。解锁后才能使用服务器、数据库、凭据库与 MCP 等全部功能。
        </p>
        <el-form @submit.prevent="submit">
          <el-input
            ref="inputRef"
            v-model="password"
            type="password"
            show-password
            placeholder="主密码"
            size="large"
            @keyup.enter="submit"
          />
          <p v-if="error" class="err">{{ error }}</p>
          <el-button
            type="primary"
            size="large"
            class="unlock-btn"
            :loading="loading"
            @click="submit"
          >
            解锁
          </el-button>
        </el-form>
        <div class="forgot">
          <el-button text type="danger" @click="mode = 'reset'">
            忘记主密码？重置凭据库
          </el-button>
          <p class="hint">
            无恢复机制：将删除全部服务器/数据库密码与凭据库密文，列表保留；之后需重新填写凭据。
          </p>
        </div>
      </template>

      <template v-else>
        <h2>重置凭据库</h2>
        <p class="desc warn">
          将永久删除全部已保存的服务器密码、数据库密码与凭据库密文（列表/审计保留）。
          此操作不需要旧主密码，且无法撤销。
        </p>
        <el-input
          ref="resetInputRef"
          v-model="resetConfirm"
          placeholder="请输入大写 RESET 确认"
          size="large"
          @keyup.enter="doReset"
        />
        <p v-if="error" class="err">{{ error }}</p>
        <div class="reset-actions">
          <el-button size="large" :disabled="resetting" @click="cancelReset">取消</el-button>
          <el-button
            type="danger"
            size="large"
            :loading="resetting"
            :disabled="resetConfirm !== 'RESET'"
            @click="doReset"
          >
            确认重置
          </el-button>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { GetVaultStatus, UnlockVault, ResetVaultForgotMasterPassword } from '../../wailsjs/go/app/App'

const visible = ref(false)
const mode = ref('unlock')
const password = ref('')
const resetConfirm = ref('')
const error = ref('')
const loading = ref(false)
const resetting = ref(false)
const inputRef = ref(null)
const resetInputRef = ref(null)
let offStatus = null
let pollTimer = null

function applyStatus(st) {
  const locked = !!(st && (st.hasMasterPassword || st.mode === 'master') && !st.unlocked)
  visible.value = locked
  if (!locked) {
    password.value = ''
    error.value = ''
    mode.value = 'unlock'
    resetConfirm.value = ''
  }
}

async function refresh() {
  try {
    applyStatus(await GetVaultStatus())
  } catch {
    visible.value = false
  }
}

async function submit() {
  loading.value = true
  error.value = ''
  try {
    await UnlockVault(password.value || '')
    password.value = ''
    await refresh()
  } catch (e) {
    error.value = String(e?.message || e || '解锁失败')
  } finally {
    loading.value = false
  }
}

function cancelReset() {
  mode.value = 'unlock'
  resetConfirm.value = ''
  error.value = ''
}

async function doReset() {
  if (resetConfirm.value !== 'RESET') {
    error.value = '请输入大写 RESET'
    return
  }
  resetting.value = true
  error.value = ''
  try {
    await ResetVaultForgotMasterPassword()
    password.value = ''
    resetConfirm.value = ''
    mode.value = 'unlock'
    await refresh()
  } catch (e) {
    error.value = String(e?.message || e || '重置失败')
  } finally {
    resetting.value = false
  }
}

watch(visible, async (v) => {
  if (!v) return
  password.value = ''
  mode.value = 'unlock'
  resetConfirm.value = ''
  error.value = ''
  await nextTick()
  inputRef.value?.focus?.()
})

watch(mode, async (m) => {
  if (m !== 'reset') return
  error.value = ''
  resetConfirm.value = ''
  await nextTick()
  resetInputRef.value?.focus?.()
})

onMounted(() => {
  refresh()
  offStatus = EventsOn('vault:status', applyStatus)
  pollTimer = setInterval(refresh, 4000)
})

onBeforeUnmount(() => {
  offStatus?.()
  if (pollTimer) clearInterval(pollTimer)
})
</script>

<style scoped>
/* 低于 Element Plus 弹层（~2000），避免挡住系统 MessageBox */
.vault-unlock-overlay {
  position: fixed;
  inset: 0;
  z-index: 1800;
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, var(--app-bg, #0b1220) 78%, transparent);
  backdrop-filter: blur(10px);
}
.vault-unlock-card {
  width: min(400px, 92vw);
  padding: 28px 28px 22px;
  border-radius: 14px;
  background: var(--app-panel-bg, var(--app-card-bg, #1a1f2e));
  border: 1px solid var(--app-border, #2a3348);
  color: var(--app-text, #e8ecf4);
  box-shadow: 0 20px 50px rgba(0, 0, 0, 0.35);
}
h2 {
  margin: 0 0 8px;
  font-size: 20px;
  font-weight: 650;
}
.desc {
  margin: 0 0 18px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--app-text-muted, #9aa3b5);
}
.desc.warn {
  color: var(--el-color-danger);
}
.unlock-btn {
  width: 100%;
  margin-top: 14px;
}
.err {
  margin: 10px 0 0;
  color: var(--el-color-danger);
  font-size: 12px;
}
.forgot {
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--app-border, #2a3348);
  text-align: center;
}
.hint {
  margin: 8px 0 0;
  font-size: 11px;
  color: var(--app-text-muted, #9aa3b5);
  line-height: 1.45;
  text-align: left;
}
.reset-actions {
  display: flex;
  gap: 10px;
  margin-top: 14px;
}
.reset-actions .el-button {
  flex: 1;
}
</style>
