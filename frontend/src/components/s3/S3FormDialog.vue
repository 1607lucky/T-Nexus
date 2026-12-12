<template>
  <el-dialog
    :model-value="open"
    :title="editing ? '编辑 S3 配置' : '新增 S3 配置'"
    width="620px"
    append-to-body
    destroy-on-close
    @update:model-value="(v) => emit('update:open', v)"
    @closed="emit('reset')"
  >
    <el-form label-position="top" size="small">
      <div class="s3-form-grid">
        <el-form-item label="别名" required>
          <el-input :model-value="form.alias" placeholder="唯一别名，流水线按它引用" @update:model-value="(v) => set('alias', v)" />
        </el-form-item>
        <el-form-item label="类型">
          <el-select :model-value="form.vendor" style="width:100%" @change="(v) => emit('vendor', v)">
            <el-option v-for="o in VENDOR_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="Endpoint" required class="s3-full-row">
          <el-input :model-value="form.endpoint" :placeholder="endpointPlaceholder" @update:model-value="(v) => set('endpoint', v)" />
        </el-form-item>
        <el-form-item label="Region">
          <span class="s3-label-help">
            <el-input :model-value="form.region" :placeholder="regionPlaceholder" @update:model-value="(v) => set('region', v)" />
            <HelpHint title="Region 说明">
              <p>留空即按 Endpoint 自动推断<template v-if="derivedRegion">，当前将使用 <code>{{ derivedRegion }}</code></template>。</p>
              <p>Region 参与 SigV4 签名，填错会报 SignatureDoesNotMatch。</p>
            </HelpHint>
          </span>
        </el-form-item>
        <el-form-item :label="form.bucketInEndpoint ? 'Bucket（可选）' : 'Bucket'" :required="!form.bucketInEndpoint">
          <span class="s3-label-help">
            <el-input
              :model-value="form.bucket"
              :placeholder="form.bucketInEndpoint ? '接入点已绑定桶，可不填' : '存储桶名称'"
              @update:model-value="(v) => set('bucket', v)"
            />
            <HelpHint v-if="accessPoint" title="接入点权限说明" :width="320">
              <p>接入点别名：<code>{{ accessPoint }}</code>。</p>
              <p>
                接入点需同时满足 RAM 授权、Bucket 授权策略的权限委派（<code>oss:DataAccessPointArn</code>）与接入点策略，缺一层都会报
                AccessDenied。
              </p>
            </HelpHint>
          </span>
        </el-form-item>
        <el-form-item label="AccessKeyId" required>
          <el-input :model-value="form.accessKeyId" placeholder="访问密钥 ID" @update:model-value="(v) => set('accessKeyId', v)" />
        </el-form-item>
        <el-form-item :label="form.hasSecretKey ? 'SecretKey（已保存）' : 'SecretKey'" :required="!form.hasSecretKey">
          <el-input
            :model-value="form.secretKey"
            type="password"
            show-password
            :placeholder="form.hasSecretKey ? '已保存' : '加密保存'"
            @update:model-value="(v) => set('secretKey', v)"
            @focus="emit('secret-focus')"
            @blur="emit('secret-blur')"
          />
        </el-form-item>
        <el-form-item class="s3-full-row">
          <template #label>
            <span class="s3-label-help-inline">
              地址风格
              <HelpHint title="寻址说明" :width="320">
                <p>MinIO 多用路径风格（<code>/bucket/key</code>）；AWS 与 OSS 标准域名用虚拟主机（<code>bucket.endpoint</code>）。</p>
                <p>勾选「Endpoint 已绑定 Bucket」时，地址风格不生效。</p>
              </HelpHint>
            </span>
          </template>
          <div class="s3-addr-block">
            <el-checkbox :model-value="form.bucketInEndpoint" @update:model-value="(v) => set('bucketInEndpoint', v)">
              Endpoint 已绑定 Bucket（OSS 接入点 / 自定义域名）
              <HelpHint title="接入点寻址说明" :width="320">
                <p>接入点域名（如 <code>*.oss-accesspoint.aliyuncs.com</code>）本身就指向某个桶，请求路径只拼对象键。</p>
                <p>勾选后不再拼接桶名，否则桶名会被当成对象键报 NoSuchKey。</p>
              </HelpHint>
            </el-checkbox>
            <el-radio-group :model-value="form.pathStyle" :disabled="form.bucketInEndpoint" @update:model-value="(v) => set('pathStyle', v)">
              <el-radio :label="true">路径风格（/bucket/key）</el-radio>
              <el-radio :label="false">虚拟主机（bucket.endpoint）</el-radio>
            </el-radio-group>
          </div>
        </el-form-item>
        <el-form-item label="使用 HTTPS">
          <el-switch
            :model-value="form.useSSL"
            active-text="HTTPS"
            inactive-text="HTTP"
            @update:model-value="(v) => set('useSSL', v)"
          />
        </el-form-item>
        <el-form-item label="备注" class="s3-full-row">
          <el-input :model-value="form.name" placeholder="用途说明，选填" @update:model-value="(v) => set('name', v)" />
        </el-form-item>
      </div>
    </el-form>
    <template #footer>
      <el-button
        size="small"
        :disabled="!form.alias || !form.endpoint"
        :loading="!!testingAlias && testingAlias === form.alias"
        @click="emit('test-form')"
      >测连</el-button>
      <el-button @click="emit('update:open', false)">取消</el-button>
      <el-button type="primary" :loading="saving" @click="emit('save')">保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
import HelpHint from '../ui/HelpHint.vue'
import { VENDOR_OPTIONS } from '../../utils/s3Storage'

// S3 配置对话框：字段与说明都在这里，Region / 接入点推断结果由页面传下来
//（推断是纯函数，不该在展示组件里再算一遍）。
defineProps({
  open: { type: Boolean, default: false },
  editing: { type: Boolean, default: false },
  form: { type: Object, required: true },
  saving: { type: Boolean, default: false },
  testingAlias: { type: String, default: '' },
  endpointPlaceholder: { type: String, default: '' },
  regionPlaceholder: { type: String, default: '' },
  derivedRegion: { type: String, default: '' },
  accessPoint: { type: String, default: '' },
})
const emit = defineEmits([
  'update:open',
  'reset',
  'set',
  'vendor',
  'save',
  'test-form',
  'secret-focus',
  'secret-blur',
])

/**
 * 回抛一个字段改动
 * @param {string} key 字段名
 * @param {*} value 新值
 */
function set(key, value) {
  emit('set', key, value)
}
</script>
