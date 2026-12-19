<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">数据库</h2>
          <p class="page-desc">别名 + 连接加密落盘 · AI 只认库别名</p>
        </div>
        <div class="head-actions">
          <el-button
            size="small"
            :disabled="!selectedAliases.length"
            :loading="batchTesting"
            @click="batchTestSelected"
          >批量测连 ({{ selectedAliases.length }})</el-button>
          <el-button size="small" :disabled="!selectedAliases.length" @click="tplOpen = true">策略模板 ({{ selectedAliases.length }})</el-button>
          <el-button type="primary" size="small" @click="openCreate">+ 新增数据库</el-button>
        </div>
      </div>
    </header>
    <div class="page-scroll">
      <TableSkeleton v-if="loading && !loaded" :rows="4" :cols="6" />
      <div v-else-if="!items.length" class="app-empty">
        <div class="app-empty-title">还没有登记数据库</div>
        <div class="app-empty-desc">支持 MySQL、PostgreSQL、Redis 与 SQLite，支持经 SSH 隧道连接内网库。</div>
        <el-button type="primary" size="small" @click="openCreate">+ 新增第一个数据库</el-button>
      </div>
      <template v-else>
        <div class="filter-bar">
          <el-input v-model="filterQuery" size="small" clearable placeholder="搜索别名、主机、库名或隧道…" style="width: 240px" />
          <el-select v-model="filterEngine" size="small" clearable placeholder="全部引擎" style="width: 120px">
            <el-option label="MySQL" value="mysql" />
            <el-option label="PostgreSQL" value="postgres" />
            <el-option label="Redis" value="redis" />
            <el-option label="SQLite" value="sqlite" />
          </el-select>
          <el-select v-model="filterPolicy" size="small" clearable placeholder="全部策略" style="width: 120px">
            <el-option label="禁止" value="disabled" />
            <el-option label="只读" value="readonly" />
            <el-option label="审批" value="approval" />
            <el-option label="白名单" value="allowlist" />
            <el-option label="信任" value="trusted" />
          </el-select>
          <span v-if="filterQuery || filterEngine || filterPolicy" class="filter-count">{{ filteredItems.length }} / {{ items.length }}</span>
        </div>
        <section class="app-card">
          <el-table
            :data="filteredItems"
            size="small"
            empty-text="没有匹配的数据库"
            row-key="alias"
            @row-click="openEdit"
            @selection-change="onSelectionChange"
          >
            <el-table-column type="selection" width="40" />
            <el-table-column label="别名" width="124">
              <template #default="{ row }">
                <span
                  v-if="testStatus[row.alias]"
                  class="conn-dot"
                  :class="testStatus[row.alias].ok ? 'ok' : 'fail'"
                  :title="testStatus[row.alias].msg"
                />
                <strong class="db-alias">{{ row.alias }}</strong>
              </template>
            </el-table-column>
            <el-table-column label="引擎" width="92">
              <template #default="{ row }">
                <span class="engine-pill" :class="`engine-pill--${row.engine || 'mysql'}`">{{ row.engine || 'mysql' }}</span>
              </template>
            </el-table-column>
            <el-table-column label="地址" min-width="175" show-overflow-tooltip>
              <template #default="{ row }">
                <span class="mono db-addr">{{ row.host || '—' }}<span v-if="row.host && row.port" class="db-port">:{{ row.port }}</span></span>
                <span v-if="row.sshTunnel" class="tunnel-tag">经 {{ row.sshTunnel }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="user" label="用户" width="90" />
            <el-table-column prop="database" label="库" width="108" show-overflow-tooltip />
            <el-table-column label="AI 策略" width="100">
              <template #default="{ row }">
                <span class="policy-pill" :class="`policy-pill--${row.aiPolicy || 'disabled'}`">
                  {{ policyShort(row.aiPolicy) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column label="AI 权限" min-width="136" show-overflow-tooltip>
              <template #default="{ row }">{{ permsLabel(row.aiPermissions) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="168" fixed="right">
              <template #default="{ row }">
                <span class="row-actions">
                  <el-button link type="primary" :loading="testingAlias === row.alias" @click.stop="testRow(row.alias)">测连</el-button>
                  <el-button link type="primary" @click.stop="openPerms(row)">权限</el-button>
                  <el-button link type="danger" @click.stop="remove(row.alias)">删除</el-button>
                </span>
              </template>
            </el-table-column>
        </el-table>
        </section>
      </template>
    </div>

    <DatabaseFormDialog
      v-model:open="dialogOpen"
      :editing="editing"
      :form="form"
      :servers="servers"
      :saving="saving"
      :testing="!!testingAlias && testingAlias === form.alias"
      @closed="resetForm"
      @patch="onPatchForm"
      @secret-focus="onSecretFocus(form, 'password')"
      @secret-blur="onSecretBlur(form, 'password', form.hasPassword)"
      @save="save"
      @test="testConn"
    />

    <DatabasePermsDialog
      v-model:open="permOpen"
      :alias="permForm.alias"
      :engine="permForm.engine"
      v-model:permissions="permForm.aiPermissions"
      :saving="permSaving"
      @save="savePerms"
    />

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
import { filterDatabases } from '../utils/resourceFilter'
import { onSecretFocus, onSecretBlur } from '../utils/secretMask'
import {
  REDIS_VALUES, SQL_ALL_VALUES, defaultPort, policyShort, permsLabel,
  normalizePerms, blankDatabaseForm, databaseFormFromRow, validateDatabaseForm, buildDatabasePayload,
} from '../utils/databaseForm'
import { useSelection } from '../composables/useSelection'
import { usePolicyTemplate } from '../composables/usePolicyTemplate'
import { useCrudDialog } from '../composables/useCrudDialog'
import DatabaseFormDialog from '../components/databases/DatabaseFormDialog.vue'
import DatabasePermsDialog from '../components/databases/DatabasePermsDialog.vue'
import TableSkeleton from '../components/ui/TableSkeleton.vue'
import * as App from '@/api/app'

const props = defineProps({ active: { type: Boolean, default: false } })

const items = ref([])
const servers = ref([])
const loading = ref(false)
const loaded = ref(false)
const filterQuery = ref('')
const filterEngine = ref('')
const filterPolicy = ref('')
const batchTesting = ref(false)
const testStatus = reactive({})
const filteredItems = computed(() =>
  filterDatabases(items.value, { query: filterQuery.value, engine: filterEngine.value, policy: filterPolicy.value }),
)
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

const { dialogOpen, editing, originalAlias, form, resetForm, openCreate, openEdit } = useCrudDialog({
  blankForm: blankDatabaseForm,
  fromRow: databaseFormFromRow,
})
const permForm = reactive({ alias: '', engine: 'mysql', aiPermissions: [] })

function onPatchForm({ key, value }) {
  form[key] = value
  if (key === 'engine') {
    form.port = defaultPort(value)
    if (value === 'sqlite') form.sshTunnel = ''
  }
}

async function load() {
  loading.value = true
  try {
    const [dbs, srvs] = await Promise.all([
      App.ListDatabases().catch(() => []),
      App.ListServers().catch(() => []),
    ])
    items.value = dbs || []
    servers.value = srvs || []
  } finally {
    loading.value = false
    loaded.value = true
  }
}

function openPerms(row) {
  permRow.value = row
  permForm.alias = row.alias || ''
  permForm.engine = row.engine || 'mysql'
  permForm.aiPermissions = normalizePerms(row.aiPermissions, row.readOnly, row.engine || 'mysql')
  permOpen.value = true
}

function existingPerms(alias) {
  const row = items.value.find((x) => x.alias === alias)
  return row ? normalizePerms(row.aiPermissions, row.readOnly, row.engine || 'mysql') : []
}

function payload() {
  const alias = form.alias.trim()
  const lookupAlias = editing.value ? (originalAlias.value || alias) : alias
  return buildDatabasePayload(form, {
    editing: editing.value,
    originalAlias: originalAlias.value,
    existingPerms: existingPerms(lookupAlias),
  })
}

async function save() {
  const errMsg = validateDatabaseForm(form)
  if (errMsg) {
    ElMessage.warning(errMsg)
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
  const allowed = engine === 'redis' ? new Set(REDIS_VALUES) : new Set(SQL_ALL_VALUES)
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
      sshTunnel: row.sshTunnel || '',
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
      testStatus[alias] = { ok: true, msg: `${res.engine || ''} ${res.version || ''}` }
      ElMessage.success(`连通成功 · ${res.engine || ''} ${res.version || ''}`)
    } else {
      testStatus[alias] = { ok: false, msg: res?.error || '测连失败' }
      ElMessage.error(friendlyError(res?.error, '测连失败'))
    }
  } catch (e) {
    testStatus[alias] = { ok: false, msg: e?.message || String(e) || '测连失败' }
    ElMessage.error(friendlyError(e, '测连失败'))
  } finally {
    testingAlias.value = ''
  }
}

async function batchTestSelected() {
  const list = [...selectedAliases.value]
  if (!list.length) return
  batchTesting.value = true
  let okCount = 0
  let failCount = 0
  try {
    for (const alias of list) {
      try {
        const res = await App.TestDatabaseConnection(alias)
        if (res?.ok) {
          testStatus[alias] = { ok: true, msg: `${res.engine || ''} ${res.version || ''}` }
          okCount += 1
        } else {
          testStatus[alias] = { ok: false, msg: res?.error || '测连失败' }
          failCount += 1
        }
      } catch (e) {
        testStatus[alias] = { ok: false, msg: e?.message || String(e) || '测连失败' }
        failCount += 1
      }
    }
    if (failCount === 0) ElMessage.success(`批量测连完成：${okCount} 个库全部连通`)
    else ElMessage.warning(`批量测连完成：成功 ${okCount} 个，失败 ${failCount} 个`)
  } finally {
    batchTesting.value = false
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
.form-hint { margin: 6px 0 0; font-size: 12px; color: var(--app-text-muted); line-height: 1.45; }
.head-actions { display: flex; align-items: center; gap: 8px; }
.filter-bar { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; }
.filter-count { font-size: 12px; color: var(--app-text-muted); }
.conn-dot {
  display: inline-block; width: 7px; height: 7px; border-radius: 50%;
  margin-right: 6px; vertical-align: middle;
}
.db-alias { font-weight: 550; color: var(--fg); }
.db-addr { font-size: 12.5px; color: var(--fg-2); }
.db-port { color: var(--muted); }
.conn-dot.ok { background: var(--success); }
.conn-dot.fail { background: var(--danger); }
.tunnel-tag {
  display: inline-block; margin-left: 6px; padding: 0 5px; font-size: 11px;
  border-radius: 4px; color: var(--app-text-muted); border: 1px solid var(--app-border);
}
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
</style>
