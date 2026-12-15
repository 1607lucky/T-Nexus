<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">数据库</h2>
          <p class="page-desc">别名 + 连接加密落盘 · AI 只认库别名</p>
        </div>
        <div class="head-actions">
          <el-button size="small" :disabled="!selectedAliases.length" @click="tplOpen = true">策略模板 ({{ selectedAliases.length }})</el-button>
          <el-button type="primary" size="small" @click="openCreate">+ 新增数据库</el-button>
        </div>
      </div>
    </header>
    <div class="page-scroll">
      <section class="app-card">
        <el-table
          :data="items"
          size="small"
          empty-text="暂无数据库"
          row-key="alias"
          @row-click="openEdit"
          @selection-change="onSelDBs"
        >
          <el-table-column type="selection" width="40" />
          <el-table-column prop="alias" label="别名" width="110" />
          <el-table-column prop="engine" label="引擎" width="90" />
          <el-table-column prop="host" label="主机" />
          <el-table-column prop="port" label="端口" width="70" />
          <el-table-column prop="user" label="用户" width="90" />
          <el-table-column prop="database" label="库" width="100" />
          <el-table-column label="AI 策略" width="90">
            <template #default="{ row }">{{ policyShort(row.aiPolicy) }}</template>
          </el-table-column>
          <el-table-column label="AI 权限" min-width="140">
            <template #default="{ row }">{{ permsLabel(row.aiPermissions) }}</template>
          </el-table-column>
          <el-table-column label="密码" width="60">
            <template #default="{ row }">{{ row.hasPassword ? '已存' : '—' }}</template>
          </el-table-column>
          <el-table-column label="操作" width="180" fixed="right">
            <template #default="{ row }">
              <el-button
                link
                type="primary"
                :loading="testingAlias === row.alias"
                @click.stop="testRow(row.alias)"
              >测连</el-button>
              <el-button link type="primary" @click.stop="openPerms(row)">权限</el-button>
              <el-button link type="danger" @click.stop="remove(row.alias)">删除</el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>
    </div>

    <el-dialog
      v-model="dialogOpen"
      :title="editing ? '编辑数据库' : '新增数据库'"
      width="600px"
      append-to-body
      destroy-on-close
      @closed="resetForm"
    >
      <el-form label-position="top" size="small">
        <div class="form-grid">
          <el-form-item label="别名" required>
            <el-input v-model="form.alias" placeholder="唯一别名，可修改" />
          </el-form-item>
          <el-form-item label="引擎" required>
            <el-select v-model="form.engine" style="width:100%">
              <el-option label="MySQL" value="mysql" />
              <el-option label="PostgreSQL" value="postgres" />
              <el-option label="Redis" value="redis" />
              <el-option label="SQLite" value="sqlite" />
            </el-select>
          </el-form-item>
          <el-form-item :label="form.engine === 'sqlite' ? '主机（可空）' : '主机'" :required="form.engine !== 'sqlite'">
            <el-input v-model="form.host" :placeholder="hostPlaceholder" />
          </el-form-item>
          <el-form-item v-if="form.engine !== 'sqlite'" label="端口">
            <el-input-number v-model="form.port" :min="1" :max="65535" controls-position="right" style="width:100%" />
          </el-form-item>
          <el-form-item v-if="form.engine !== 'sqlite'" :label="form.engine === 'redis' ? '用户（可空）' : '用户'" :required="form.engine !== 'redis'">
            <el-input v-model="form.user" />
          </el-form-item>
          <el-form-item v-if="form.engine !== 'sqlite'" :label="passwordLabel">
            <el-input
              v-model="form.password"
              type="password"
              show-password
              :placeholder="form.hasPassword ? '已保存' : (form.engine === 'redis' ? '可空' : '')"
              @focus="onSecretFocus(form, 'password')"
              @blur="onSecretBlur(form, 'password', form.hasPassword)"
            />
          </el-form-item>
          <el-form-item :label="dbLabel" :required="form.engine === 'sqlite'">
            <el-input v-model="form.database" :placeholder="dbPlaceholder" />
          </el-form-item>
          <el-form-item v-if="form.engine === 'postgres'" label="SSL">
            <el-select v-model="form.sslMode" style="width:100%">
              <el-option label="disable" value="disable" />
              <el-option label="require" value="require" />
              <el-option label="prefer" value="prefer" />
            </el-select>
          </el-form-item>
        </div>

        <el-form-item label="AI 策略" class="full-row">
          <el-select v-model="form.aiPolicy" style="width:100%">
            <el-option
              v-for="p in policyOptions"
              :key="p.value"
              :label="p.label"
              :value="p.value"
            />
          </el-select>
          <p class="form-hint">{{ policyHint }}</p>
        </el-form-item>
        <el-form-item v-if="form.aiPolicy === 'allowlist'" label="AI 白名单" class="full-row">
          <el-input
            v-model="form.aiAllowlistText"
            type="textarea"
            :rows="3"
            placeholder="每行一条命令前缀或正则；未命中升级审批"
          />
        </el-form-item>
      </el-form>
      <template #footer>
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

    <el-dialog
      v-model="permOpen"
      :title="`AI 权限 · ${permForm.alias || ''}`"
      width="520px"
      append-to-body
      destroy-on-close
    >
      <p class="form-hint" style="margin-top:0">策略与权限独立：未勾选的语句类型 MCP 一律 [denied]。</p>
      <template v-if="permForm.engine === 'redis'">
        <div class="perm-block">
          <el-checkbox
            :model-value="redisAllChecked"
            :indeterminate="redisIndeterminate"
            @change="toggleRedisAll"
          >Redis 全部</el-checkbox>
          <el-checkbox-group v-model="permForm.aiPermissions" class="perm-group">
            <el-checkbox v-for="p in redisPermOptions" :key="p.value" :label="p.value">{{ p.label }}</el-checkbox>
          </el-checkbox-group>
        </div>
        <p class="form-hint">Redis 专用权限，与 SQL 的 SELECT/UPDATE 无关。</p>
      </template>
      <template v-else>
        <div class="perm-block">
          <el-checkbox
            :model-value="dmlAllChecked"
            :indeterminate="dmlIndeterminate"
            @change="toggleDmlAll"
          >DML 全部</el-checkbox>
          <el-checkbox-group v-model="permForm.aiPermissions" class="perm-group">
            <el-checkbox v-for="p in dmlPermOptions" :key="p.value" :label="p.value">{{ p.label }}</el-checkbox>
          </el-checkbox-group>
        </div>
        <div class="perm-block">
          <el-checkbox
            :model-value="ddlAllChecked"
            :indeterminate="ddlIndeterminate"
            @change="toggleDdlAll"
          >DDL 全部</el-checkbox>
          <el-checkbox-group v-model="permForm.aiPermissions" class="perm-group">
            <el-checkbox v-for="p in ddlPermOptions" :key="p.value" :label="p.value">{{ p.label }}</el-checkbox>
          </el-checkbox-group>
        </div>
        <p class="form-hint">摸库需勾选 SELECT。</p>
      </template>
      <template #footer>
        <el-button @click="permOpen = false">取消</el-button>
        <el-button type="primary" :loading="permSaving" @click="savePerms">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="tplOpen" title="套用策略模板" width="520px" append-to-body destroy-on-close>
      <p class="form-hint">将选中的 {{ selectedAliases.length }} 个数据库统一设为下列预设之一。</p>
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
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { EventsOn } from '../../wailsjs/runtime/runtime'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { displaySecret, secretForSave, onSecretFocus, onSecretBlur } from '../utils/secretMask'
import { useSelection } from '../composables/useSelection'
import { usePolicyTemplate } from '../composables/usePolicyTemplate'
import { useCrudDialog } from '../composables/useCrudDialog'
import * as App from '@/api/app'

const props = defineProps({ active: { type: Boolean, default: false } })

const policyOptions = [
  { value: 'disabled', label: 'disabled · 禁止任何数据库 MCP', hint: '策略关闭：AI 不可操作该库' },
  { value: 'readonly', label: 'readonly · 只读工具自动放行，改动拒绝', hint: '策略层拒绝改动型工具；仍受操作列「权限」勾选约束' },
  { value: 'approval', label: 'approval · 读写均需审批', hint: '非元工具一律进审批；仍受操作列「权限」勾选约束' },
  { value: 'allowlist', label: 'allowlist · 只读白名单 auto，改动一律审批', hint: '只读命中白名单才 auto；INSERT/UPDATE/DELETE 等改动型一律审批' },
  { value: 'trusted', label: 'trusted · 只读 auto，改动一律审批', hint: '只读自动放行；改动型仍须人工审批；仍拦致命语句' },
]

const dmlPermOptions = [
  { value: 'select', label: 'SELECT' },
  { value: 'insert', label: 'INSERT' },
  { value: 'update', label: 'UPDATE' },
  { value: 'delete', label: 'DELETE' },
  { value: 'replace', label: 'REPLACE' },
]
const ddlPermOptions = [
  { value: 'create', label: 'CREATE' },
  { value: 'alter', label: 'ALTER' },
  { value: 'drop', label: 'DROP' },
  { value: 'truncate', label: 'TRUNCATE' },
  { value: 'rename', label: 'RENAME' },
  { value: 'index', label: 'INDEX' },
  { value: 'grant', label: 'GRANT/REVOKE' },
  { value: 'admin', label: 'ADMIN（CALL/SET/事务）' },
]
const redisPermOptions = [
  { value: 'redis_read', label: '读（GET/SCAN/INFO…）' },
  { value: 'redis_write', label: '写（SET/HSET/LPUSH…）' },
  { value: 'redis_delete', label: '删（DEL/UNLINK/EXPIRE…）' },
  { value: 'redis_admin', label: '管理（CONFIG/FLUSH…，多数仍被黑名单拦截）' },
]
const dmlValues = dmlPermOptions.map((p) => p.value)
const ddlValues = ddlPermOptions.map((p) => p.value)
const redisValues = redisPermOptions.map((p) => p.value)
const sqlAllValues = [...dmlValues, ...ddlValues]

const items = ref([])
const testingAlias = ref('')
const saving = ref(false)
const permOpen = ref(false)
const permSaving = ref(false)
const permRow = ref(null)
const { selected: selectedAliases, onSelectionChange } = useSelection()
const { tplOpen, tplApplying, policyTemplates, loadPolicyTemplates, applyTemplate } = usePolicyTemplate({
  selected: selectedAliases,
  listTemplates: App.ListPolicyTemplates,
  apply: App.ApplyDatabasePolicyTemplate,
  unit: '个数据库',
  reload: load,
})

function onSelDBs(rows) {
  onSelectionChange(rows)
}

function blankForm() {
  return {
    alias: '',
    engine: 'mysql',
    host: '',
    port: 3306,
    user: '',
    password: '',
    database: '',
    sslMode: 'disable',
    aiPolicy: 'approval',
    aiAllowlistText: '',
    hasPassword: false,
  }
}

const { dialogOpen, editing, originalAlias, form, resetForm, openCreate, openEdit } = useCrudDialog({
  blankForm,
  fromRow: (row) => ({
    alias: row.alias || '',
    engine: row.engine || 'mysql',
    host: row.host || '',
    port: row.port || defaultPort(row.engine),
    user: row.user || '',
    database: row.database || '',
    sslMode: row.sslMode || 'disable',
    aiPolicy: row.aiPolicy || 'approval',
    aiAllowlistText: allowlistToText(row.aiAllowlist),
    hasPassword: !!row.hasPassword,
    password: displaySecret(!!row.hasPassword),
  }),
})
const permForm = reactive({
  alias: '',
  engine: 'mysql',
  aiPermissions: [],
})

const hostPlaceholder = computed(() => {
  if (form.engine === 'sqlite') return '可空（路径填在下方）'
  return 'IP 或域名'
})
const dbPlaceholder = computed(() => {
  if (form.engine === 'sqlite') return 'SQLite 文件路径 *'
  if (form.engine === 'redis') return '库号（默认 0）'
  return '默认库/schema'
})
const dbLabel = computed(() => {
  if (form.engine === 'sqlite') return '文件路径'
  if (form.engine === 'redis') return '库号'
  return '数据库'
})
const passwordLabel = computed(() => {
  if (form.hasPassword) return '密码（已保存）'
  return form.engine === 'redis' ? '密码（可空）' : '密码'
})
const policyHint = computed(() => {
  const hit = policyOptions.find((p) => p.value === form.aiPolicy)
  return hit?.hint || ''
})

function groupState(all) {
  const set = new Set(permForm.aiPermissions || [])
  const n = all.filter((v) => set.has(v)).length
  return { all: n === all.length && all.length > 0, some: n > 0 && n < all.length }
}
const dmlAllChecked = computed(() => groupState(dmlValues).all)
const dmlIndeterminate = computed(() => groupState(dmlValues).some)
const ddlAllChecked = computed(() => groupState(ddlValues).all)
const ddlIndeterminate = computed(() => groupState(ddlValues).some)
const redisAllChecked = computed(() => groupState(redisValues).all)
const redisIndeterminate = computed(() => groupState(redisValues).some)

function setGroup(all, checked) {
  const set = new Set(permForm.aiPermissions || [])
  if (checked) all.forEach((v) => set.add(v))
  else all.forEach((v) => set.delete(v))
  permForm.aiPermissions = [...set]
}
function toggleDmlAll(v) { setGroup(dmlValues, !!v) }
function toggleDdlAll(v) { setGroup(ddlValues, !!v) }
function toggleRedisAll(v) { setGroup(redisValues, !!v) }

function policyShort(v) {
  const map = { disabled: '禁止', readonly: '只读', approval: '审批', allowlist: '白名单', trusted: '信任' }
  return map[v] || v || '禁止'
}

function permsLabel(list) {
  if (!Array.isArray(list) || !list.length) return '无'
  if (list.includes('ddl') && !list.some((x) => ddlValues.includes(x))) {
    return [...list.filter((x) => x !== 'ddl'), 'DDL…'].join(', ')
  }
  return list.join(', ')
}

function allowlistToText(list) {
  return Array.isArray(list) ? list.filter(Boolean).join('\n') : ''
}

function textToAllowlist(text) {
  return String(text || '')
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
}

function expandLegacyPerms(list) {
  const out = []
  const seen = new Set()
  for (const raw of list || []) {
    const p = String(raw).toLowerCase()
    if (p === 'ddl') {
      ddlValues.forEach((v) => {
        if (!seen.has(v)) { seen.add(v); out.push(v) }
      })
      continue
    }
    if (!seen.has(p)) { seen.add(p); out.push(p) }
  }
  return out
}

function normalizePerms(list, readOnly, engine) {
  if (Array.isArray(list) && list.length) {
    return expandLegacyPerms(list)
  }
  if (readOnly) {
    return engine === 'redis' ? ['redis_read'] : ['select']
  }
  return []
}

watch(() => form.engine, (e) => {
  if (e === 'postgres') form.port = 5432
  else if (e === 'redis') form.port = 6379
  else if (e === 'sqlite') form.port = 0
  else form.port = 3306
})

async function load() {
  items.value = await App.ListDatabases() || []
}

function openPerms(row) {
  permRow.value = row
  permForm.alias = row.alias || ''
  permForm.engine = row.engine || 'mysql'
  permForm.aiPermissions = normalizePerms(row.aiPermissions, row.readOnly, row.engine || 'mysql')
  permOpen.value = true
}

function defaultPort(engine) {
  if (engine === 'postgres') return 5432
  if (engine === 'redis') return 6379
  if (engine === 'sqlite') return 0
  return 3306
}

function existingPerms(alias) {
  const row = items.value.find((x) => x.alias === alias)
  if (!row) return []
  return normalizePerms(row.aiPermissions, row.readOnly, row.engine || 'mysql')
}

function payload() {
  const policy = form.aiPolicy || 'approval'
  const alias = form.alias.trim()
  const lookupAlias = editing.value ? (originalAlias.value || alias) : alias
  const allowed = form.engine === 'redis' ? new Set(redisValues) : new Set(sqlAllValues)
  // 新增/编辑表单不再改权限：编辑时保留原权限（按当前引擎过滤），新增默认空
  const perms = (editing.value ? existingPerms(lookupAlias) : []).filter((p) => allowed.has(p))
  return {
    alias,
    previousAlias: editing.value ? originalAlias.value : '',
    engine: form.engine,
    host: form.host.trim(),
    port: form.port || defaultPort(form.engine),
    user: form.user.trim(),
    password: secretForSave(form.password),
    database: form.database?.trim() || '',
    sslMode: form.sslMode || 'disable',
    aiPolicy: policy,
    aiAllowlist: policy === 'allowlist' ? textToAllowlist(form.aiAllowlistText) : [],
    aiPermissions: perms,
  }
}

async function save() {
  if (!form.alias?.trim()) {
    ElMessage.warning('请填写别名')
    return
  }
  if (form.engine === 'sqlite') {
    if (!form.database?.trim() && !form.host?.trim()) {
      ElMessage.warning('SQLite 请填写文件路径')
      return
    }
  } else if (form.engine === 'redis') {
    if (!form.host?.trim()) {
      ElMessage.warning('请填写主机')
      return
    }
  } else if (!form.host?.trim() || !form.user?.trim()) {
    ElMessage.warning('请填写别名、主机与用户')
    return
  }
  saving.value = true
  try {
    await App.SaveDatabase(payload())
    dialogOpen.value = false
    await load()
    ElMessage.success('已保存')
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  } finally {
    saving.value = false
  }
}

async function savePerms() {
  const row = permRow.value
  if (!row?.alias) return
  const engine = row.engine || 'mysql'
  const allowed = engine === 'redis' ? new Set(redisValues) : new Set(sqlAllValues)
  const perms = (permForm.aiPermissions || []).filter((p) => allowed.has(p))
  permSaving.value = true
  try {
    await App.SaveDatabase({
      alias: row.alias,
      engine,
      host: row.host || '',
      port: row.port || defaultPort(engine),
      user: row.user || '',
      password: '',
      database: row.database || '',
      sslMode: row.sslMode || 'disable',
      aiPolicy: row.aiPolicy || 'approval',
      aiAllowlist: row.aiAllowlist || [],
      aiPermissions: perms,
    })
    permOpen.value = false
    await load()
    ElMessage.success('AI 权限已保存')
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  } finally {
    permSaving.value = false
  }
}

async function testConn() {
  if (!form.alias?.trim()) return
  if (form.password || form.host || !editing.value) {
    await App.SaveDatabase(payload())
  }
  await testRow(form.alias.trim())
  await load()
}

async function testRow(alias) {
  testingAlias.value = alias
  try {
    const res = await App.TestDatabaseConnection(alias)
    if (res?.ok) {
      ElMessage.success(`连通成功 · ${res.engine || ''} ${res.version || ''}`)
    } else {
      ElMessage.error(friendlyError(res?.error, '测连失败'))
    }
  } catch (e) {
    ElMessage.error(friendlyError(e, '测连失败'))
  } finally {
    testingAlias.value = ''
  }
}

async function remove(alias) {
  try {
    await ElMessageBox.confirm(`删除数据库「${alias}」？`, '确认删除', { type: 'warning' })
  } catch {
    return
  }
  await App.DeleteDatabase(alias)
  await load()
}

watch(() => props.active, (v) => {
  if (v) {
    load()
    loadPolicyTemplates()
  }
}, { immediate: true })

let offDatabasesChanged = null
onMounted(() => {
  offDatabasesChanged = EventsOn('databases:changed', load)
})
onUnmounted(() => {
  offDatabasesChanged?.()
})
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: transparent; color: var(--app-text); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); }
.form-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 4px 12px; }
.full-row { margin-top: 4px; }
.form-hint { margin: 6px 0 0; font-size: 12px; color: var(--app-text-muted); line-height: 1.45; }
.head-actions { display: flex; align-items: center; gap: 8px; }
.tpl-list { display: flex; flex-direction: column; gap: 8px; }
.tpl-card {
  display: flex; flex-direction: column; gap: 4px; align-items: flex-start;
  width: 100%; text-align: left; padding: 12px 14px;
  border-radius: 8px; border: 1px solid var(--app-border); background: transparent;
  cursor: pointer; color: inherit;
}
.tpl-card:hover { border-color: color-mix(in oklch, var(--accent) 40%, var(--app-border)); }
.tpl-card:disabled { opacity: 0.55; cursor: not-allowed; }
.tpl-card strong { font-size: 13px; }
.tpl-card span { font-size: 12px; color: var(--app-text-muted); }
.perm-block { margin-bottom: 10px; }
.perm-group { display: flex; flex-wrap: wrap; gap: 4px 16px; margin: 6px 0 0 22px; }
@media (max-width: 640px) {
  .form-grid { grid-template-columns: 1fr; }
}
</style>
