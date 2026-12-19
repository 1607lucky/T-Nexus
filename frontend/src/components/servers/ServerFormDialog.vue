<template>
  <el-dialog
    :model-value="open"
    :title="editing ? '编辑服务器' : '新增服务器'"
    width="620px"
    append-to-body
    destroy-on-close
    @update:model-value="(v) => emit('update:open', v)"
    @closed="emit('reset')"
  >
    <el-form label-position="top" size="small">
      <div class="srv-form-grid">
        <el-form-item label="别名" required>
          <el-input :model-value="form.alias" placeholder="唯一别名，可修改" @update:model-value="(v) => set('alias', v)" />
        </el-form-item>
        <el-form-item label="主机" required>
          <el-input :model-value="form.host" placeholder="IP 或域名" @update:model-value="(v) => set('host', v)" />
        </el-form-item>
        <el-form-item label="端口">
          <el-input-number
            :model-value="form.port"
            :min="1"
            :max="65535"
            controls-position="right"
            style="width:100%"
            @change="(v) => set('port', v)"
          />
        </el-form-item>
        <el-form-item label="用户" required>
          <el-input :model-value="form.user" @update:model-value="(v) => set('user', v)" />
        </el-form-item>
        <el-form-item :label="form.hasPassword ? '密码（已保存）' : '密码'">
          <el-input
            :model-value="form.password"
            type="password"
            show-password
            :placeholder="form.hasPassword ? '已保存' : ''"
            @update:model-value="(v) => set('password', v)"
            @focus="emit('secret-focus', 'password')"
            @blur="emit('secret-blur', 'password')"
          />
        </el-form-item>
        <el-form-item label="私钥路径" class="srv-full-row">
          <div class="srv-path-pick">
            <el-input :model-value="form.keyFile" placeholder="可选，选择私钥文件" readonly />
            <el-button size="small" @click="emit('pick-key')">选择</el-button>
            <el-button v-if="form.keyFile" size="small" text @click="set('keyFile', '')">清除</el-button>
          </div>
        </el-form-item>
        <el-form-item :label="form.hasKeyPassphrase ? '私钥口令（已保存）' : '私钥口令'">
          <el-input
            :model-value="form.keyPassphrase"
            type="password"
            show-password
            :placeholder="form.hasKeyPassphrase ? '已保存' : '可选'"
            @update:model-value="(v) => set('keyPassphrase', v)"
            @focus="emit('secret-focus', 'keyPassphrase')"
            @blur="emit('secret-blur', 'keyPassphrase')"
          />
        </el-form-item>
        <el-form-item label="AI 策略">
          <el-select :model-value="form.aiPolicy" style="width:100%" @change="(v) => set('aiPolicy', v)">
            <el-option v-for="p in policies" :key="p.value" :label="p.label" :value="p.value" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="form.aiPolicy === 'allowlist'" label="AI 白名单" class="srv-full-row">
          <el-input
            :model-value="form.aiAllowlistText"
            type="textarea"
            :rows="3"
            placeholder="每行一条命令前缀或正则；只读命中才 auto，改动仍审批"
            @update:model-value="(v) => set('aiAllowlistText', v)"
          />
        </el-form-item>
        <el-form-item label="sudo">
          <el-switch
            :model-value="form.aiAllowSudo"
            active-text="允许"
            inactive-text="禁止"
            @update:model-value="(v) => set('aiAllowSudo', v)"
          />
        </el-form-item>

        <el-form-item label="跳板机（可选）" class="srv-full-row">
          <el-select
            :model-value="form.jumpHost"
            clearable
            filterable
            placeholder="直连（不经跳板机）"
            style="width:100%"
            @change="(v) => set('jumpHost', v || '')"
          >
            <el-option
              v-for="s in jumpCandidates"
              :key="s.alias"
              :label="`${s.alias} (${s.host})`"
              :value="s.alias"
            />
          </el-select>
        </el-form-item>

        <el-form-item label="出站代理" class="srv-full-row">
          <el-select :model-value="form.proxyMode" style="width:100%" @change="(v) => set('proxyMode', v)">
            <el-option label="直连" value="none" />
            <el-option label="HTTP / SOCKS" value="manual" />
          </el-select>
        </el-form-item>
        <template v-if="form.proxyMode === 'manual'">
          <el-form-item label="代理类型">
            <el-select :model-value="form.proxyType" style="width:100%" @change="(v) => set('proxyType', v)">
              <el-option label="HTTP" value="http" />
              <el-option label="SOCKS5" value="socks" />
            </el-select>
          </el-form-item>
          <el-form-item label="代理主机" required>
            <el-input :model-value="form.proxyHost" placeholder="127.0.0.1" @update:model-value="(v) => set('proxyHost', v)" />
          </el-form-item>
          <el-form-item label="代理端口" required>
            <el-input-number
              :model-value="form.proxyPort"
              :min="1"
              :max="65535"
              controls-position="right"
              style="width:100%"
              @change="(v) => set('proxyPort', v)"
            />
          </el-form-item>
          <el-form-item label="代理用户">
            <el-input :model-value="form.proxyUser" placeholder="可选" @update:model-value="(v) => set('proxyUser', v)" />
          </el-form-item>
          <el-form-item :label="form.proxyHasPassword ? '代理密码（已保存）' : '代理密码'">
            <el-input
              :model-value="form.proxyPassword"
              type="password"
              show-password
              :placeholder="form.proxyHasPassword ? '已保存' : '可选'"
              @update:model-value="(v) => set('proxyPassword', v)"
              @focus="emit('secret-focus', 'proxyPassword')"
              @blur="emit('secret-blur', 'proxyPassword')"
            />
          </el-form-item>
        </template>
      </div>
    </el-form>
    <template #footer>
      <el-button size="small" :disabled="form.proxyMode !== 'manual'" :loading="proxyTesting" @click="emit('test-proxy')">
        测代理
      </el-button>
      <el-button
        size="small"
        :disabled="!form.alias"
        :loading="!!testingAlias && testingAlias === form.alias"
        @click="emit('test-conn')"
      >测连</el-button>
      <el-button @click="emit('update:open', false)">取消</el-button>
      <el-button type="primary" :loading="saving" @click="emit('save')">保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import { computed } from 'vue'
import { POLICY_OPTIONS } from '../../utils/serverForm'

// 服务器编辑对话框：字段多但都是「值 + 回抛」，不持状态。
// 密文框只回抛 focus/blur，掩码的抹除与恢复仍由调用方用 secretMask 处理。
const props = defineProps({
  open: { type: Boolean, default: false },
  editing: { type: Boolean, default: false },
  form: { type: Object, required: true },
  servers: { type: Array, default: () => [] },
  saving: { type: Boolean, default: false },
  proxyTesting: { type: Boolean, default: false },
  testingAlias: { type: String, default: '' },
})

const jumpCandidates = computed(() =>
  (props.servers || []).filter((s) => s.alias && s.alias !== props.form.alias),
)
const emit = defineEmits([
  'update:open',
  'reset',
  'set',
  'save',
  'test-proxy',
  'test-conn',
  'pick-key',
  'secret-focus',
  'secret-blur',
])

const policies = POLICY_OPTIONS

/**
 * 回抛一个字段改动
 * @param {string} key 字段名
 * @param {*} value 新值
 */
function set(key, value) {
  emit('set', key, value)
}
</script>

