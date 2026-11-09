<template>
  <teleport to="body">
    <div v-if="open" class="cmdk-mask" @click.self="close">
      <div class="cmdk" role="dialog" aria-label="命令面板">
        <el-input
          ref="inputRef"
          v-model="query"
          size="large"
          clearable
          placeholder="搜索页面、流水线、服务器、审批…"
          @keydown.esc.prevent="close"
          @keydown.enter.prevent="pick(filtered[0])"
          @keydown.down.prevent="move(1)"
          @keydown.up.prevent="move(-1)"
        />
        <ul class="cmdk-list">
          <li
            v-for="(it, i) in filtered"
            :key="it.id"
            :class="{ on: i === idx }"
            @mouseenter="idx = i"
            @click="pick(it)"
          >
            <span class="cmdk-kind">{{ kindLabel(it.kind) }}</span>
            <span class="cmdk-label">{{ it.label }}</span>
            <span v-if="it.hint" class="cmdk-hint">{{ it.hint }}</span>
          </li>
          <li v-if="!filtered.length" class="cmdk-empty">无匹配项</li>
        </ul>
        <div class="cmdk-foot">⌘/Ctrl+K 打开 · Esc 关闭 · Enter 进入</div>
      </div>
    </div>
  </teleport>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import * as App from '@/api/app'

const emit = defineEmits(['navigate', 'action'])
const open = ref(false)
const query = ref('')
const items = ref([])
const idx = ref(0)
const inputRef = ref(null)

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  const list = items.value || []
  if (!q) return list.slice(0, 40)
  return list.filter((it) => {
    const hay = `${it.label || ''} ${it.hint || ''} ${it.kind || ''} ${it.view || ''}`.toLowerCase()
    return hay.includes(q)
  }).slice(0, 40)
})

watch(filtered, () => { idx.value = 0 })

function kindLabel(k) {
  return ({
    view: '页面', pipeline: '流水线', server: '服务器', database: '数据库',
    approval: '审批', action: '动作',
  })[k] || k
}

async function loadItems() {
  try {
    items.value = (await App.CommandPaletteItems()) || []
  } catch {
    items.value = []
  }
}

async function show() {
  open.value = true
  query.value = ''
  idx.value = 0
  await loadItems()
  await nextTick()
  inputRef.value?.focus?.()
}

function close() {
  open.value = false
}

function move(delta) {
  const n = filtered.value.length
  if (!n) return
  idx.value = (idx.value + delta + n) % n
}

function pick(it) {
  if (!it) return
  close()
  if (it.kind === 'action') {
    emit('action', it)
    return
  }
  emit('navigate', { view: it.view, targetId: it.targetId, kind: it.kind })
}

function onGlobalKey(e) {
  if (e.isComposing || e.keyCode === 229) return
  const meta = e.metaKey || e.ctrlKey
  if (meta && (e.key === 'k' || e.key === 'K')) {
    e.preventDefault()
    if (open.value) close()
    else show()
  }
}

onMounted(() => window.addEventListener('keydown', onGlobalKey))
onUnmounted(() => window.removeEventListener('keydown', onGlobalKey))

defineExpose({ show, close })
</script>

<style scoped>
.cmdk-mask {
  position: fixed; inset: 0; z-index: 4000;
  background: color-mix(in oklch, #000 35%, transparent);
  display: flex; justify-content: center; padding-top: min(18vh, 140px);
}
.cmdk {
  width: min(560px, 92vw); max-height: min(70vh, 520px);
  background: var(--app-panel-bg, #fff);
  border: 1px solid var(--app-border);
  border-radius: 12px;
  box-shadow: 0 18px 48px rgba(0,0,0,.18);
  display: flex; flex-direction: column; overflow: hidden;
  padding: 12px;
}
.cmdk-list {
  list-style: none; margin: 10px 0 0; padding: 0;
  overflow: auto; flex: 1; min-height: 120px;
}
.cmdk-list li {
  display: flex; align-items: center; gap: 10px;
  padding: 8px 10px; border-radius: 8px; cursor: pointer;
  font-size: 13px;
}
.cmdk-list li.on, .cmdk-list li:hover {
  background: color-mix(in oklch, var(--accent) 12%, transparent);
}
.cmdk-kind {
  flex-shrink: 0; font-size: 11px; color: var(--app-text-muted);
  min-width: 48px;
}
.cmdk-label { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cmdk-hint { color: var(--app-text-muted); font-size: 12px; max-width: 40%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cmdk-empty { color: var(--app-text-muted); justify-content: center; cursor: default; }
.cmdk-empty:hover { background: transparent; }
.cmdk-foot {
  margin-top: 8px; padding-top: 8px; border-top: 1px solid var(--app-border);
  font-size: 11px; color: var(--app-text-muted);
}
</style>
