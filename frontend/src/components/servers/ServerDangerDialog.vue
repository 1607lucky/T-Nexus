<template>
  <el-dialog
    :model-value="open"
    title="危险黑名单"
    width="760px"
    append-to-body
    @update:model-value="(v) => emit('update:open', v)"
  >
    <div v-loading="loading">
      <h4 class="mini-title">内置（只读）</h4>
      <el-table :data="builtinDanger" size="small" max-height="200" empty-text="无">
        <el-table-column prop="kind" label="类型" width="80" />
        <el-table-column prop="label" label="说明" width="160" show-overflow-tooltip />
        <el-table-column prop="pattern" label="规则" show-overflow-tooltip />
      </el-table>

      <h4 class="mini-title" style="margin-top:14px">自定义正则</h4>
      <p class="field-hint">命中后强制人工审批（非永久拦截）。使用 Go regexp 语法，添加时即时校验。</p>
      <el-table :data="customDangerRows" size="small" max-height="200" empty-text="暂无自定义规则">
        <el-table-column type="index" label="#" width="48" />
        <el-table-column label="正则" min-width="280" show-overflow-tooltip>
          <template #default="{ row }"><code class="srv-mono-cell">{{ row.pattern }}</code></template>
        </el-table-column>
        <el-table-column label="操作" width="120" fixed="right">
          <template #default="{ $index }">
            <el-button link type="primary" @click="emit('edit', $index)">改</el-button>
            <el-button link type="danger" @click="emit('remove', $index)">删</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="srv-danger-add-row">
        <el-input
          :model-value="singleInput"
          size="small"
          clearable
          placeholder="输入一条 Go 正则，如 (?i)\brm\s+-rf\s+/tmp/"
          @update:model-value="(v) => emit('update:singleInput', v)"
          @keyup.enter="emit('add-one')"
        />
        <el-button size="small" type="primary" :loading="validating" @click="emit('add-one')">添加一条</el-button>
        <el-button size="small" @click="emit('open-batch')">批量添加</el-button>
      </div>
    </div>
    <template #footer>
      <el-button size="small" @click="emit('update:open', false)">取消</el-button>
      <el-button size="small" type="primary" :loading="saving" @click="emit('save')">保存自定义</el-button>
    </template>
  </el-dialog>

  <el-dialog
    :model-value="batchOpen"
    title="批量添加危险正则"
    width="560px"
    append-to-body
    @update:model-value="(v) => emit('update:batchOpen', v)"
  >
    <p class="field-hint">每行一条；全部通过 Go regexp 校验后才会加入列表。任一条无效则整批不添加。</p>
    <el-input
      :model-value="batchText"
      type="textarea"
      :rows="10"
      placeholder="(?i)\brm\s+-rf\s+/data/&#10;(?i)\bmkfs\b"
      @update:model-value="(v) => emit('update:batchText', v)"
    />
    <template #footer>
      <el-button size="small" @click="emit('update:batchOpen', false)">取消</el-button>
      <el-button size="small" type="primary" :loading="validating" @click="emit('add-batch')">校验并添加</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { computed } from 'vue'

// 危险黑名单：内置规则只读 + 自定义正则本地编辑（保存才落盘）。
// 自定义规则列表给表格时补一个 { pattern } 行结构，表格只认对象。
const props = defineProps({
  open: { type: Boolean, default: false },
  batchOpen: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  validating: { type: Boolean, default: false },
  builtinDanger: { type: Array, default: () => [] },
  customDangerList: { type: Array, default: () => [] },
  singleInput: { type: String, default: '' },
  batchText: { type: String, default: '' },
})
const emit = defineEmits([
  'update:open',
  'update:batchOpen',
  'update:singleInput',
  'update:batchText',
  'add-one',
  'open-batch',
  'add-batch',
  'edit',
  'remove',
  'save',
])

const customDangerRows = computed(() => (props.customDangerList || []).map((pattern) => ({ pattern })))
</script>
