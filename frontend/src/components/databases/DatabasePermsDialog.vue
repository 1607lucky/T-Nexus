<template>
  <el-dialog
    :model-value="open"
    :title="`AI 权限 · ${alias || ''}`"
    width="520px"
    append-to-body
    destroy-on-close
    @update:model-value="$emit('update:open', $event)"
  >
    <p class="form-hint" style="margin-top:0">策略与权限独立：未勾选的语句类型 MCP 一律 [denied]。</p>
    <template v-if="engine === 'redis'">
      <div class="perm-block">
        <el-checkbox
          :model-value="redisState.all"
          :indeterminate="redisState.some"
          @change="(v) => setGroup(REDIS_VALUES, !!v)"
        >Redis 全部</el-checkbox>
        <el-checkbox-group :model-value="permissions" class="perm-group" @update:model-value="$emit('update:permissions', $event)">
          <el-checkbox v-for="p in REDIS_PERM_OPTIONS" :key="p.value" :label="p.value">{{ p.label }}</el-checkbox>
        </el-checkbox-group>
      </div>
      <p class="form-hint">Redis 专用权限，与 SQL 的 SELECT/UPDATE 无关。</p>
    </template>
    <template v-else>
      <div class="perm-block">
        <el-checkbox
          :model-value="dmlState.all"
          :indeterminate="dmlState.some"
          @change="(v) => setGroup(DML_VALUES, !!v)"
        >DML 全部</el-checkbox>
        <el-checkbox-group :model-value="permissions" class="perm-group" @update:model-value="$emit('update:permissions', $event)">
          <el-checkbox v-for="p in DML_PERM_OPTIONS" :key="p.value" :label="p.value">{{ p.label }}</el-checkbox>
        </el-checkbox-group>
      </div>
      <div class="perm-block">
        <el-checkbox
          :model-value="ddlState.all"
          :indeterminate="ddlState.some"
          @change="(v) => setGroup(DDL_VALUES, !!v)"
        >DDL 全部</el-checkbox>
        <el-checkbox-group :model-value="permissions" class="perm-group" @update:model-value="$emit('update:permissions', $event)">
          <el-checkbox v-for="p in DDL_PERM_OPTIONS" :key="p.value" :label="p.value">{{ p.label }}</el-checkbox>
        </el-checkbox-group>
      </div>
      <p class="form-hint">摸库需勾选 SELECT。</p>
    </template>
    <template #footer>
      <el-button @click="$emit('update:open', false)">取消</el-button>
      <el-button type="primary" :loading="saving" @click="$emit('save')">保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { computed } from 'vue'
import {
  DML_PERM_OPTIONS, DDL_PERM_OPTIONS, REDIS_PERM_OPTIONS,
  DML_VALUES, DDL_VALUES, REDIS_VALUES,
} from '../../utils/databaseForm'

const props = defineProps({
  open: { type: Boolean, default: false },
  alias: { type: String, default: '' },
  engine: { type: String, default: 'mysql' },
  permissions: { type: Array, default: () => [] },
  saving: { type: Boolean, default: false },
})

const emit = defineEmits(['update:open', 'update:permissions', 'save'])

function groupState(all) {
  const set = new Set(props.permissions || [])
  const n = all.filter((v) => set.has(v)).length
  return { all: n === all.length && all.length > 0, some: n > 0 && n < all.length }
}

const dmlState = computed(() => groupState(DML_VALUES))
const ddlState = computed(() => groupState(DDL_VALUES))
const redisState = computed(() => groupState(REDIS_VALUES))

function setGroup(all, checked) {
  const set = new Set(props.permissions || [])
  if (checked) all.forEach((v) => set.add(v))
  else all.forEach((v) => set.delete(v))
  emit('update:permissions', [...set])
}
</script>

<style scoped>
.form-hint { margin: 6px 0 0; font-size: 12px; color: var(--app-text-muted); line-height: 1.45; }
.perm-block { margin-bottom: 10px; }
.perm-group { display: flex; flex-wrap: wrap; gap: 4px 16px; margin: 6px 0 0 22px; }
</style>
