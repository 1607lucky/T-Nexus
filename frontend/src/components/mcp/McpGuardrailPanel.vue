<template>
  <section class="app-card">
    <h3 class="block-label">AI 全局策略</h3>
    <div class="setting-item">
      <div class="setting-head">
        <span class="setting-label">策略模式</span>
        <div class="setting-control">
          <el-select :model-value="settings.aiMode" size="small" style="width:280px" @change="(v) => set('aiMode', v)">
            <el-option label="normal 正常" value="normal" />
            <el-option label="armed 限时放行只读（改动仍审批）" value="armed" />
            <el-option label="emergency 紧急停止" value="emergency" />
          </el-select>
        </div>
      </div>
      <p class="setting-desc">normal 正常；armed 只放宽只读工具，改动仍逐次审批；emergency 拒绝全部调用。</p>
    </div>
    <div class="setting-item">
      <div class="setting-head">
        <span class="setting-label">紧急停止</span>
        <div class="setting-control">
          <el-switch :model-value="settings.emergencyStop" @update:model-value="(v) => set('emergencyStop', v)" />
        </div>
      </div>
      <p class="setting-desc">立即切断所有 MCP 工具调用（含只读），直到手动关闭。</p>
    </div>
    <div class="setting-item">
      <div class="setting-head">
        <span class="setting-label">审批超时</span>
        <div class="setting-control">
          <el-input-number
            :model-value="settings.approvalTimeoutSecs"
            :min="30"
            :max="3600"
            :step="30"
            size="small"
            controls-position="right"
            @change="(v) => set('approvalTimeoutSecs', v)"
          />
          <span class="unit">秒</span>
        </div>
      </div>
      <p class="setting-desc">审批无人处理时按拒绝计算，默认 300 秒。</p>
    </div>
  </section>

  <section class="app-card">
    <h3 class="block-label">调用限制</h3>
    <div class="setting-item">
      <div class="setting-head">
        <span class="setting-label">每分钟上限</span>
        <div class="setting-control">
          <el-input-number
            :model-value="settings.rateLimitPerMin"
            :min="0"
            :max="6000"
            :step="10"
            size="small"
            controls-position="right"
            @change="(v) => set('rateLimitPerMin', v)"
          />
          <span class="unit">次 / Token</span>
        </div>
      </div>
      <p class="setting-desc">0 表示不限；超限调用直接拒绝，并记入审计。</p>
    </div>
    <div class="setting-item">
      <div class="setting-head">
        <span class="setting-label">每日配额</span>
        <div class="setting-control">
          <el-input-number
            :model-value="settings.dailyCallQuota"
            :min="0"
            :max="1000000"
            :step="100"
            size="small"
            controls-position="right"
            @change="(v) => set('dailyCallQuota', v)"
          />
          <span class="unit">次 / Token</span>
        </div>
      </div>
      <p class="setting-desc">0 表示不限；按自然日重置，看板里的「今日」用量与这里同源。</p>
    </div>
    <div class="setting-item">
      <div class="setting-head">
        <span class="setting-label">同类审批免问</span>
        <div class="setting-control">
          <el-input-number
            :model-value="settings.approvalRememberMins"
            :min="0"
            :max="240"
            :step="5"
            size="small"
            controls-position="right"
            @change="(v) => set('approvalRememberMins', v)"
          />
          <span class="unit">分钟</span>
        </div>
      </div>
      <p class="setting-desc">
        批准后有效期内，工具、目标与操作内容完全相同的调用免问；0 表示逐次审批。sudo、无 WHERE 的 DML 与流水线不记忆。
      </p>
    </div>
    <div class="setting-item">
      <div class="setting-head">
        <span class="setting-label">流水线并发上限</span>
        <div class="setting-control">
          <el-input-number
            :model-value="settings.pipelineMaxConcurrent"
            :min="1"
            :max="20"
            size="small"
            controls-position="right"
            @change="(v) => set('pipelineMaxConcurrent', v)"
          />
          <span class="unit">条</span>
        </div>
      </div>
      <p class="setting-desc">同时运行的流水线数量上限；同一条流水线始终互斥，不会并发堆叠。</p>
    </div>
    <div class="setting-item">
      <div class="setting-head">
        <span class="setting-label">脱敏捕获保留</span>
        <div class="setting-control">
          <el-input-number
            :model-value="settings.redactionTTLDays"
            :min="1"
            :max="365"
            :step="1"
            size="small"
            controls-position="right"
            @change="(v) => set('redactionTTLDays', v)"
          />
          <span class="unit">天</span>
        </div>
      </div>
      <p class="setting-desc">出口脱敏命中后加密保留天数，到期清空明文；可在凭据库「出口脱敏捕获」里提前清理。</p>
    </div>
  </section>
</template>

<script setup>
// 策略与配额：六个数值 / 开关项。改动一律回抛字段补丁，保存时机由页面统一决定
//（一次设置变更就整体写回，避免逐字段请求）。
defineProps({
  settings: { type: Object, required: true },
})
const emit = defineEmits(['set'])

/**
 * 回抛单个字段改动
 * @param {string} key 字段名
 * @param {*} value 新值
 */
function set(key, value) {
  emit('set', key, value)
}
</script>
