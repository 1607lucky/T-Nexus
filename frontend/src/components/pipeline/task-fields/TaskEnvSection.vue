<template>
  <div class="pl-field">
    <div class="pl-section-head">
      <span class="pl-label pl-with-help">
        任务环境变量
        <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
          <template #reference>
            <button type="button" class="pl-help-btn" title="怎么用">?</button>
          </template>
          <div class="pl-help-body">
            <p><b>什么时候用</b>：只对这个任务生效，同名时覆盖流水线环境变量。大多数情况用流水线的「环境变量」就够了，仅当这个任务需要不同取值（例如切到测试环境）时再在这里覆盖。</p>
            <p><b>怎么引用</b>：脚本里写 <code>${KEY}</code> 或 <code>$KEY</code>，例如 <code>${APP_ENV}</code>。</p>
            <p><b>值不展开</b>：这里填的值不会做 <code>${...}</code> 替换，需要引用流水线变量请直接写进脚本。</p>
            <p><b>凭据</b>：密码/密钥写 <code>&#123;&#123;vault:id&#125;&#125;</code>，执行时本机解密、输出自动脱敏。</p>
            <p><b>备注</b>：只用于说明用途，不会传给脚本。</p>
          </div>
        </el-popover>
      </span>
      <span v-if="count" class="pl-count">已填 {{ count }} 项</span>
      <el-button v-if="!readonly" link size="small" type="primary" @click="addRow">+ 新增</el-button>
    </div>

    <VarRowsEditor
      v-model:rows="rows"
      :readonly="readonly"
      noun="环境变量"
      @remove="(i) => rows.splice(i, 1)"
    >
      <template #empty>没有填写任务变量。需要只对这个任务生效的参数时，点右上角「+ 新增」。</template>
    </VarRowsEditor>

    <p v-if="issues.length" class="pl-inline-warn">
      <el-icon :size="12"><WarningFilled /></el-icon>
      <span>{{ issues[0].msg }}</span>
      <em v-if="issues.length > 1">等 {{ issues.length }} 处</em>
    </p>
    <p v-if="missingRefs.length" class="pl-inline-warn">
      <el-icon :size="12"><WarningFilled /></el-icon>
      <span>
        脚本引用了未定义的 <code v-for="k in missingRefs" :key="k">{{ '${' + k + '}' }}</code>，
        将回落到系统环境变量，若系统也没有会原样保留。
      </span>
    </p>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { WarningFilled } from '@element-plus/icons-vue'
import { envPairsFromRows, envRowIssues, missingVarRefs } from '../../../utils/pipelineModel'
import VarRowsEditor from '../VarRowsEditor.vue'

// 任务级环境变量区：行编辑器 + 两类即时校验（行本身不合法、脚本引用了未定义变量）。
// 校验规则全部来自 pipelineModel 的纯函数，这里只负责把结果画出来。
const props = defineProps({
  /** 脚本正文；用于检查 ${VAR} 引用是否都有定义 */
  script: { type: String, default: '' },
  /** 流水线级变量行；与任务变量一起决定哪些引用算「已定义」 */
  variables: { type: Array, default: () => [] },
  readonly: { type: Boolean, default: false },
})

const rows = defineModel('rows', { type: Array, default: () => [] })
const emit = defineEmits(['change'])

/** 合法变量行数（给标题右侧的计数） */
const count = computed(() => envPairsFromRows(rows.value).length)

/** 逐行问题：空名 / 非法名 / 没填值 */
const issues = computed(() => envRowIssues(rows.value))

/** 脚本引用了、但流水线变量和任务变量都没有定义的 KEY */
const missingRefs = computed(() => {
  const variables = {}
  props.variables.forEach((v) => {
    const key = String(v?.key || '').trim()
    if (key) variables[key] = v.value
  })
  return missingVarRefs(props.script, variables, rows.value)
})

/** 追加一行空变量，等用户填 */
function addRow() {
  if (!Array.isArray(rows.value)) rows.value = []
  rows.value.push({ key: '', value: '', note: '' })
  emit('change')
}
</script>
