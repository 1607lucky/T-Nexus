<template>
  <div v-if="visible" class="vault-unlock-overlay" @keydown.escape.prevent>
    <div class="vu-aura" aria-hidden="true" />

    <div class="vault-unlock-card" :class="{ shake, armed: mode === 'reset' }">
      <header class="vu-head">
        <BrandMark :size="38" :radius="11" />
        <div class="vu-head-text">
          <span class="vu-brand">T-Nexus</span>
          <span class="vu-brand-sub">Credential Vault</span>
        </div>
        <span class="vu-lock" :class="{ armed: mode === 'reset' }">
          <el-icon><Lock /></el-icon>
        </span>
      </header>

      <template v-if="mode === 'unlock'">
        <h2 class="vu-title">解锁凭据库</h2>
        <p class="vu-desc">主密码仅在本机解密，不会上传。解锁后可使用服务器、数据库、S3 与 MCP 全部能力。</p>

        <form class="vu-form" @submit.prevent="submit">
          <label class="vu-label" for="vu-password">主密码</label>
          <el-input
            id="vu-password"
            ref="inputRef"
            v-model="password"
            type="password"
            show-password
            size="large"
            placeholder="输入主密码"
            autocomplete="current-password"
            @keyup.enter="submit"
          >
            <template #prefix>
              <el-icon><Key /></el-icon>
            </template>
          </el-input>

          <p v-if="error" class="vu-err">
            <el-icon><WarningFilled /></el-icon>
            <span>{{ error }}</span>
          </p>

          <button type="submit" class="vu-submit" :disabled="loading || !password">
            <span v-if="loading" class="vu-spinner" aria-hidden="true" />
            <span>{{ loading ? '正在解锁' : '解锁' }}</span>
          </button>
        </form>

        <footer class="vu-foot">
          <button type="button" class="vu-link" @click="forgotOpen = !forgotOpen">
            {{ forgotOpen ? '收起说明' : '忘记主密码？' }}
          </button>
          <div v-if="forgotOpen" class="vu-forgot">
            <p class="vu-hint">
              无恢复机制：将清空全部已保存密码与密钥（服务器 / 数据库 / 对象存储 / 凭据库 / 助手接口等），连接列表与审计保留；之后需重填密文或导入备份。
            </p>
            <button type="button" class="vu-danger-link" @click="toReset">继续重置凭据库</button>
          </div>
        </footer>
      </template>

      <template v-else>
        <h2 class="vu-title">重置凭据库</h2>
        <div class="vu-warn">
          <el-icon><WarningFilled /></el-icon>
          <p>将清空全部密文并关闭主密码，列表与别名保留。不需要旧主密码，且无法撤销。</p>
        </div>

        <form class="vu-form vu-form--danger" @submit.prevent="doReset">
          <label class="vu-label" for="vu-reset">
            输入 <code>RESET</code> 确认
          </label>
          <el-input
            id="vu-reset"
            ref="resetInputRef"
            v-model="resetConfirm"
            size="large"
            placeholder="RESET"
            autocomplete="off"
            @keyup.enter="doReset"
          />
          <p v-if="error" class="vu-err">
            <el-icon><WarningFilled /></el-icon>
            <span>{{ error }}</span>
          </p>

          <div class="vu-actions">
            <button type="button" class="vu-btn" :disabled="resetting" @click="cancelReset">取消</button>
            <button
              type="submit"
              class="vu-btn vu-btn--danger"
              :disabled="resetting || resetConfirm !== 'RESET'"
            >
              <span v-if="resetting" class="vu-spinner" aria-hidden="true" />
              <span>{{ resetting ? '正在重置' : '确认重置' }}</span>
            </button>
          </div>
        </form>
      </template>
    </div>
  </div>
</template>

<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Key, Lock, WarningFilled } from '@element-plus/icons-vue'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { GetVaultStatus, UnlockVault, ResetVaultForgotMasterPassword } from '@/api/app'
import { friendlyError } from '../utils/errorMessage'
import BrandMark from './ui/BrandMark.vue'

const visible = ref(false)
const mode = ref('unlock')
const password = ref('')
const resetConfirm = ref('')
const error = ref('')
const loading = ref(false)
const resetting = ref(false)
const forgotOpen = ref(false)
const shake = ref(false)
const inputRef = ref(null)
const resetInputRef = ref(null)
let offStatus = null
let pollTimer = null
let shakeTimer = null

function triggerShake() {
  shake.value = false
  // 强制重排，让连续的失败也能重新播放抖动
  requestAnimationFrame(() => {
    shake.value = true
    clearTimeout(shakeTimer)
    shakeTimer = setTimeout(() => (shake.value = false), 420)
  })
}

function applyStatus(st) {
  const locked = !!(st && (st.hasMasterPassword || st.mode === 'master') && !st.unlocked)
  visible.value = locked
  if (!locked) {
    password.value = ''
    error.value = ''
    mode.value = 'unlock'
    resetConfirm.value = ''
    forgotOpen.value = false
  }
}

async function refresh() {
  try {
    applyStatus(await GetVaultStatus())
  } catch {
    visible.value = false
  }
}

function toReset() {
  mode.value = 'reset'
  forgotOpen.value = false
}

async function submit() {
  if (loading.value) return
  if (!password.value) {
    error.value = '请输入主密码'
    triggerShake()
    return
  }
  loading.value = true
  error.value = ''
  try {
    await UnlockVault(password.value)
    password.value = ''
    await refresh()
  } catch (e) {
    error.value = friendlyError(e, '解锁失败')
    triggerShake()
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
    triggerShake()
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
    error.value = friendlyError(e, '重置失败')
    triggerShake()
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
  forgotOpen.value = false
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
  clearTimeout(shakeTimer)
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
  padding: 24px;
  background: color-mix(in oklch, var(--bg) 74%, transparent);
  backdrop-filter: blur(18px) saturate(1.1);
  -webkit-backdrop-filter: blur(18px) saturate(1.1);
  animation: vu-fade var(--dur) var(--ease-out) both;
}

/* 品牌氛围光斑 */
.vu-aura {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background:
    radial-gradient(46% 38% at 50% 8%, color-mix(in oklch, var(--accent) 22%, transparent), transparent 72%),
    radial-gradient(52% 46% at 84% 92%, color-mix(in oklch, var(--info) 14%, transparent), transparent 76%);
  opacity: 0.9;
}

.vault-unlock-card {
  position: relative;
  width: min(440px, 92vw);
  padding: 22px 24px 20px;
  border-radius: var(--r-xl);
  background: var(--surface);
  border: 1px solid var(--hairline);
  box-shadow: var(--shadow-lg), var(--inner-highlight);
  color: var(--fg);
  animation: vu-in 0.26s var(--ease-spring) both;
}
/* 顶部一道强调色细光，弱化“普通对话框”感 */
.vault-unlock-card::before {
  content: '';
  position: absolute;
  inset: 0 22% auto;
  height: 1px;
  border-radius: var(--r-full);
  background: linear-gradient(90deg, transparent, color-mix(in oklch, var(--accent) 62%, transparent), transparent);
  pointer-events: none;
}
.vault-unlock-card.shake { animation: vu-shake 0.4s var(--ease-out); }
.vault-unlock-card.armed::before {
  background: linear-gradient(90deg, transparent, color-mix(in oklch, var(--danger) 58%, transparent), transparent);
}

/* ---- 头部品牌 ---- */
.vu-head {
  display: flex;
  align-items: center;
  gap: 11px;
  padding-bottom: 15px;
  margin-bottom: 18px;
  border-bottom: 1px solid var(--hairline);
}
.vu-head-text { display: flex; flex-direction: column; gap: 1px; min-width: 0; }
.vu-brand {
  font-size: 14px;
  font-weight: 660;
  letter-spacing: -0.012em;
  line-height: 1.15;
}
.vu-brand-sub {
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.11em;
  text-transform: uppercase;
  color: var(--muted);
  line-height: 1.15;
}
.vu-lock {
  margin-left: auto;
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  border-radius: var(--r-full);
  background: color-mix(in oklch, var(--accent) 12%, transparent);
  color: var(--accent);
  flex: 0 0 auto;
}
.vu-lock :deep(svg) { width: 14px; height: 14px; }
.vu-lock.armed {
  background: color-mix(in oklch, var(--danger) 14%, transparent);
  color: var(--danger);
}

/* ---- 文案 ---- */
.vu-title {
  margin: 0 0 6px;
  font-size: 19px;
  font-weight: 650;
  letter-spacing: -0.015em;
}
.vu-desc {
  margin: 0 0 18px;
  font-size: 12.5px;
  line-height: 1.55;
  color: var(--muted);
}

/* ---- 表单 ---- */
.vu-form { display: flex; flex-direction: column; }
.vu-label {
  font-size: var(--fs-sm);
  font-weight: 500;
  color: var(--muted);
  margin-bottom: 6px;
}
.vu-label code {
  padding: 1px 5px;
  border-radius: var(--r-xs);
  background: var(--surface-2);
  color: var(--fg-2);
  font-family: var(--font-mono);
  font-size: 11px;
}

/* 重置流程的输入焦点用危险色，与确认按钮保持一致 */
.vu-form--danger :deep(.el-input__wrapper.is-focus),
.vu-form--danger :deep(.el-input__wrapper:focus-within) {
  box-shadow: 0 0 0 1px var(--danger) inset, 0 0 0 3px color-mix(in oklch, var(--danger) 16%, transparent);
}

.vu-submit {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  height: 38px;
  margin-top: 14px;
  border-radius: var(--r-md);
  background: var(--accent);
  color: var(--on-accent);
  font-size: var(--fs-body);
  font-weight: 600;
  box-shadow: 0 4px 12px -10px color-mix(in oklch, var(--accent) 60%, transparent);
  transition: background var(--dur-fast) var(--ease-out), transform var(--dur-fast) var(--ease-out),
    box-shadow var(--dur-fast) var(--ease-out);
}
.vu-submit:hover:not(:disabled) {
  background: var(--accent-strong);
  box-shadow: 0 6px 16px -10px color-mix(in oklch, var(--accent) 72%, transparent);
}
.vu-submit:active:not(:disabled) { transform: translateY(1px); }
/* 未输入密码时用中性底，避免强调色半透明后发浑 */
.vu-submit:disabled {
  background: var(--surface-2);
  color: var(--muted);
  border: 1px solid var(--hairline);
  box-shadow: none;
  cursor: not-allowed;
}

.vu-actions { display: flex; gap: 8px; margin-top: 16px; }
.vu-btn {
  flex: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 36px;
  border-radius: var(--r-md);
  border: 1px solid var(--hairline);
  background: var(--surface-2);
  color: var(--fg-2);
  font-size: var(--fs-body);
  font-weight: 500;
  transition: background var(--dur-fast) var(--ease-out), border-color var(--dur-fast) var(--ease-out), color var(--dur-fast) var(--ease-out);
}
.vu-btn:hover:not(:disabled) { background: var(--surface-3); border-color: var(--border-strong); color: var(--fg); }
.vu-btn:disabled { opacity: 0.45; cursor: not-allowed; }
.vu-btn--danger:disabled {
  background: color-mix(in oklch, var(--danger) 16%, transparent);
  border-color: color-mix(in oklch, var(--danger) 30%, transparent);
  color: var(--danger);
  opacity: 1;
}
.vu-btn--danger {
  background: var(--danger);
  border-color: var(--danger);
  color: oklch(99% 0 0);
  font-weight: 600;
}
.vu-btn--danger:hover:not(:disabled) { background: color-mix(in oklch, var(--danger) 84%, oklch(0% 0 0)); color: oklch(99% 0 0); }

/* ---- 状态提示 ---- */
.vu-err {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 10px 0 0;
  padding: 7px 9px;
  border-radius: var(--r-sm);
  background: color-mix(in oklch, var(--danger) 10%, transparent);
  color: var(--danger);
  font-size: 12px;
  line-height: 1.4;
}
.vu-err :deep(svg) { width: 13px; height: 13px; flex: 0 0 auto; }

.vu-warn {
  display: flex;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 16px;
  border-radius: var(--r-md);
  background: color-mix(in oklch, var(--danger) 9%, transparent);
  border: 1px solid color-mix(in oklch, var(--danger) 26%, transparent);
  color: var(--danger);
}
.vu-warn :deep(svg) { width: 15px; height: 15px; flex: 0 0 auto; margin-top: 1px; }
.vu-warn p { margin: 0; font-size: 12px; line-height: 1.5; }

/* ---- 底部 ---- */
.vu-foot {
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--hairline);
  text-align: center;
}
.vu-link {
  font-size: 12px;
  color: var(--muted);
  transition: color var(--dur-fast) var(--ease-out);
}
.vu-link:hover { color: var(--accent); }
.vu-forgot {
  margin-top: 10px;
  padding: 11px 12px;
  border-radius: var(--r-md);
  background: var(--surface-2);
  text-align: left;
  animation: vu-fade var(--dur-fast) var(--ease-out) both;
}
.vu-hint {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.55;
  color: var(--muted);
}
.vu-danger-link {
  margin-top: 8px;
  font-size: 12px;
  font-weight: 600;
  color: var(--danger);
}
.vu-danger-link:hover { color: color-mix(in oklch, var(--danger) 82%, var(--fg)); }

/* ---- 加载指示 ---- */
.vu-spinner {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  border: 2px solid color-mix(in oklch, currentcolor 32%, transparent);
  border-top-color: currentcolor;
  animation: vu-spin 0.7s linear infinite;
}

@keyframes vu-spin { to { transform: rotate(360deg); } }
@keyframes vu-fade { from { opacity: 0; } to { opacity: 1; } }
@keyframes vu-in {
  from { opacity: 0; transform: translateY(10px) scale(0.985); }
  to { opacity: 1; transform: none; }
}
@keyframes vu-shake {
  0%, 100% { transform: translateX(0); }
  20% { transform: translateX(-6px); }
  40% { transform: translateX(5px); }
  60% { transform: translateX(-3px); }
  80% { transform: translateX(2px); }
}

@media (prefers-reduced-motion: reduce) {
  .vault-unlock-overlay,
  .vault-unlock-card,
  .vu-forgot { animation: none; }
  .vault-unlock-card.shake { animation: none; }
}
</style>
