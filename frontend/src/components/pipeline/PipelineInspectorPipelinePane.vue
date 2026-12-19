<!-- eslint-disable vue/no-mutating-props -->
<template>
  <div class="pi-pane">
    <InspectorField label="流水线名称">
      <el-input v-model="model.name" size="small" :disabled="readonly" maxlength="80" show-word-limit />
    </InspectorField>

    <InspectorField label="说明">
      <el-input
        v-model="model.description"
        type="textarea"
        :rows="2"
        size="small"
        :disabled="readonly"
        placeholder="这条流水线做什么（可选）"
      />
    </InspectorField>

    <InspectorField label="启用" row>
      <el-switch v-model="model.enabled" size="small" :disabled="readonly" inline-prompt active-text="启用" inactive-text="停用" />
    </InspectorField>

    <InspectorField label="允许 AI 运行" row help-title="怎么用" :help-width="300">
      <template #help>
        <p>关闭时 AI 不能运行这条流水线，只能由人在界面点「运行」。</p>
        <p>开启后 AI 发起「运行」不再走人工审批，也不受服务器安全档位影响；保存 / 删除流水线仍须人工审批。</p>
        <p>AI 用 <code>save_pipeline</code> 改过这条流水线后，本开关会自动关闭，需要人重新确认开启。</p>
      </template>
      <el-switch
        v-model="model.allowAIRun"
        size="small"
        :disabled="readonly"
        inline-prompt
        active-text="允许"
        inactive-text="禁止"
      />
    </InspectorField>

    <div class="pl-divider" />

    <div class="pl-section-head">
      <span class="pl-label pl-with-help">
        环境变量
        <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
          <template #reference>
            <button type="button" class="pl-help-btn" title="怎么用">?</button>
          </template>
          <div class="pl-help-body">
            <p><b>作用范围</b>：整条流水线的所有任务都能用，任务环境变量同名时以任务为准。</p>
            <p><b>怎么引用</b>：脚本里写 <code>${KEY}</code>，例如 <code>${APP_DIR}</code>。未定义时会回落到系统环境变量。</p>
            <p><b>凭据</b>：密码/密钥用 <code>&#123;&#123;vault:id&#125;&#125;</code> 引用凭据库，执行时本机解密、输出自动脱敏。</p>
            <p><b>备注</b>：只用于说明用途，不会传给脚本。</p>
          </div>
        </el-popover>
      </span>
      <el-button v-if="!readonly" link size="small" type="primary" @click="addVariable">+ 新增</el-button>
    </div>
    <VarRowsEditor
      v-model:rows="model.variables"
      :readonly="readonly"
      noun="变量"
      @remove="(i) => model.variables.splice(i, 1)"
    >
      <template #empty>
        还没有流水线变量。值几乎不变、多个任务共用的参数放这里（如 <code>APP_DIR</code>），
        脚本里用 <code>${APP_DIR}</code> 引用即可。
      </template>
    </VarRowsEditor>
    <p v-if="variableIssue" class="pl-inline-warn">
      <el-icon :size="12"><WarningFilled /></el-icon>
      <span>{{ variableIssue }}</span>
    </p>

    <div class="pl-divider" />
    <div class="pl-summary">
      <div><span>{{ model.stages.length }}</span> 个阶段</div>
      <div><span>{{ taskTotal }}</span> 个任务</div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { WarningFilled } from '@element-plus/icons-vue'
import { VAR_KEY_RE } from '../../utils/pipelineModel'
import InspectorField from './InspectorField.vue'
import VarRowsEditor from './VarRowsEditor.vue'

// 流水线级设置：名称 / 说明 / 开关 / AI 运行授权 / 流水线变量。
//
// 直接就地编辑 model（父层的草稿对象），不再向下转发一份副本：
// 「正在编辑的草稿」只有一份，保存前的 dirty 判定才不会被副本挡住。
const props = defineProps({
  model: { type: Object, required: true },
  readonly: { type: Boolean, default: false },
})

/** 全局任务数（抬头摘要用） */
const taskTotal = computed(() => (props.model.stages || []).reduce((n, s) => n + (s.tasks?.length || 0), 0))

/** 新增一个空变量行（交给共享的行编辑器渲染） */
function addVariable() {
  props.model.variables.push({ key: '', value: '', note: '' })
}

/** 第一个不合法变量名（空 / 非法字符），与后端校验规则一致 */
const variableIssue = computed(() => {
  const list = props.model.variables || []
  for (let i = 0; i < list.length; i += 1) {
    const key = String(list[i]?.key || '').trim()
    if (!key) return `第 ${i + 1} 个变量还没有填写变量名，保存时会被忽略`
    if (!VAR_KEY_RE.test(key)) {
      return `第 ${i + 1} 个变量名「${key}」不合法：只能用字母、数字、下划线，且不能以数字开头`
    }
  }
  return ''
})
</script>

<style scoped>
/* 只有这一屏用到的排版：顶部三格摘要。表单原子与帮助气泡在 styles/inspector-form.css */
.pl-summary {
  display: flex;
  gap: 18px;
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.pl-summary span {
  font-weight: 700;
  color: var(--app-text);
}
</style>
