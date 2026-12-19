<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">凭据库</h2>
          <p class="page-desc">服务凭据由人手动登记；出口脱敏捕获为 MCP 命中规则后被动入库。AI 永不回传明文。</p>
        </div>
        <el-button v-if="activeTab === 'service'" type="primary" size="small" @click="openCreate">+ 登记凭据</el-button>
        <el-button v-else size="small" @click="purgeSensitive">清理过期</el-button>
      </div>
    </header>
    <div class="page-scroll">
      <div v-if="vaultInitError" class="vault-init-alert">
        <span class="vault-init-icon">!</span>
        <span class="vault-init-text">
          凭据库初始化失败：{{ vaultInitError }}。保存/读取凭据会失败，重试前请确认系统钥匙串已解锁。
        </span>
        <el-button size="small" type="warning" plain :loading="retrying" @click="retryInit">重新初始化</el-button>
      </div>
      <el-tabs v-model="activeTab" class="vault-tabs">
        <el-tab-pane label="服务凭据" name="service">
          <div v-if="!items.length" class="app-empty">
            <div class="app-empty-title">还没有登记服务凭据</div>
            <div class="app-empty-desc">敏感值由人录入并加密落盘；流水线和 AI 仅通过 <code>&#123;&#123;vault:id&#125;&#125;</code> 占位符引用。</div>
            <el-button type="primary" size="small" @click="openCreate">+ 新增第一条凭据</el-button>
          </div>
          <section v-else class="app-card">
            <div class="vault-filter-bar">
              <el-input v-model="vaultQuery" size="small" clearable placeholder="搜索标签、ID、类型或备注…" style="width: 240px" />
              <el-select v-model="vaultServer" size="small" clearable placeholder="全部服务器" style="width: 140px">
                <el-option label="仅共用凭据" value="__shared__" />
                <el-option v-for="a in serverAliases" :key="a" :label="a" :value="a" />
              </el-select>
              <span v-if="vaultQuery || vaultServer" class="vault-filter-count">{{ filteredItems.length }} / {{ items.length }}</span>
            </div>
            <el-table :data="filteredItems" size="small" empty-text="没有匹配的凭据">
              <el-table-column label="ID" width="114">
                <template #default="{ row }"><span class="mono">{{ row.id }}</span></template>
              </el-table-column>
              <el-table-column prop="label" label="标签" min-width="120" show-overflow-tooltip />
              <el-table-column prop="kind" label="类型" width="110" />
              <el-table-column prop="serverAlias" label="服务器" width="110">
                <template #default="{ row }">{{ row.serverAlias || '共用' }}</template>
              </el-table-column>
              <el-table-column label="敏感字段" width="120">
                <template #default="{ row }">{{ (row.secretFields || []).join(', ') || '—' }}</template>
              </el-table-column>
              <el-table-column prop="notes" label="备注" min-width="120" show-overflow-tooltip>
                <template #default="{ row }">{{ row.notes || '—' }}</template>
              </el-table-column>
              <el-table-column label="到期日" width="128">
                <template #default="{ row }">
                  <span v-if="!row.expiresAt">—</span>
                  <el-tag v-else size="small" :type="expiryTagType(row.expiresAt)" effect="light">
                    {{ row.expiresAt }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column label="创建" width="160">
                <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
              </el-table-column>
              <el-table-column label="操作" width="184" fixed="right">
                <template #default="{ row }">
                  <span class="row-actions">
                    <el-button link type="primary" @click="copyPlaceholder(row)">复制占位</el-button>
                    <el-button link type="primary" @click="openEdit(row)">修改</el-button>
                    <el-button link type="danger" @click="remove(row.id)">删除</el-button>
                  </span>
                </template>
              </el-table-column>
            </el-table>
          </section>
        </el-tab-pane>

        <el-tab-pane label="出口脱敏捕获" name="capture">
          <section class="app-card">
            <p class="hint">MCP 出口命中脱敏规则时被动入库（加密、同值去重）；标假阳性后同值不再入库。可查看 / 转服务凭据 / 跳转审计。</p>
            <div class="capture-toolbar">
              <el-radio-group v-model="sensitiveFilter" size="small">
                <el-radio-button value="active">激活 {{ sensitiveCounts.active }}</el-radio-button>
                <el-radio-button value="expired">已过期 {{ sensitiveCounts.expired }}</el-radio-button>
                <el-radio-button value="discarded">假阳性 {{ sensitiveCounts.discarded }}</el-radio-button>
                <el-radio-button value="all">全部 {{ sensitiveCounts.all }}</el-radio-button>
              </el-radio-group>
            </div>
            <el-table :data="filteredSensitiveItems" size="small" empty-text="暂无捕获">
              <el-table-column label="ID" width="114">
                <template #default="{ row }"><span class="mono">{{ row.id }}</span></template>
              </el-table-column>
              <el-table-column prop="rule" label="规则" width="140" show-overflow-tooltip />
              <el-table-column prop="kind" label="类型" width="90" />
              <el-table-column prop="server" label="服务器" width="100">
                <template #default="{ row }">{{ row.server || '—' }}</template>
              </el-table-column>
              <el-table-column label="状态" width="90">
                <template #default="{ row }">
                  <el-tag size="small" :type="sensitiveStatusTag(row.status)" effect="plain">
                    {{ sensitiveStatusLabel(row.status) }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column label="捕获" width="150">
                <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
              </el-table-column>
              <el-table-column label="到期" width="150">
                <template #default="{ row }">{{ formatTime(row.expiresAt) }}</template>
              </el-table-column>
              <el-table-column label="操作" width="260" fixed="right">
                <template #default="{ row }">
                  <el-button v-if="row.hasValue" link type="primary" @click="revealSensitive(row.id)">查看</el-button>
                  <el-button v-if="row.hasValue" link @click="openPromote(row)">转凭据</el-button>
                  <el-button
                    link
                    type="primary"
                    :disabled="!row.auditId && !row.id"
                    @click="gotoAudit(row)"
                  >审计</el-button>
                  <el-button
                    v-if="row.status !== 'discarded' && row.status !== 'expired'"
                    link
                    type="danger"
                    @click="discardSensitive(row.id)"
                  >假阳性</el-button>
                </template>
              </el-table-column>
            </el-table>
          </section>
        </el-tab-pane>
      </el-tabs>
    </div>

    <el-dialog
      v-model="dialogOpen"
      :title="form.id ? '修改服务凭据' : '登记服务凭据'"
      width="480px"
      append-to-body
      destroy-on-close
      @closed="resetForm"
    >
      <el-form label-position="top" size="small">
        <el-form-item v-if="form.id" label="ID">
          <el-input :model-value="form.id" disabled />
        </el-form-item>
        <el-form-item label="服务器">
          <el-select
            v-model="form.server"
            clearable
            filterable
            style="width:100%"
            placeholder="不选 = 共用凭据"
          >
            <el-option v-for="a in serverAliases" :key="a" :label="a" :value="a" />
          </el-select>
          <p class="field-hint">可不选服务器，表示各机共用的凭据。</p>
        </el-form-item>
        <el-form-item label="标签" required>
          <el-input v-model="form.label" placeholder="MySQL / stripe_key" />
        </el-form-item>
        <el-form-item label="类型">
          <el-select v-model="form.kind" filterable allow-create style="width:100%">
            <el-option label="credential" value="credential" />
            <el-option label="token" value="token" />
            <el-option label="mysql_conn" value="mysql_conn" />
            <el-option label="redis_conn" value="redis_conn" />
            <el-option label="postgres_conn" value="postgres_conn" />
          </el-select>
        </el-form-item>
        <el-form-item label="字段名">
          <el-input v-model="form.field" placeholder="password / token" />
        </el-form-item>
        <el-form-item :label="form.hasSecret ? '敏感值（已保存）' : '敏感值'" :required="!form.id">
          <el-input
            v-model="form.value"
            type="password"
            show-password
            :placeholder="form.hasSecret ? '已保存' : '不会回显到列表'"
            @focus="onSecretFocus(form, 'value')"
            @blur="onSecretBlur(form, 'value', form.hasSecret)"
          />
        </el-form-item>
        <el-form-item label="到期日">
          <el-date-picker
            v-model="form.expiresAt"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="可选，提前 14 天提醒"
            style="width:100%"
            clearable
          />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.notes" type="textarea" :rows="2" placeholder="用途、轮换说明等" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogOpen = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="promoteOpen"
      title="转为服务凭据"
      width="480px"
      append-to-body
      destroy-on-close
    >
      <el-form label-position="top" size="small">
        <el-form-item label="捕获 ID">
          <el-input :model-value="promoteForm.id" disabled />
        </el-form-item>
        <el-form-item label="服务器">
          <el-select
            v-model="promoteForm.server"
            clearable
            filterable
            style="width:100%"
            placeholder="不选 = 共用凭据"
          >
            <el-option v-for="a in serverAliases" :key="a" :label="a" :value="a" />
          </el-select>
        </el-form-item>
        <el-form-item label="标签" required>
          <el-input v-model="promoteForm.label" />
        </el-form-item>
        <el-form-item label="类型">
          <el-select v-model="promoteForm.kind" filterable allow-create style="width:100%">
            <el-option label="credential" value="credential" />
            <el-option label="token" value="token" />
            <el-option label="mysql_conn" value="mysql_conn" />
            <el-option label="redis_conn" value="redis_conn" />
            <el-option label="postgres_conn" value="postgres_conn" />
          </el-select>
        </el-form-item>
        <el-form-item label="字段名">
          <el-input v-model="promoteForm.field" placeholder="password" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="promoteOpen = false">取消</el-button>
        <el-button type="primary" :loading="promoting" @click="doPromote">确认转换</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { displaySecret, secretForSave, onSecretFocus, onSecretBlur } from '../utils/secretMask'
import * as App from '@/api/app'
import { formatTime } from '../utils/formatTime'
import { filterVaultItems, vaultPlaceholder } from '../utils/resourceFilter'
import {
  countSensitiveByStatus,
  filterSensitiveItems,
  sensitiveStatusLabel,
  sensitiveStatusTag,
} from '../utils/sensitiveCapture'

const props = defineProps({ active: { type: Boolean, default: false } })
const emit = defineEmits(['goto-audit'])

const activeTab = ref('service')
const items = ref([])
const vaultQuery = ref('')
const vaultServer = ref('')
const filteredItems = computed(() =>
  filterVaultItems(items.value, { query: vaultQuery.value, server: vaultServer.value }),
)

async function copyPlaceholder(row) {
  const ph = vaultPlaceholder(row)
  if (!ph) return
  try {
    await navigator.clipboard.writeText(ph)
    ElMessage.success(`已复制 ${ph}`)
  } catch {
    ElMessage.info(ph)
  }
}
const sensitiveItems = ref([])
const sensitiveFilter = ref('active')
const serverAliases = ref([])
const dialogOpen = ref(false)
const promoteOpen = ref(false)
const saving = ref(false)
const promoting = ref(false)
const retrying = ref(false)
// 凭据库初始化失败时把真实原因摆到页面上：否则保存凭据只会得到「已锁定」这类无用提示
const vaultStatus = ref(null)
const vaultInitError = computed(() => String(vaultStatus.value?.initError || ''))

function blankForm() {
  return { id: '', server: '', label: '', kind: 'credential', field: 'password', value: '', notes: '', expiresAt: '', hasSecret: false }
}
const form = reactive(blankForm())
const promoteForm = reactive({ id: '', server: '', label: '', kind: 'credential', field: 'password' })

async function load() {
  items.value = await App.ListVaultItems('') || []
  sensitiveItems.value = await App.ListSensitiveItems() || []
  const servers = await App.ListServers() || []
  serverAliases.value = servers.map((s) => s.alias).filter(Boolean)
  try {
    vaultStatus.value = await App.GetVaultStatus()
  } catch {
    vaultStatus.value = null
  }
}

// 钥匙串临时不可用（刚登录系统/授权弹窗）时，用户可在这里重试，不用重启应用
async function retryInit() {
  retrying.value = true
  try {
    await App.RetryVaultInit()
    await load()
    if (vaultInitError.value) ElMessage.warning('仍未恢复，请检查系统钥匙串权限后重试')
    else ElMessage.success('凭据库已恢复')
  } catch (e) {
    ElMessage.error(friendlyError(e, '重新初始化失败'))
    await load()
  } finally {
    retrying.value = false
  }
}

function expiryTagType(expiresAt) {
  if (!expiresAt) return 'info'
  const ts = Date.parse(`${expiresAt}T23:59:59`)
  if (Number.isNaN(ts)) return 'info'
  const diffDays = Math.ceil((ts - Date.now()) / 86400000)
  if (diffDays <= 0) return 'danger'
  if (diffDays <= 14) return 'warning'
  return 'success'
}

function resetForm() {
  Object.assign(form, blankForm())
}

function openCreate() {
  resetForm()
  dialogOpen.value = true
}

function openEdit(row) {
  const fields = Array.isArray(row?.secretFields) ? row.secretFields : []
  const field = fields[0] || (String(row?.kind || '').toLowerCase().includes('token') ? 'token' : 'password')
  const hasSecret = fields.length > 0
  Object.assign(form, {
    id: row?.id || '',
    server: row?.serverAlias || '',
    label: row?.label || '',
    kind: row?.kind || 'credential',
    field,
    value: displaySecret(hasSecret),
    notes: row?.notes || '',
    expiresAt: row?.expiresAt || '',
    hasSecret,
  })
  dialogOpen.value = true
}

async function save() {
  const editing = !!form.id?.trim()
  if (!form.label?.trim()) {
    ElMessage.warning('请填写标签')
    return
  }
  const value = secretForSave(form.value)
  if (!editing && !value) {
    ElMessage.warning('请填写敏感值')
    return
  }
  saving.value = true
  try {
    const payload = {
      server: form.server?.trim() || '',
      label: form.label.trim(),
      kind: form.kind?.trim() || 'credential',
      field: form.field?.trim() || 'password',
      value,
      notes: form.notes || '',
      expiresAt: form.expiresAt || '',
    }
    if (editing) payload.id = form.id.trim()
    const res = await App.SaveVaultItem(payload)
    ElMessage.success(editing ? `已更新 ${res?.id || ''}` : `已登记 ${res?.id || ''}`)
    dialogOpen.value = false
    await load()
  } catch (e) {
    ElMessage.error(friendlyError(e, editing ? '更新失败' : '登记失败'))
  } finally {
    saving.value = false
  }
}

async function remove(id) {
  try {
    await ElMessageBox.confirm('确认删除该服务凭据？明文不可恢复。', '删除凭据', { type: 'warning' })
    await App.DeleteVaultItem(id)
    await load()
  } catch {
    /* cancel */
  }
}

async function revealSensitive(id) {
  try {
    const plain = await App.RevealSensitiveItem(id)
    await ElMessageBox.alert(plain || '(空)', '敏感明文（请尽快复制，勿贴进 AI 对话）', {
      confirmButtonText: '关闭',
    })
  } catch (e) {
    ElMessage.error(friendlyError(e, '查看失败'))
  }
}

const sensitiveCounts = computed(() => countSensitiveByStatus(sensitiveItems.value))
const filteredSensitiveItems = computed(() =>
  filterSensitiveItems(sensitiveItems.value, sensitiveFilter.value),
)

async function discardSensitive(id) {
  try {
    await ElMessageBox.confirm(
      '确认标为假阳性？将清空明文，且同值之后不再入库（出口仍会脱敏）。',
      '假阳性',
      { type: 'warning' },
    )
  } catch {
    return
  }
  try {
    await App.DiscardSensitiveItem(id)
    ElMessage.success('已标假阳性')
    await load()
  } catch (e) {
    ElMessage.error(friendlyError(e, '操作失败'))
  }
}

function openPromote(row) {
  Object.assign(promoteForm, {
    id: row.id,
    server: row.server || '',
    label: row.label || row.rule || 'captured',
    kind: row.kind || 'credential',
    field: 'password',
  })
  promoteOpen.value = true
}

async function doPromote() {
  if (!promoteForm.label?.trim()) {
    ElMessage.warning('请填写标签')
    return
  }
  promoting.value = true
  try {
    const res = await App.PromoteSensitiveItem({
      id: promoteForm.id,
      server: promoteForm.server || '',
      kind: promoteForm.kind || 'credential',
      label: promoteForm.label.trim(),
      field: promoteForm.field?.trim() || 'password',
    })
    ElMessage.success(`已转为服务凭据 ${res?.id || ''}`)
    promoteOpen.value = false
    activeTab.value = 'service'
    await load()
  } catch (e) {
    ElMessage.error(friendlyError(e, '转换失败'))
  } finally {
    promoting.value = false
  }
}

async function purgeSensitive() {
  try {
    await ElMessageBox.confirm('将删除所有「已过期」捕获记录（明文早已清空，仅清理列表）。确认继续？', '清理过期', { type: 'warning' })
  } catch {
    return
  }
  try {
    const n = await App.PurgeSensitiveItems()
    if (n > 0) ElMessage.success(`已清理过期 ${n} 条`)
    else ElMessage.info('没有可清理的过期项')
    await load()
  } catch (e) {
    ElMessage.error(friendlyError(e, '清理失败'))
  }
}

function gotoAudit(row) {
  const auditId = String(row?.auditId || '').trim()
  const sensitiveId = String(row?.id || '').trim()
  if (!auditId && !sensitiveId) {
    ElMessage.info('暂无关联审计')
    return
  }
  emit('goto-audit', { auditId, sensitiveId })
}

watch(() => props.active, (v) => { if (v) load() }, { immediate: true })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: transparent; color: var(--app-text); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); display: flex; flex-direction: column; min-height: 0; }
.vault-init-alert {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
  margin-bottom: 10px;
  padding: 8px 10px;
  border: 1px solid color-mix(in oklch, var(--warning) 55%, transparent);
  border-radius: var(--r-md);
  background: color-mix(in oklch, var(--warning) 12%, transparent);
  font-size: var(--fs-sm);
}
.vault-init-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  border-radius: 50%;
  background: var(--warning);
  color: oklch(22% 0.02 82);
  font-size: 11px;
  font-weight: 700;
}
.vault-init-text { flex: 1; line-height: 1.5; }
.vault-tabs { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.vault-tabs :deep(.el-tabs__header) { margin: 0 0 12px; }
.vault-tabs :deep(.el-tabs__content) { flex: 1; overflow: auto; }
.vault-tabs :deep(.el-tab-pane) { height: 100%; }
.capture-toolbar { margin-bottom: 10px; }
.vault-filter-bar { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; }
.vault-filter-count { font-size: 12px; color: var(--app-text-muted); }
</style>
