<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">Skills</h2>
          <p class="page-desc">内置只读；用户技能可在此或由 AI 维护。MCP：evaluate_skills → outline → full</p>
        </div>
        <el-button type="primary" size="small" @click="openCreate">+ 新建技能</el-button>
      </div>
    </header>
    <div class="page-scroll">
      <section class="app-card">
        <el-table :data="skills" size="small" empty-text="暂无技能" @row-click="openEdit">
          <el-table-column prop="name" label="名称" width="200" />
          <el-table-column prop="source" label="来源" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="row.source === 'user' ? 'success' : 'info'">{{ row.source === 'user' ? '用户' : '内置' }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="description" label="说明" min-width="200" show-overflow-tooltip />
          <el-table-column label="触发词" min-width="160" show-overflow-tooltip>
            <template #default="{ row }">{{ (row.triggers || []).join(', ') || '—' }}</template>
          </el-table-column>
          <el-table-column label="操作" width="140" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" @click.stop="openEdit(row)">查看</el-button>
              <el-button v-if="row.source === 'user'" link type="danger" @click.stop="remove(row.name)">删除</el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>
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
import { reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import * as App from '../../wailsjs/go/app/App'

const props = defineProps({ active: { type: Boolean, default: false } })
const skills = ref([])
const dialogOpen = ref(false)
const editing = ref(false)
const editingBuiltin = ref(false)
const saving = ref(false)
const form = reactive({ name: '', body: '' })

function resetForm() {
  form.name = ''
  form.body = ''
  editing.value = false
  editingBuiltin.value = false
}

async function load() {
  skills.value = (await App.ListSkills()) || []
}

function openCreate() {
  resetForm()
  form.body = `---\ndescription: \ntriggers: []\n---\n\n# 标题\n\n`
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

watch(() => props.active, (v) => { if (v) load() }, { immediate: true })
</script>

<style scoped>
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: var(--app-bg); color: var(--app-text); }
.page-head { padding: var(--app-space-panel-head); border-bottom: 1px solid var(--app-border); background: var(--app-panel-bg); }
.head-row { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.hub-main-title { margin: 0; font-size: 15px; font-weight: 600; }
.page-desc { margin: 4px 0 0; font-size: 12px; color: var(--app-text-secondary); }
.page-scroll { flex: 1; overflow: auto; padding: 14px; }
.app-card { background: var(--app-card-bg, var(--app-panel-bg)); border: 1px solid var(--app-border); border-radius: 8px; padding: 10px; }
</style>
