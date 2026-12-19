<!-- eslint-disable vue/no-mutating-props -->
<template>
  <InspectorField
    v-for="field in fields"
    :key="field.key"
    :label="field.label"
    :help-width="field.helpWidth"
    help-title="路径说明"
  >
    <template #help>
      <p v-for="(line, i) in field.help" :key="i">
        <template v-for="(part, pi) in splitCodeSpans(line)" :key="pi">
          <code v-if="part.code">{{ part.text }}</code>
          <template v-else>{{ part.text }}</template>
        </template>
      </p>
    </template>
    <el-input
      v-model="task[field.key]"
      size="small"
      :disabled="readonly"
      :placeholder="field.placeholder"
    />
  </InspectorField>
</template>

<script setup>
import { computed } from 'vue'
import { pathFieldsFor, splitCodeSpans } from '../../../utils/taskFieldSpecs'
import InspectorField from '../InspectorField.vue'

// 传输类任务（上传 / 下载 / S3 上传 / S3 下载）的路径字段。
// 四种模式的字段与文案差异全部在 taskFieldSpecs.pathFieldsFor 里，
// 这里只按规格渲染并就地写回 task 的 localPath / remotePath。
const props = defineProps({
  /** 任务对象（就地编辑） */
  task: { type: Object, required: true },
  /** 任务类型，决定渲染哪几行路径 */
  type: { type: String, default: '' },
  readonly: { type: Boolean, default: false },
})

const fields = computed(() => pathFieldsFor(props.type))
</script>
