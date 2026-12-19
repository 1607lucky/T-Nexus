<template>
  <el-dialog
    :model-value="open"
    :title="editing ? '编辑数据库' : '新增数据库'"
    width="600px"
    append-to-body
    destroy-on-close
    @update:model-value="$emit('update:open', $event)"
    @closed="$emit('closed')"
  >
    <el-form label-position="top" size="small">
      <div class="form-grid">
        <el-form-item label="别名" required>
          <el-input :model-value="form.alias" placeholder="唯一别名，可修改" @update:model-value="patch('alias', $event)" />
        </el-form-item>
        <el-form-item label="引擎" required>
          <el-select :model-value="form.engine" style="width:100%" @update:model-value="patch('engine', $event)">
            <el-option label="MySQL" value="mysql" />
            <el-option label="PostgreSQL" value="postgres" />
            <el-option label="Redis" value="redis" />
            <el-option label="SQLite" value="sqlite" />
          </el-select>
        </el-form-item>
        <el-form-item :label="form.engine === 'sqlite' ? '主机（可空）' : '主机'" :required="form.engine !== 'sqlite'">
          <el-input :model-value="form.host" :placeholder="hostPlaceholder" @update:model-value="patch('host', $event)" />
        </el-form-item>
        <el-form-item v-if="form.engine !== 'sqlite'" label="端口">
          <el-input-number :model-value="form.port" :min="1" :max="65535" controls-position="right" style="width:100%" @update:model-value="patch('port', $event)" />
        </el-form-item>
        <el-form-item v-if="form.engine !== 'sqlite'" :label="form.engine === 'redis' ? '用户（可空）' : '用户'" :required="form.engine !== 'redis'">
          <el-input :model-value="form.user" @update:model-value="patch('user', $event)" />
        </el-form-item>
        <el-form-item v-if="form.engine !== 'sqlite'" :label="passwordLabel">
          <el-input
            :model-value="form.password"
            type="password"
            show-password
            :placeholder="form.hasPassword ? '已保存' : (form.engine === 'redis' ? '可空' : '')"
            @update:model-value="patch('password', $event)"
            @focus="$emit('secret-focus')"
            @blur="$emit('secret-blur')"
          />
        </el-form-item>
        <el-form-item :label="dbLabel" :required="form.engine === 'sqlite'">
          <el-input :model-value="form.database" :placeholder="dbPlaceholder" @update:model-value="patch('database', $event)" />
        </el-form-item>
        <el-form-item v-if="form.engine === 'postgres'" label="SSL">
          <el-select :model-value="form.sslMode" style="width:100%" @update:model-value="patch('sslMode', $event)">
            <el-option label="disable" value="disable" />
            <el-option label="require" value="require" />
            <el-option label="prefer" value="prefer" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="form.engine !== 'sqlite'" label="SSH 隧道（可选）">
          <el-select
            :model-value="form.sshTunnel"
            clearable
            filterable
            placeholder="直连（不走隧道）"
            style="width:100%"
            @update:model-value="patch('sshTunnel', $event || '')"
          >
            <el-option v-for="s in servers" :key="s.alias" :label="`${s.alias} (${s.host})`" :value="s.alias" />
          </el-select>
        </el-form-item>
      </div>

      <el-form-item label="AI 策略" class="full-row">
        <el-select :model-value="form.aiPolicy" style="width:100%" @update:model-value="patch('aiPolicy', $event)">
          <el-option v-for="p in DB_POLICY_OPTIONS" :key="p.value" :label="p.label" :value="p.value" />
        </el-select>
        <p class="form-hint">{{ policyHint }}</p>
      </el-form-item>
      <el-form-item v-if="form.aiPolicy === 'allowlist'" label="AI 白名单" class="full-row">
        <el-input
          :model-value="form.aiAllowlistText"
          type="textarea"
          :rows="3"
          placeholder="每行一条命令前缀或正则；未命中升级审批"
          @update:model-value="patch('aiAllowlistText', $event)"
        />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button
        size="small"
        :disabled="!form.alias"
        :loading="testing"
        @click="$emit('test')"
      >测连</el-button>
      <el-button @click="$emit('update:open', false)">取消</el-button>
      <el-button type="primary" :loading="saving" @click="$emit('save')">保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { computed } from 'vue'
import { DB_POLICY_OPTIONS } from '../../utils/databaseForm'

const props = defineProps({
  open: { type: Boolean, default: false },
  editing: { type: Boolean, default: false },
  form: { type: Object, required: true },
  servers: { type: Array, default: () => [] },
  saving: { type: Boolean, default: false },
  testing: { type: Boolean, default: false },
})

const emit = defineEmits(['update:open', 'closed', 'patch', 'secret-focus', 'secret-blur', 'save', 'test'])

function patch(key, value) {
  emit('patch', { key, value })
}

const hostPlaceholder = computed(() => (props.form.engine === 'sqlite' ? '可空（路径填在下方）' : 'IP 或域名'))
const dbPlaceholder = computed(() => {
  if (props.form.engine === 'sqlite') return 'SQLite 文件路径 *'
  if (props.form.engine === 'redis') return '库号（默认 0）'
  return '默认库/schema'
})
const dbLabel = computed(() => {
  if (props.form.engine === 'sqlite') return '文件路径'
  if (props.form.engine === 'redis') return '库号'
  return '数据库'
})
const passwordLabel = computed(() => {
  if (props.form.hasPassword) return '密码（已保存）'
  return props.form.engine === 'redis' ? '密码（可空）' : '密码'
})
const policyHint = computed(() => DB_POLICY_OPTIONS.find((p) => p.value === props.form.aiPolicy)?.hint || '')
</script>

<style scoped>
.form-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 4px 12px; }
.full-row { margin-top: 4px; }
.form-hint { margin: 6px 0 0; font-size: 12px; color: var(--app-text-muted); line-height: 1.45; }
@media (max-width: 640px) {
  .form-grid { grid-template-columns: 1fr; }
}
</style>
