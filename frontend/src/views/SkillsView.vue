<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">Skills</h2>
          <p class="page-desc">用户技能可导入/导出、启用停用；内置只读常开。MCP：evaluate_skills → outline → full</p>
        </div>
        <div v-if="activeTab === 'user'" class="head-actions">
          <el-dropdown trigger="click" @command="onImportCmd">
            <el-button size="small">导入</el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="file">文件（.md / .zip）</el-dropdown-item>
                <el-dropdown-item command="folder">文件夹（Agent Skills）</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
          <el-dropdown trigger="click" @command="onExportCmd">
            <el-button size="small">导出</el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="all-zip">全部用户技能（zip）</el-dropdown-item>
                <el-dropdown-item command="selected-zip" :disabled="!selectedUserNames.length">选中为 zip</el-dropdown-item>
                <el-dropdown-item command="selected-md" :disabled="selectedUserNames.length !== 1">选中为 Markdown</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
          <el-button type="primary" size="small" @click="openCreate">+ 新建技能</el-button>
        </div>
      </div>
    </header>
    <div class="page-scroll">
      <el-tabs v-model="activeTab" class="skills-tabs">
        <el-tab-pane :label="`用户（${userSkills.length}）`" name="user">
          <section class="app-card">
            <p class="hint">支持导入 Agent Skills / Cursor / Claude（SKILL.md、zip、文件夹）；停用后 MCP 不可见。</p>
            <el-table
              :data="userSkills"
              size="small"
              empty-text="暂无用户技能"
              @row-click="openEdit"
              @selection-change="onSelectionChange"
            >
              <el-table-column type="selection" width="42" />
              <el-table-column prop="name" label="名称" width="200" />
              <el-table-column label="状态" width="100">
                <template #default="{ row }">
                  <el-switch
                    :model-value="row.enabled !== false"
                    size="small"
                    inline-prompt
                    active-text="开"
                    inactive-text="停"
                    @click.stop
                    @change="(v) => toggleEnabled(row, v)"
                  />
                </template>
              </el-table-column>
              <el-table-column prop="description" label="说明" min-width="200" show-overflow-tooltip />
              <el-table-column label="触发词" min-width="160" show-overflow-tooltip>
                <template #default="{ row }">{{ (row.triggers || []).join(', ') || '—' }}</template>
              </el-table-column>
              <el-table-column label="操作" width="120" fixed="right">
                <template #default="{ row }">
                  <el-button link type="primary" @click.stop="openEdit(row)">编辑</el-button>
                  <el-button link type="danger" @click.stop="remove(row.name)">删除</el-button>
                </template>
              </el-table-column>
            </el-table>
          </section>
        </el-tab-pane>

        <el-tab-pane :label="`内置（${builtinSkills.length}）`" name="builtin">
          <section class="app-card">
            <p class="hint">随应用分发，只读且始终启用，不可导出或删除。</p>
            <el-table
              :data="builtinSkills"
              size="small"
              empty-text="暂无内置技能"
              @row-click="openEdit"
            >
              <el-table-column prop="name" label="名称" width="200" />
              <el-table-column prop="description" label="说明" min-width="200" show-overflow-tooltip />
              <el-table-column label="触发词" min-width="160" show-overflow-tooltip>
                <template #default="{ row }">{{ (row.triggers || []).join(', ') || '—' }}</template>
              </el-table-column>
              <el-table-column label="操作" width="80" fixed="right">
                <template #default="{ row }">
                  <el-button link type="primary" @click.stop="openEdit(row)">查看</el-button>
                </template>
              </el-table-column>
            </el-table>
          </section>
        </el-tab-pane>
      </el-tabs>
    </div>

    <el-dialog
      v-model="dialogOpen"
      :title="editingBuiltin ? '查看内置技能' : (editing ? '编辑技能' : '新建技能')"
      width="720px"
      append-to-body
      destroy-on-close
      @closed="resetForm"
    >
      <el-form label-position="top" size="small">
        <el-form-item label="名称" required>
          <el-input v-model="form.name" :disabled="editing || editingBuiltin" placeholder="字母数字 ._- ，如 mysql-backup" />
        </el-form-item>
        <el-form-item label="正文（Markdown，可含 YAML frontmatter）" required>
          <el-input
            v-model="form.body"
            type="textarea"
            :rows="16"
            :readonly="editingBuiltin"
            placeholder="---&#10;description: 一句话说明&#10;triggers: [mysql, backup]&#10;---&#10;&#10;# 步骤…"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogOpen = false">关闭</el-button>
        <el-button v-if="!editingBuiltin" type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '../../wailsjs/go/app/App'

const props = defineProps({ active: { type: Boolean, default: false } })
const skills = ref([])
const activeTab = ref('user')
const selectedUserNames = ref([])
const dialogOpen = ref(false)
const editing = ref(false)
const editingBuiltin = ref(false)
const saving = ref(false)
const form = reactive({ name: '', body: '' })

const userSkills = computed(() => (skills.value || []).filter((s) => s.source === 'user'))
const builtinSkills = computed(() => (skills.value || []).filter((s) => s.source !== 'user'))

function resetForm() {
  form.name = ''
  form.body = ''
  editing.value = false
  editingBuiltin.value = false
}

function onSelectionChange(rows) {
  selectedUserNames.value = (rows || []).map((r) => r.name)
}

async function load() {
  skills.value = (await App.ListSkills()) || []
  selectedUserNames.value = []
}

function openCreate() {
  resetForm()
  activeTab.value = 'user'
  form.body = `---\nenabled: true\ndescription: \ntriggers: []\n---\n\n# 标题\n\n`
  dialogOpen.value = true
}

async function openEdit(row) {
  editing.value = row.source === 'user'
  editingBuiltin.value = row.source !== 'user'
  form.name = row.name
  try {
    form.body = (await App.GetSkillBody(row.name)) || ''
  } catch (e) {
    ElMessage.error(String(e?.message || e))
    return
  }
  dialogOpen.value = true
}

async function save() {
  if (!form.name.trim()) {
    ElMessage.warning('请填写名称')
    return
  }
  saving.value = true
  try {
    await App.SaveUserSkill(form.name.trim(), form.body)
    ElMessage.success('已保存')
    dialogOpen.value = false
    await load()
  } catch (e) {
    ElMessage.error(String(e?.message || e))
  } finally {
    saving.value = false
  }
}

async function toggleEnabled(row, enabled) {
  const next = !!enabled
  const prev = row.enabled !== false
  row.enabled = next
  try {
    await App.SetUserSkillEnabled(row.name, next)
    ElMessage.success(next ? '已启用' : '已停用（AI 不可见）')
  } catch (e) {
    row.enabled = prev
    ElMessage.error(String(e?.message || e))
  }
}

async function remove(name) {
  try {
    await ElMessageBox.confirm(`删除用户技能「${name}」？`, '确认', { type: 'warning' })
    await App.DeleteUserSkill(name)
    ElMessage.success('已删除')
    await load()
  } catch (e) {
    if (e !== 'cancel') ElMessage.error(String(e?.message || e))
  }
}

function isCancel(e) {
  const msg = String(e?.message || e || '')
  return msg.includes('取消') || e === 'cancel'
}

async function askOverwrite() {
  try {
    await ElMessageBox.confirm(
      '若目标中已有同名用户技能，是否覆盖？\n（与内置同名的技能会始终跳过）',
      '导入技能',
      {
        type: 'warning',
        distinguishCancelAndClose: true,
        confirmButtonText: '覆盖同名',
        cancelButtonText: '跳过同名',
      },
    )
    return true
  } catch (action) {
    if (action === 'cancel') return false
    throw new Error('已取消')
  }
}

function summarizeImport(res) {
  if (!res) return '无结果'
  const parts = []
  if (res.imported?.length) parts.push(`新增 ${res.imported.length}`)
  if (res.overwritten?.length) parts.push(`覆盖 ${res.overwritten.length}`)
  if (res.skipped?.length) parts.push(`跳过 ${res.skipped.length}`)
  if (res.failed?.length) parts.push(`失败 ${res.failed.length}`)
  let msg = parts.length ? parts.join('，') : '无变更'
  if (res.failed?.length) msg += `；${res.failed.slice(0, 3).join('；')}`
  else if (res.skipped?.length && !res.imported?.length && !res.overwritten?.length) {
    msg += `（${res.skipped.slice(0, 3).join('；')}）`
  }
  return msg
}

async function onImportCmd(cmd) {
  try {
    const overwrite = await askOverwrite()
    const res = cmd === 'folder'
      ? await App.ImportSkillsFromFolder(overwrite)
      : await App.ImportSkillsFromFile(overwrite)
    activeTab.value = 'user'
    await load()
    const msg = summarizeImport(res)
    if (res?.failed?.length) ElMessage.warning(msg)
    else ElMessage.success(msg)
  } catch (e) {
    if (isCancel(e)) return
    ElMessage.error(String(e?.message || e || '导入失败'))
  }
}

async function onExportCmd(cmd) {
  try {
    let path = ''
    if (cmd === 'all-zip') {
      path = await App.ExportSkillsZip([])
    } else if (cmd === 'selected-zip') {
      if (!selectedUserNames.value.length) {
        ElMessage.warning('请先勾选用户技能')
        return
      }
      path = await App.ExportSkillsZip(selectedUserNames.value)
    } else if (cmd === 'selected-md') {
      if (selectedUserNames.value.length !== 1) {
        ElMessage.warning('导出 Markdown 请只勾选一个技能')
        return
      }
      path = await App.ExportSkillMarkdown(selectedUserNames.value[0])
    }
    if (path) ElMessage.success(`已导出：${path}`)
  } catch (e) {
    if (isCancel(e)) return
    ElMessage.error(String(e?.message || e || '导出失败'))
  }
}

watch(() => props.active, (v) => { if (v) load() }, { immediate: true })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: var(--app-bg); color: var(--app-text); }
.page-head { padding: var(--app-space-panel-head); border-bottom: 1px solid var(--app-border); background: var(--app-panel-bg); }
.head-row { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.head-actions { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
.hub-main-title { margin: 0; font-size: 15px; font-weight: 600; }
.page-desc { margin: 4px 0 0; font-size: 12px; color: var(--app-text-secondary); }
.page-scroll { flex: 1; overflow: auto; padding: 14px; }
.skills-tabs { height: 100%; }
.skills-tabs :deep(.el-tabs__header) { margin-bottom: 12px; }
.skills-tabs :deep(.el-tabs__content) { padding: 0; }
.app-card { background: var(--app-card-bg, var(--app-panel-bg)); border: 1px solid var(--app-border); border-radius: 8px; padding: 10px; }
.hint { margin: 0 0 10px; font-size: 12px; color: var(--app-text-secondary); line-height: 1.5; }
</style>
