<template>
  <el-dialog
    :model-value="open"
    title="定时调度"
    width="560px"
    append-to-body
    @update:model-value="emit('update:open', $event)"
  >
    <div class="pl-sched">
      <div class="pl-sched-row">
        <span class="pl-sched-label">启用</span>
        <el-switch v-model="enabled" size="small" inline-prompt active-text="开启" inactive-text="关闭" />
        <span class="pl-hint">只由人在此设置；MCP 没有对应工具</span>
      </div>

      <div class="pl-sched-row">
        <span class="pl-sched-label">频率</span>
        <el-radio-group v-model="mode" size="small" :disabled="!enabled">
          <el-radio-button value="daily">每天</el-radio-button>
          <el-radio-button value="weekly">每周</el-radio-button>
          <el-radio-button value="monthly">每月</el-radio-button>
          <el-radio-button value="interval">按间隔</el-radio-button>
          <el-radio-button value="custom">自定义</el-radio-button>
        </el-radio-group>
      </div>

      <div v-if="mode === 'monthly'" class="pl-sched-row">
        <span class="pl-sched-label">日期</span>
        <span class="pl-hint">每月第</span>
        <el-input-number v-model="monthDay" :min="1" :max="31" size="small" controls-position="right" :disabled="!enabled" />
        <span class="pl-hint">天（没有这一天的月份自动跳过）</span>
      </div>

      <div v-if="mode === 'daily' || mode === 'weekly' || mode === 'monthly'" class="pl-sched-row">
        <span class="pl-sched-label">时间</span>
        <el-time-picker
          v-model="time"
          format="HH:mm"
          value-format="HH:mm"
          placeholder="03:00"
          size="small"
          :clearable="false"
          :disabled="!enabled"
          style="width: 120px"
        />
        <span v-if="mode === 'daily'" class="pl-hint">每天 {{ time }} 执行</span>
      </div>

      <div v-if="mode === 'weekly'" class="pl-sched-row">
        <span class="pl-sched-label">星期</span>
        <el-checkbox-group v-model="weekdays" size="small" :disabled="!enabled">
          <el-checkbox-button v-for="d in WEEKDAYS" :key="d.value" :value="d.value">{{ d.label }}</el-checkbox-button>
        </el-checkbox-group>
        <span class="pl-hint">可多选</span>
      </div>

      <div v-if="mode === 'interval'" class="pl-sched-row">
        <span class="pl-sched-label">间隔</span>
        <span class="pl-hint">每</span>
        <el-input-number
          v-model="interval"
          :min="1"
          :max="intervalUnit === 'hour' ? 23 : 59"
          size="small"
          controls-position="right"
          :disabled="!enabled"
        />
        <el-select v-model="intervalUnit" size="small" style="width: 88px" :disabled="!enabled" @change="emit('interval-unit-change', $event)">
          <el-option label="分钟" value="minute" />
          <el-option label="小时" value="hour" />
        </el-select>
        <span class="pl-hint">执行一次</span>
      </div>

      <div v-if="mode === 'custom'" class="pl-sched-row">
        <span class="pl-sched-label">cron</span>
        <el-input
          v-model="cron"
          size="small"
          style="max-width: 220px"
          placeholder="0 3 * * *"
          :disabled="!enabled"
          @change="emit('preview')"
        />
        <el-button size="small" :disabled="!enabled" @click="emit('preview')">校验</el-button>
      </div>

      <div class="pl-sched-row">
        <span class="pl-sched-label">时区</span>
        <el-input
          v-model="tz"
          size="small"
          style="max-width: 220px"
          placeholder="留空=本机时区"
          :disabled="!enabled"
          @change="emit('preview')"
        />
      </div>

      <div class="pl-sched-row">
        <span class="pl-sched-label">错过补偿</span>
        <el-select v-model="catchUp" size="small" style="width: 160px" :disabled="!enabled">
          <el-option label="不补跑（只提醒）" value="skip" />
          <el-option label="补跑最近一次" value="once" />
          <el-option label="补跑最近几次" value="all" />
        </el-select>
        <el-select v-if="catchUp !== 'skip'" v-model="catchUpWindow" size="small" style="width: 110px" :disabled="!enabled">
          <el-option label="1 小时内" :value="60" />
          <el-option label="6 小时内" :value="360" />
          <el-option label="24 小时内" :value="1440" />
          <el-option label="3 天内" :value="4320" />
          <el-option label="7 天内" :value="10080" />
        </el-select>
        <span class="pl-hint">应用关闭或电脑休眠错过的触发</span>
      </div>
      <p v-if="catchUp !== 'skip'" class="pl-hint pl-catchup-tip">
        恢复后按上面的窗口补跑，一次最多补 5 次，避免长时间停机后堆积执行。
      </p>

      <p v-if="lastState?.lastFiredAt" class="pl-hint pl-catchup-tip">
        上次调度处理：{{ fmtTime(lastState.lastFiredAt) }}
        <span v-if="lastState.lastCatchUp">· {{ lastState.lastCatchUp }}</span>
      </p>

      <p class="pl-hint pl-cron-echo">
        实际表达式：<code>{{ cron || '—' }}</code>
        <span v-if="mode !== 'custom'">（由上面的选项自动生成）</span>
      </p>
      <p v-if="mode === 'custom'" class="pl-hint">
        五段式：分 时 日 月 周。支持 <code>*</code>、<code>a-b</code>、<code>*/n</code>、<code>a-b/n</code> 与逗号列表，周字段 0/7 都是周日。
      </p>

      <div v-if="preview" class="pl-sched-preview">
        <p v-if="!preview.valid" class="pl-err">
          {{ preview.error ? friendlyError(preview.error) : '表达式无效' }}
        </p>
        <template v-else>
          <div class="pl-sched-preview-head">
            <span class="pl-hint">接下来 {{ preview.next?.length || 0 }} 次触发</span>
            <span v-if="preview.next?.length" class="pl-hint">首次：{{ relativeFire(preview.next[0]) }}</span>
          </div>
          <div class="pl-sched-next-list">
            <div v-for="(t, i) in preview.next" :key="t" class="pl-sched-next">
              <span class="pl-sched-next-i">{{ i + 1 }}</span>
              <span class="pl-sched-next-time">{{ fmtTime(t) }}</span>
              <span class="pl-sched-next-rel">{{ relativeFire(t) }}</span>
              <span class="pl-sched-next-wd">{{ weekdayOf(t) }}</span>
            </div>
          </div>
        </template>
      </div>

      <el-alert
        v-if="tampered"
        type="warning"
        :closable="false"
        show-icon
        title="定义在平台外被修改，请先确认改动再设置定时"
        style="margin-top: 8px"
      />
    </div>

    <template #footer>
      <el-button @click="emit('update:open', false)">取消</el-button>
      <el-button type="primary" :loading="saving" :disabled="enabled && !cron.trim()" @click="emit('save')">保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { WEEKDAYS, relativeFire, weekdayOf } from '../../utils/cronSchedule'
import { friendlyError } from '../../utils/errorMessage'

// 定时调度整体是一个「受控表单」：所有状态都在 usePipelineSchedule 里，
// 这里只负责渲染与把改动 emit 回去，不在组件内留第二份副本。
defineProps({
  // 表单字段不在这里声明：它们都走 defineModel，
  // 声明成 props 会与 defineModel 生成的名字撞车（vue/no-dupe-keys）
  open: { type: Boolean, default: false },
  preview: { type: Object, default: null },
  saving: { type: Boolean, default: false },
  lastState: { type: Object, default: null },
  tampered: { type: Boolean, default: false },
  fmtTime: { type: Function, required: true },
})

const emit = defineEmits([
  'update:open',
  'update:enabled',
  'update:cron',
  'update:tz',
  'update:catchUp',
  'update:catchUpWindow',
  'update:mode',
  'update:time',
  'update:weekdays',
  'update:monthDay',
  'update:interval',
  'update:intervalUnit',
  'interval-unit-change',
  'preview',
  'save',
])

// 表单字段全走 v-model，双向绑定由父层的 ref 承载
const enabled = defineModel('enabled', { type: Boolean, default: false })
const cron = defineModel('cron', { type: String, default: '' })
const tz = defineModel('tz', { type: String, default: '' })
const catchUp = defineModel('catchUp', { type: String, default: 'skip' })
const catchUpWindow = defineModel('catchUpWindow', { type: Number, default: 1440 })
const mode = defineModel('mode', { type: String, default: 'daily' })
const time = defineModel('time', { type: String, default: '03:00' })
const weekdays = defineModel('weekdays', { type: Array, default: () => [] })
const monthDay = defineModel('monthDay', { type: Number, default: 1 })
const interval = defineModel('interval', { type: Number, default: 30 })
const intervalUnit = defineModel('intervalUnit', { type: String, default: 'minute' })

// 组件名用于 devtools 与错误栈定位，避免只显示匿名组件
</script>

<style scoped>
.pl-sched {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.pl-sched-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.pl-sched-label {
  min-width: 48px;
  font-size: 12px;
  color: var(--app-text-secondary);
}
.pl-hint {
  font-size: 11.5px;
  color: var(--app-text-muted);
}
.pl-err {
  color: var(--danger);
}
.pl-catchup-tip {
  margin: 0;
  line-height: 1.5;
}
.pl-cron-echo {
  margin: 6px 0 0;
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}
.pl-cron-echo code {
  font-family: var(--app-font-mono, ui-monospace, monospace);
  font-size: 11.5px;
  padding: 1px 6px;
  border-radius: 4px;
  border: 1px solid var(--app-border);
  background: var(--app-inset-bg, rgba(127, 127, 127, 0.08));
}
.pl-sched-preview {
  border: 1px dashed var(--app-border);
  border-radius: 6px;
  padding: 8px 10px;
  font-size: 11.5px;
}
.pl-sched-preview-head {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
}
.pl-sched-next-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 200px;
  overflow: auto;
}
.pl-sched-next {
  display: grid;
  grid-template-columns: 22px 1fr auto auto;
  gap: 8px;
  align-items: baseline;
  font-size: 11.5px;
}
.pl-sched-next-i {
  color: var(--app-text-muted);
  font-family: var(--app-font-mono, ui-monospace, monospace);
}
.pl-sched-next-time {
  font-family: var(--app-font-mono, ui-monospace, monospace);
  color: var(--app-text);
}
.pl-sched-next-rel {
  color: var(--app-accent-color, var(--el-color-primary));
  font-weight: 600;
}
.pl-sched-next-wd {
  color: var(--app-text-muted);
}
</style>
