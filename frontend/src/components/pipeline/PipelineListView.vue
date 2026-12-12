<template>
  <el-tab-pane :label="`流水线（${pipelines.length}）`" name="pipelines">
    <el-alert
      v-if="tampered.length"
      class="pl-guard-alert"
      type="warning"
      :closable="false"
      show-icon
      title="检测到流水线定义被平台外修改"
    >
      <template #default>
        <div class="pl-guard-body">
          <span>
            《{{ tampered.map((p) => p.name).join('、') }}》的内容与平台最后保存的不一致（可能有人或 AI 直接改了
            pipelines.yaml）。这些流水线已暂停 AI 运行，请在逐条核对后点「确认改动」。
          </span>
          <el-button
            size="small"
            type="warning"
            plain
            :loading="confirmingId === tampered[0].id"
            @click="emit('confirm-row', tampered[0])"
          >
            确认《{{ tampered[0].name }}》
          </el-button>
        </div>
      </template>
    </el-alert>

    <section class="app-card">
      <div class="pl-list-toolbar">
        <el-input v-model="keyword" class="pl-search" size="small" clearable placeholder="搜索名称或描述">
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
        <span class="pl-hint">{{ rows.length }} / {{ pipelines.length }} 条</span>
      </div>

      <!-- 空态：新用户第一眼要看到「能怎么开始」，所以模板直接铺在空态里 -->
      <div v-if="!pipelines.length" class="pl-empty-tpl">
        <p class="pl-empty-title">还没有流水线</p>
        <p class="pl-empty-desc">从模板快速开始，或空白新建后自己编排阶段。</p>
        <div class="pl-tpl-grid">
          <button
            v-for="t in templates"
            :key="t.id"
            type="button"
            class="pl-tpl-card"
            :disabled="tplCreating"
            @click="emit('create-template', t)"
          >
            <strong>{{ t.name }}</strong>
            <span>{{ t.desc }}</span>
          </button>
        </div>
        <el-button size="small" type="primary" plain @click="emit('create')">空白新建</el-button>
      </div>

      <el-table
        v-else
        :data="rows"
        size="small"
        empty-text="没有符合筛选的流水线"
        @row-click="(row) => emit('open-row', row)"
      >
        <el-table-column label="名称" min-width="200">
          <template #default="{ row }">
            <div class="pl-row-name">
              <span class="pl-dot" :class="{ off: !row.enabled }" />
              <span class="pl-row-title">{{ row.name }}</span>
              <el-tag v-if="row.tampered" size="small" type="danger" effect="dark">平台外修改</el-tag>
              <el-tag v-if="!row.enabled" size="small" type="info" effect="plain">停用</el-tag>
              <el-tag v-else-if="row.allowAIRun" size="small" type="warning" effect="plain">AI 可运行</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="描述" min-width="220" show-overflow-tooltip>
          <template #default="{ row }">
            <span :class="{ 'pl-muted': !row.description }">{{ row.description || '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column label="结构" width="140">
          <template #default="{ row }">{{ (row.stages || []).length }} 阶段 · {{ stageTaskCount(row) }} 任务</template>
        </el-table-column>
        <el-table-column label="定时" width="200">
          <template #default="{ row }">
            <el-tooltip
              v-if="row.schedule?.enabled"
              :content="scheduleTip(row)"
              placement="top"
              :show-after="200"
              raw-content
            >
              <div class="pl-row-sched">
                <el-tag size="small" type="warning" effect="plain">定时中</el-tag>
                <span class="pl-next-run">
                  {{ nextRun(row) ? relativeFire(nextRun(row)) : scheduleInfo[row.id]?.error || '计算中…' }}
                </span>
              </div>
            </el-tooltip>
            <el-tooltip v-else-if="row.schedule?.cron" :content="scheduleOffTip(row)" placement="top">
              <span class="pl-sched-off">定时已停</span>
            </el-tooltip>
            <span v-else class="pl-muted">—</span>
          </template>
        </el-table-column>
        <el-table-column label="最近运行" width="170">
          <template #default="{ row }">
            <div v-if="lastRun[row.id]" class="pl-row-run">
              <el-tag size="small" :type="statusMeta(lastRun[row.id].status).type" effect="light">
                {{ statusMeta(lastRun[row.id].status).label }}
              </el-tag>
              <span class="pl-muted">{{ fmtTime(lastRun[row.id].startedAt) }}</span>
            </div>
            <span v-else class="pl-muted">—</span>
          </template>
        </el-table-column>
        <el-table-column label="更新时间" width="140">
          <template #default="{ row }">
            <span class="pl-muted">{{ fmtTime(row.updatedAt) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="230" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.tampered" link type="warning" @click.stop="emit('confirm-row', row)">确认改动</el-button>
            <el-button link type="primary" @click.stop="emit('open-row', row)">编辑</el-button>
            <el-button link type="primary" @click.stop="emit('run-row', row)">运行</el-button>
            <el-button link type="danger" @click.stop="emit('remove-row', row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </section>
  </el-tab-pane>
</template>

<script setup>
import { Search } from '@element-plus/icons-vue'
import { stageTaskCount, statusMeta } from '../../utils/pipelineModel'
import { relativeFire } from '../../utils/cronSchedule'

defineProps({
  /** 全部流水线（用于计数与空态判断） */
  pipelines: { type: Array, default: () => [] },
  /** 筛选后的行 */
  rows: { type: Array, default: () => [] },
  templates: { type: Array, default: () => [] },
  tampered: { type: Array, default: () => [] },
  lastRun: { type: Object, default: () => ({}) },
  scheduleInfo: { type: Object, default: () => ({}) },
  confirmingId: { type: String, default: '' },
  tplCreating: { type: Boolean, default: false },
  // 时间格式化与调度文案由页面注入，避免这个纯展示组件再依赖格式化实现
  fmtTime: { type: Function, required: true },
  scheduleTip: { type: Function, required: true },
  scheduleOffTip: { type: Function, required: true },
  nextRun: { type: Function, required: true },
})

// 搜索词双向绑定：输入即筛，不需要组件自己维护副本
const keyword = defineModel('keyword', { type: String, default: '' })

const emit = defineEmits(['open-row', 'run-row', 'remove-row', 'confirm-row', 'create', 'create-template'])

// 组件名用于 devtools 与错误栈定位，避免只显示匿名组件
</script>

<style scoped>
/* 平台外改动提示：内容被手改过，确认前 AI 运行授权已暂停 */
.pl-guard-alert {
  margin-bottom: 10px;
}
.pl-guard-body {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  line-height: 1.6;
}
.pl-list-toolbar {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}
.pl-search {
  width: 240px;
}
.pl-empty-tpl {
  padding: 28px 20px 32px;
  text-align: center;
}
.pl-empty-title {
  margin: 0;
  font-size: 15px;
  font-weight: 650;
}
.pl-empty-desc {
  margin: 6px 0 18px;
  font-size: 13px;
  color: var(--muted);
}
.pl-tpl-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 16px;
  text-align: left;
}
.pl-tpl-card {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px;
  border-radius: 10px;
  border: 1px solid var(--hairline, var(--app-border));
  background: transparent;
  cursor: pointer;
  color: inherit;
  text-align: left;
}
.pl-tpl-card:hover:not(:disabled) {
  border-color: color-mix(in oklch, var(--accent) 45%, var(--app-border));
}
.pl-tpl-card:disabled {
  opacity: 0.6;
  cursor: wait;
}
.pl-tpl-card strong {
  font-size: 13px;
  font-weight: 650;
}
.pl-tpl-card span {
  font-size: 12px;
  color: var(--muted);
  line-height: 1.45;
}
.pl-row-name {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.pl-row-title {
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.pl-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
  flex-shrink: 0;
}
.pl-dot.off {
  background: var(--app-text-muted);
  opacity: 0.6;
}
.pl-row-run {
  display: flex;
  align-items: center;
  gap: 6px;
}
.pl-muted {
  color: var(--app-text-muted);
}
.pl-hint {
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.pl-row-sched {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 3px;
}
.pl-next-run {
  font-size: 11px;
  color: var(--app-text-muted);
  white-space: nowrap;
}
.pl-sched-off {
  font-size: 11.5px;
  color: var(--app-text-muted);
  border-bottom: 1px dashed var(--app-border);
  cursor: default;
}
</style>
