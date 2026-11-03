<template>
  <el-dialog
    :model-value="modelValue"
    width="520px"
    align-center
    :close-on-click-modal="false"
    title="确认运行"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div class="rd">
      <div class="rd-head">
        <el-icon :size="14" class="rd-icon"><VideoPlay /></el-icon>
        <span class="rd-name">{{ name || '未命名流水线' }}</span>
      </div>
      <p class="rd-tip">
        这条流水线有 <b>{{ rows.length }}</b> 个环境变量。下面改的值<b>只对本次运行生效</b>，
        不会写回流水线定义；需要长期修改请退出弹窗后在配置面板里改并保存。
      </p>

      <div class="rd-toolbar">
        <span class="rd-count">本次覆盖 <b>{{ changedCount }}</b> 项</span>
        <el-button v-if="changedCount" link size="small" @click="resetAll">全部还原</el-button>
      </div>

      <div class="rd-list">
        <div v-for="(r, i) in rows" :key="r.key" class="rd-item" :class="{ changed: r.value !== r.saved }">
          <div class="rd-item-head">
            <code class="rd-key">{{ r.key }}</code>
            <span v-if="r.value !== r.saved" class="rd-badge">本次修改</span>
            <span class="rd-spacer" />
            <el-button v-if="r.value !== r.saved" link size="small" @click="rows[i].value = r.saved">还原</el-button>
          </div>
          <el-input
            v-model="r.value"
            size="small"
            :placeholder="r.saved ? '' : '（当前为空）'"
            class="rd-input"
            @compositionstart="onCompositionStart"
            @compositionend="onCompositionEnd"
            @keydown.enter="onEnter"
          />
          <div v-if="r.saved" class="rd-saved">
            <span class="rd-saved-label">原值</span>
            <span class="rd-saved-val">{{ r.saved }}</span>
          </div>
          <div v-if="r.note" class="rd-note">{{ r.note }}</div>
          <div v-if="r.issue" class="rd-issue">{{ r.issue }}</div>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="rd-footer">
        <el-checkbox v-model="remember" size="small">记住本次输入，下次打开自动带出</el-checkbox>
        <span class="rd-spacer" />
        <el-button size="small" @click="$emit('update:modelValue', false)">取消</el-button>
        <el-button size="small" type="primary" :loading="loading" @click="confirm">运行</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { VideoPlay } from '@element-plus/icons-vue'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  name: { type: String, default: '' },
  // [{ key, value(保存值), note }]
  variables: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['update:modelValue', 'confirm'])

const rows = ref([])
// 记住的输入按流水线名+变量名暂存在模块作用域：弹窗重建、切页后仍能带出，
// 但不落盘也不写进流水线定义（变量可能含凭据占位符，避免持久化泄密）
const memory = new Map()
// 「记住」是用户偏好，同样放模块作用域，避免每次打开弹窗被重置成未勾选
const rememberPreferred = ref(false)
const remember = rememberPreferred

function buildRows() {
  rows.value = (props.variables || []).map((v) => {
    const saved = String(v.value ?? '')
    const key = String(v.key || '')
    // 记忆只在用户勾选过「记住」并提交后才会写入，因此这里直接取用即可
    const memo = memory.get(`${props.name}::${key}`)
    return { key, saved, value: memo === undefined ? saved : memo, note: v.note || '', issue: '' }
  })
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      composing.value = false
      compositionEndAt = 0
      buildRows()
    }
  },
  { immediate: true },
)

// 取消勾选时清掉已记住的输入，避免关掉开关后下次仍被带出
watch(remember, (on) => {
  if (!on) {
    rows.value.forEach((r) => {
      memory.delete(`${props.name}::${r.key}`)
    })
  }
})

const changedCount = computed(() => rows.value.filter((r) => r.value !== r.saved).length)

// 输入法组词状态：中文/日文等选词时的回车只用于确认候选，不能当成「运行」
const composing = ref(false)
let compositionEndAt = 0

function onCompositionStart() {
  composing.value = true
}

function onCompositionEnd() {
  composing.value = false
  // WebKit 在组词结束后才补发 keydown，这里留一个短窗口忽略这次回车
  compositionEndAt = Date.now()
}

function onEnter(ev) {
  if (composing.value || ev?.isComposing || ev?.keyCode === 229) return
  if (Date.now() - compositionEndAt < 150) return
  confirm()
}

function resetAll() {
  rows.value.forEach((r) => {
    r.value = r.saved
    // 已还原成定义值，记住的覆盖值也要一并丢掉，否则下次打开又会被带出来
    memory.delete(`${props.name}::${r.key}`)
  })
}

function confirm() {
  // 运行请求还在路上时忽略重复触发，避免连按回车提交两次
  if (props.loading) return
  // 简单拦截：变量值里出现半截凭据占位符时，执行阶段一定会报错，提前提示
  for (const r of rows.value) {
    r.issue = ''
    const v = String(r.value || '')
    if (!v.includes('{{vault:')) continue
    const rest = v.replace(/\{\{vault:[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)?\}\}/g, '')
    if (rest.includes('{{vault:')) {
      r.issue = '凭据占位符格式不对，应为 {{vault:id}} 或 {{vault:id.field}}'
      return
    }
  }
  if (rows.value.some((r) => r.issue)) return
  if (remember.value) {
    rows.value.forEach((r) => {
      if (r.value !== r.saved) memory.set(`${props.name}::${r.key}`, r.value)
    })
  }
  // 只回传真正改过的项；未改的沿用流水线定义，运行记录里也不会标记为覆盖
  const overrides = {}
  rows.value.forEach((r) => {
    if (r.value !== r.saved) overrides[r.key] = r.value
  })
  emit('confirm', overrides)
}
</script>

<style scoped>
.rd {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.rd-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--app-text);
}
.rd-icon {
  color: var(--app-accent-color);
}
.rd-tip {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--app-text-secondary);
}
.rd-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 11px;
  color: var(--app-text-muted);
}
.rd-count b {
  color: var(--app-accent-color);
}
.rd-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 46vh;
  overflow: auto;
  padding-right: 2px;
}
.rd-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 7px 9px;
  border: 1px solid var(--app-card-border);
  border-radius: 7px;
  background: var(--app-inset-bg);
}
.rd-item.changed {
  border-color: color-mix(in srgb, var(--app-accent-color) 45%, var(--app-border));
}
.rd-item-head {
  display: flex;
  align-items: center;
  gap: 6px;
}
.rd-key {
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 11.5px;
  font-weight: 600;
  color: var(--app-accent-color);
}
.rd-badge {
  font-size: 10px;
  font-weight: 600;
  padding: 0 5px;
  border-radius: 8px;
  color: var(--warning);
  background: color-mix(in srgb, #f59e0b 16%, transparent);
  border: 1px solid color-mix(in srgb, #f59e0b 40%, transparent);
}
.rd-spacer {
  flex: 1;
}
.rd-input :deep(input) {
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 11.5px;
}
.rd-saved {
  display: flex;
  gap: 6px;
  font-size: 10.5px;
  color: var(--app-text-muted);
}
.rd-saved-label {
  flex-shrink: 0;
}
.rd-saved-val {
  overflow-wrap: anywhere;
  opacity: 0.85;
}
.rd-note {
  font-size: 10.5px;
  line-height: 1.5;
  color: var(--app-text-muted);
}
.rd-issue {
  font-size: 10.5px;
  color: var(--danger);
}
.rd-footer {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
