<!-- eslint-disable vue/no-mutating-props -->
<template>
  <div class="pi-pane">
    <TaskRunStrip :task-run="taskRun" @open-output="emit('open-output', { si, ti })" />

    <InspectorField label="任务名称">
      <el-input v-model="task.name" size="small" :disabled="readonly" maxlength="40" />
    </InspectorField>

    <InspectorField label="任务类型" help-title="任务类型说明" :help-width="300">
      <template #help>
        <p><b>本机脚本</b>：在 T-Nexus 所在机器执行命令，适合构建、打包、清理本地目录。</p>
        <p><b>远程脚本</b>：通过 SSH 在服务器执行命令，适合重启服务、清理日志。</p>
        <p><b>上传 / 下载</b>：SFTP 传文件或整个目录，目录递归处理。上传单次限 2000 个文件 / 512 MiB。</p>
        <p><b>等待</b>：等若干秒，给服务留启动时间，可被取消。</p>
        <p><b>HTTP 检查</b>：请求 URL 校验状态码，配合失败重试可做发布后探活。</p>
        <p><b>S3 上传 / 下载</b>：对接「S3 存储」里配置的桶（阿里云 OSS、MinIO、AWS 等），目录按前缀递归处理。</p>
        <p>所有路径、URL、脚本都支持 <code>${VAR}</code> 和 <code>&#123;&#123;vault:id&#125;&#125;</code>。</p>
      </template>
      <el-select
        v-model="task.type"
        size="small"
        :disabled="readonly"
        style="width: 100%"
        @change="emit('type-change', $event)"
      >
        <el-option
          v-for="tt in TASK_TYPES"
          :key="tt.value"
          :label="tt.label"
          :value="tt.value"
        />
      </el-select>
    </InspectorField>
    <p class="pl-tip">{{ taskTypeMeta(task.type).hint }}</p>

    <InspectorField v-if="isServerTask(task.type)" label="目标服务器">
      <el-select
        v-model="task.server"
        size="small"
        filterable
        placeholder="选择服务器别名"
        :disabled="readonly"
        style="width: 100%"
      >
        <el-option
          v-for="sv in servers"
          :key="sv.alias"
          :label="`${sv.alias}${sv.host ? ' · ' + sv.host : ''}`"
          :value="sv.alias"
        />
      </el-select>
    </InspectorField>

    <InspectorField v-if="isS3Task(task.type)" label="S3 存储">
      <el-select
        v-model="task.s3"
        size="small"
        filterable
        placeholder="选择 S3 配置"
        :disabled="readonly"
        style="width: 100%"
      >
        <el-option v-for="st in s3Storages" :key="st.alias" :label="st.alias" :value="st.alias" />
      </el-select>
      <p v-if="!s3Storages.length" class="pl-inline-warn">
        <el-icon :size="12"><WarningFilled /></el-icon>
        <span>还没有 S3 配置，先到左侧「S3 存储」里新增。</span>
      </p>
    </InspectorField>

    <InspectorField v-if="isDBTask(task.type)" label="目标数据库">
      <el-select
        v-model="task.database"
        size="small"
        filterable
        placeholder="选择数据库别名"
        :disabled="readonly"
        style="width: 100%"
      >
        <el-option
          v-for="db in databases"
          :key="db.alias"
          :label="`${db.alias} (${db.engine || 'sql'})`"
          :value="db.alias"
        />
      </el-select>
      <p v-if="!databases.length" class="pl-inline-warn">
        <el-icon :size="12"><WarningFilled /></el-icon>
        <span>还没有数据库配置，先到左侧「数据库」里新增。</span>
      </p>
    </InspectorField>

    <InspectorField v-if="isDBTask(task.type)" label="SQL / 命令">
      <el-input
        v-model="task.script"
        type="textarea"
        :autosize="{ minRows: 6, maxRows: 16 }"
        class="pl-code"
        :disabled="readonly"
        placeholder="输入 SQL 查询/语句或 Redis 命令（支持 ${VAR}）"
      />
    </InspectorField>

    <InspectorField v-if="isCommandTask(task.type)" label="脚本">
      <el-input
        v-model="task.script"
        type="textarea"
        :autosize="{ minRows: 8, maxRows: 20 }"
        class="pl-code"
        :disabled="readonly"
        placeholder="逐行编写，按 bash -lc 执行&#10;npm ci&#10;npm run build"
      />
    </InspectorField>

    <PathFields v-if="isPathTask(task.type)" :task="task" :type="task.type" :readonly="readonly" />

    <InspectorField v-if="task.type === 'wait'" label="等待秒数">
      <el-input-number
        v-model="task.waitSecs"
        size="small"
        :min="1"
        :max="3600"
        :step="5"
        :disabled="readonly"
        controls-position="right"
        style="width: 100%"
      />
    </InspectorField>

    <template v-if="task.type === 'approve'">
      <InspectorField label="卡点说明">
        <el-input
          v-model="task.message"
          type="textarea"
          :rows="3"
          size="small"
          :disabled="readonly"
          maxlength="500"
          show-word-limit
          placeholder="运行到此会暂停，把需要人确认的事项写清楚"
        />
      </InspectorField>
      <InspectorField
        label="可编辑变量"
        :hint="pipelineVarOptions.length
          ? '卡点弹窗里可改所选变量，点继续后写回本次运行。'
          : '请先在「流水线设置 → 环境变量」里添加变量，再回来选择。'"
      >
        <el-select
          v-model="task.promptVars"
          size="small"
          multiple
          filterable
          clearable
          collapse-tags
          collapse-tags-tooltip
          :disabled="readonly || !pipelineVarOptions.length"
          placeholder="从流水线环境变量中选择"
          style="width: 100%"
        >
          <el-option v-for="opt in pipelineVarOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
        </el-select>
      </InspectorField>
      <InspectorField label="等待超时（秒）" hint="超时未确认则本任务失败；建议放在单独的「顺序」阶段。">
        <el-input-number
          v-model="task.timeoutSecs"
          size="small"
          :min="60"
          :max="86400"
          :step="60"
          :disabled="readonly"
          controls-position="right"
          style="width: 100%"
        />
      </InspectorField>
    </template>

    <InspectorField
      v-if="isCommandTask(task.type)"
      label="写入变量（stdout 末行）"
      :hint="pipelineVarOptions.length
        ? '成功后把标准输出最后一行非空内容写入所选运行变量。'
        : '请先在「流水线设置 → 环境变量」里添加变量，再回来选择。'"
    >
      <el-select
        v-model="task.outputVar"
        size="small"
        clearable
        filterable
        :disabled="readonly || !pipelineVarOptions.length"
        placeholder="从流水线环境变量中选择"
        style="width: 100%"
      >
        <el-option v-for="opt in pipelineVarOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
      </el-select>
    </InspectorField>

    <template v-if="task.type === 'http'">
      <InspectorField label="检查地址">
        <el-input
          v-model="task.url"
          size="small"
          :disabled="readonly"
          placeholder="http://127.0.0.1:8080/health"
        />
      </InspectorField>
      <div class="pl-grid2">
        <InspectorField label="请求方法">
          <el-select v-model="task.method" size="small" :disabled="readonly" style="width: 100%">
            <el-option label="GET" value="GET" />
            <el-option label="HEAD" value="HEAD" />
          </el-select>
        </InspectorField>
        <InspectorField label="期望状态码">
          <el-input-number
            v-model="task.expectStatus"
            size="small"
            :min="100"
            :max="599"
            :step="1"
            :disabled="readonly"
            controls-position="right"
            style="width: 100%"
          />
        </InspectorField>
      </div>
    </template>

    <div v-if="isCommandTask(task.type)" class="pl-grid2">
      <InspectorField label="工作目录">
        <el-input v-model="task.workdir" size="small" :disabled="readonly" placeholder="可选" />
      </InspectorField>
      <InspectorField label="超时（秒）">
        <el-input-number
          v-model="task.timeoutSecs"
          size="small"
          :min="5"
          :max="3600"
          :step="30"
          :disabled="readonly"
          controls-position="right"
          style="width: 100%"
        />
      </InspectorField>
    </div>

    <div v-else-if="task.type !== 'wait'" class="pl-grid2">
      <InspectorField label="超时（秒）">
        <el-input-number
          v-model="task.timeoutSecs"
          size="small"
          :min="5"
          :max="3600"
          :step="30"
          :disabled="readonly"
          controls-position="right"
          style="width: 100%"
        />
      </InspectorField>
      <InspectorField v-if="task.type === 'http'" label="重试间隔（秒）">
        <el-input-number
          v-model="task.intervalSecs"
          size="small"
          :min="1"
          :max="300"
          :step="1"
          :disabled="readonly"
          controls-position="right"
          style="width: 100%"
        />
      </InspectorField>
    </div>

    <div v-if="hasFailurePolicy(task.type)" class="pl-grid2">
      <InspectorField label="失败重试">
        <el-input-number
          v-model="task.retry"
          size="small"
          :min="0"
          :max="5"
          :disabled="readonly"
          controls-position="right"
          style="width: 100%"
        />
      </InspectorField>
      <InspectorField label="失败继续">
        <el-checkbox v-model="task.continueOnFail" size="small" :disabled="readonly">
          不中断后续阶段
        </el-checkbox>
      </InspectorField>
    </div>

    <TaskEnvSection
      v-if="hasFailurePolicy(task.type)"
      v-model:rows="task.envRows"
      :script="task.script"
      :variables="model.variables"
      :readonly="readonly"
    />

    <div v-if="!readonly" class="pl-footer-actions">
      <el-button size="small" @click="emit('copy-task', si, ti)">复制任务</el-button>
      <el-button size="small" type="danger" plain @click="emit('remove-task', si, ti)">
        删除任务
      </el-button>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { WarningFilled } from '@element-plus/icons-vue'
import {
  TASK_TYPES,
  isCommandTask,
  isDBTask,
  isS3Task,
  isServerTask,
  taskTypeMeta,
  varOptions,
} from '../../utils/pipelineModel'
import InspectorField from './InspectorField.vue'
import TaskRunStrip from './task-fields/TaskRunStrip.vue'
import PathFields from './task-fields/PathFields.vue'
import TaskEnvSection from './task-fields/TaskEnvSection.vue'

// 任务级设置：一屏里按任务类型组合字段块。
// 只做三件事——判断该显示哪些块、把草稿对象透传下去、把动作事件抛给外层；
// 每块的排版与校验都在 task-fields/ 下自成组件。
const props = defineProps({
  task: { type: Object, required: true },
  taskRun: { type: Object, default: null },
  si: { type: Number, required: true },
  ti: { type: Number, required: true },
  model: { type: Object, required: true },
  servers: { type: Array, default: () => [] },
  databases: { type: Array, default: () => [] },
  s3Storages: { type: Array, default: () => [] },
  readonly: { type: Boolean, default: false },
})

const emit = defineEmits(['select', 'remove-task', 'copy-task', 'open-output', 'type-change'])

/** 四种走路径的传输模式共用一套字段块 */
const isPathTask = (type) => ['upload', 'download', 's3_upload', 's3_download'].includes(type)

/** 等待与卡点不需要重试 / 失败继续（它们本身就是流程控制） */
const hasFailurePolicy = (type) => type !== 'wait' && type !== 'approve'

// 任务「写入变量 / 卡点可编辑变量」只从流水线环境变量里选，避免手填造出未定义键
const pipelineVarOptions = computed(() => varOptions(props.model.variables))
</script>

<style scoped>
/* 这一屏没有独有排版：字段原子、两列网格、说明条、脚本字体
   全在 styles/inspector-form.css，各屏不再各抄一份。 */
</style>
