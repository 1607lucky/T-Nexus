<template>
  <div class="view-page">
    <header class="page-head">
      <div class="head-row">
        <div>
          <h2 class="hub-main-title">S3 存储</h2>
          <p class="page-desc">登记对象存储桶（阿里云 OSS / MinIO / AWS 等）；SecretKey 加密落盘，流水线按别名引用，永不回显明文</p>
        </div>
        <el-button type="primary" size="small" @click="openCreate">+ 新增 S3</el-button>
      </div>
    </header>
    <div class="page-scroll">
      <section class="app-card">
        <el-table :data="items" size="small" empty-text="暂无 S3 配置" @row-click="openEdit">
          <el-table-column prop="alias" label="别名" width="120" />
          <el-table-column prop="vendor" label="类型" width="80">
            <template #default="{ row }">{{ vendorLabel(row.vendor) }}</template>
          </el-table-column>
          <el-table-column prop="bucket" label="Bucket" width="160" />
          <el-table-column prop="endpoint" label="Endpoint" show-overflow-tooltip />
          <el-table-column prop="region" label="Region" width="130" />
          <el-table-column label="寻址" width="100">
            <template #default="{ row }">{{ addressingLabel(row) }}</template>
          </el-table-column>
          <el-table-column label="密钥" width="70">
            <template #default="{ row }">{{ row.hasSecretKey ? '已存' : '—' }}</template>
          </el-table-column>
          <el-table-column label="操作" width="186" fixed="right">
            <template #default="{ row }">
              <el-button
                link
                type="primary"
                :loading="testingAlias === row.alias"
                @click.stop="testRow(row.alias)"
              >测连</el-button>
              <el-button link type="primary" @click.stop="openLink(row)">链接</el-button>
              <el-button link type="danger" @click.stop="remove(row.alias)">删除</el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>
    </div>

    <el-dialog
      v-model="dialogOpen"
      :title="editing ? '编辑 S3 配置' : '新增 S3 配置'"
      width="620px"
      append-to-body
      destroy-on-close
      @closed="resetForm"
    >
      <el-form label-position="top" size="small">
        <div class="form-grid">
          <el-form-item label="别名" required>
            <el-input v-model="form.alias" placeholder="唯一别名，流水线按它引用" />
          </el-form-item>
          <el-form-item label="类型">
            <el-select v-model="form.vendor" style="width:100%" @change="applyVendorPreset">
              <el-option label="阿里云 OSS（S3 兼容）" value="aliyun" />
              <el-option label="AWS S3" value="aws" />
              <el-option label="MinIO" value="minio" />
              <el-option label="其他 S3 兼容" value="custom" />
            </el-select>
          </el-form-item>
          <el-form-item label="Endpoint" required class="full-row">
            <el-input v-model="form.endpoint" :placeholder="endpointPlaceholder" />
          </el-form-item>
          <el-form-item label="Region">
            <span class="label-help">
              <el-input v-model="form.region" :placeholder="regionPlaceholder" />
              <el-popover placement="left-start" trigger="click" :width="300" popper-class="pl-help-pop">
                <template #reference>
                  <button type="button" class="help-btn" title="Region 说明">?</button>
                </template>
                <div class="help-body">
                  <p>留空即按 Endpoint 自动推断<template v-if="derivedRegion">，当前将使用 <code>{{ derivedRegion }}</code></template>。</p>
                  <p>Region 参与 SigV4 签名，填错会报 SignatureDoesNotMatch。</p>
                </div>
              </el-popover>
            </span>
          </el-form-item>
          <el-form-item :label="form.bucketInEndpoint ? 'Bucket（可选）' : 'Bucket'" :required="!form.bucketInEndpoint">
            <span class="label-help">
              <el-input v-model="form.bucket" :placeholder="form.bucketInEndpoint ? '接入点已绑定桶，可不填' : '存储桶名称'" />
              <el-popover v-if="accessPointAlias" placement="left-start" trigger="click" :width="320" popper-class="pl-help-pop">
                <template #reference>
                  <button type="button" class="help-btn" title="接入点权限说明">?</button>
                </template>
                <div class="help-body">
                  <p>接入点别名：<code>{{ accessPointAlias }}</code>。</p>
                  <p>接入点需同时满足 RAM 授权、Bucket 授权策略的权限委派（<code>oss:DataAccessPointArn</code>）与接入点策略，缺一层都会报 AccessDenied。</p>
                </div>
              </el-popover>
            </span>
          </el-form-item>
          <el-form-item label="AccessKeyId" required>
            <el-input v-model="form.accessKeyId" placeholder="访问密钥 ID" />
          </el-form-item>
          <el-form-item :label="form.hasSecretKey ? 'SecretKey（已保存）' : 'SecretKey'" :required="!form.hasSecretKey">
            <el-input
              v-model="form.secretKey"
              type="password"
              show-password
              :placeholder="form.hasSecretKey ? '已保存' : '加密保存'"
              @focus="onSecretFocus(form, 'secretKey')"
              @blur="onSecretBlur(form, 'secretKey', form.hasSecretKey)"
            />
          </el-form-item>
          <el-form-item class="full-row">
            <template #label>
              <span class="label-help-inline">
                地址风格
                <el-popover placement="left-start" trigger="click" :width="320" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="help-btn" title="寻址说明">?</button>
                  </template>
                  <div class="help-body">
                    <p>MinIO 多用路径风格（<code>/bucket/key</code>）；AWS 与 OSS 标准域名用虚拟主机（<code>bucket.endpoint</code>）。</p>
                    <p>勾选「Endpoint 已绑定 Bucket」时，地址风格不生效。</p>
                  </div>
                </el-popover>
              </span>
            </template>
            <div class="addr-block">
              <el-checkbox v-model="form.bucketInEndpoint">
                Endpoint 已绑定 Bucket（OSS 接入点 / 自定义域名）
                <el-popover placement="left-start" trigger="click" :width="320" popper-class="pl-help-pop">
                  <template #reference>
                    <button type="button" class="help-btn" title="接入点寻址说明">?</button>
                  </template>
                  <div class="help-body">
                    <p>接入点域名（如 <code>*.oss-accesspoint.aliyuncs.com</code>）本身就指向某个桶，请求路径只拼对象键。</p>
                    <p>勾选后不再拼接桶名，否则桶名会被当成对象键报 NoSuchKey。</p>
                  </div>
                </el-popover>
              </el-checkbox>
              <el-radio-group v-model="form.pathStyle" :disabled="form.bucketInEndpoint">
                <el-radio :label="true">路径风格（/bucket/key）</el-radio>
                <el-radio :label="false">虚拟主机（bucket.endpoint）</el-radio>
              </el-radio-group>
            </div>
          </el-form-item>
          <el-form-item label="使用 HTTPS">
            <el-switch v-model="form.useSSL" active-text="HTTPS" inactive-text="HTTP" />
          </el-form-item>
          <el-form-item label="备注" class="full-row">
            <el-input v-model="form.name" placeholder="用途说明，选填" />
          </el-form-item>
        </div>
      </el-form>
      <template #footer>
        <el-button
          size="small"
          :disabled="!form.alias || !form.endpoint"
          :loading="!!testingAlias && testingAlias === form.alias"
          @click="testForm"
        >测连</el-button>
        <el-button @click="dialogOpen = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="linkOpen" title="生成临时访问链接" width="560px" append-to-body destroy-on-close>
      <el-form label-position="top" size="small">
        <el-form-item label="存储">
          <el-input :model-value="linkTarget" disabled />
        </el-form-item>
        <el-form-item label="对象键" required>
          <el-input v-model="linkForm.key" placeholder="例如 backups/app.tar.gz" @keyup.enter="generateLink" />
        </el-form-item>
        <div class="link-row">
          <el-form-item label="链接用途">
            <el-radio-group v-model="linkForm.method">
              <el-radio-button value="GET">下载</el-radio-button>
              <el-radio-button value="PUT">上传</el-radio-button>
              <el-radio-button value="HEAD">探测</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="有效期">
            <el-select v-model="linkForm.expires" style="width:140px">
              <el-option label="15 分钟" :value="900" />
              <el-option label="1 小时" :value="3600" />
              <el-option label="24 小时" :value="86400" />
              <el-option label="7 天" :value="604800" />
            </el-select>
          </el-form-item>
        </div>
        <el-alert
          type="warning"
          :closable="false"
          show-icon
          title="链接自带签名，有效期内任何拿到它的人都能直接访问；PUT 链接等于临时写权限，注意不要外传。"
        />
        <el-form-item v-if="linkResult" label="链接" style="margin-top:12px">
          <el-input :model-value="linkResult.url" type="textarea" :rows="3" readonly />
          <div class="link-actions">
            <el-button size="small" @click="copyLink">复制链接</el-button>
            <span class="link-expire">有效期至 {{ linkResult.expiresAt }}</span>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="linkOpen = false">关闭</el-button>
        <el-button type="primary" :loading="linkLoading" :disabled="!linkForm.key.trim()" @click="generateLink">生成链接</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { friendlyError } from '../utils/errorMessage'
import { displaySecret, secretForSave, onSecretFocus, onSecretBlur } from '../utils/secretMask'
import * as App from '@/api/app'

const props = defineProps({ active: { type: Boolean, default: false } })
const items = ref([])
const dialogOpen = ref(false)
const editing = ref(false)
const saving = ref(false)
const testingAlias = ref('')
const originalAlias = ref('')

// Endpoint 只填主机（可带协议），协议最终由 UseSSL 决定
const endpointPlaceholder = ref('例如 s3.oss-cn-hangzhou.aliyuncs.com 或 127.0.0.1:9000')
const regionPlaceholder = ref('留空自动推断，如 oss-cn-hangzhou')

// Region 参与 SigV4 签名，能推断就不让用户猜：与后端 deriveS3Region 保持同一套规则
const derivedRegion = computed(() => {
  const host = String(form.endpoint || '')
    .trim()
    .toLowerCase()
    .replace(/^[a-z]+:\/\//, '')
    .split('/')[0]
  if (!host) return ''
  const oss = host.match(/\boss-([a-z]{2}-[a-z]+(?:-[a-z]+)*(?:-\d+)?)\./)
  if (oss) return 'oss-' + oss[1]
  const aws = host.match(/\bs3[.-]([a-z]{2}-[a-z]+-\d+)\.amazonaws\.com/)
  if (aws) return aws[1]
  if (/^s3\.amazonaws\.com/.test(host)) return 'us-east-1'
  return ''
})

// OSS 接入点域名形如 <别名>.oss-<region>.oss-accesspoint.aliyuncs.com
const accessPointAlias = computed(() => {
  const host = String(form.endpoint || '')
    .trim()
    .toLowerCase()
    .replace(/^[a-z]+:\/\//, '')
    .split('/')[0]
  if (!host.endsWith('.oss-accesspoint.aliyuncs.com')) return ''
  return host.split('.')[0] || ''
})

// 寻址方式：接入点/自定义域名 > 路径风格 > 虚拟主机
function addressingLabel(row) {
  if (row?.bucketInEndpoint) return '接入点'
  return row?.pathStyle ? '路径' : '虚拟主机'
}

function vendorLabel(v) {  switch (v) {
    case 'aliyun':
      return '阿里云'
    case 'aws':
      return 'AWS'
    case 'minio':
      return 'MinIO'
    default:
      return '兼容'
  }
}

function blankForm() {
  return {
    alias: '',
    vendor: 'aliyun',
    endpoint: '',
    region: '',
    bucket: '',
    accessKeyId: '',
    secretKey: '',
    pathStyle: true,
    bucketInEndpoint: false,
    useSSL: true,
    name: '',
    hasSecretKey: false,
  }
}

const form = reactive(blankForm())

// 选择厂商时补默认地址风格；Region 不再预填固定值（由 Endpoint 自动推断），编辑已有配置时也不覆盖
function applyVendorPreset(vendor, applyDefaults = true) {
  if (vendor === 'aliyun') {
    // 阿里云必须用 S3 兼容域名，原生 OSS 接口不支持 AWS 签名
    if (applyDefaults) form.pathStyle = false
    endpointPlaceholder.value = '例如 s3.oss-cn-hangzhou.aliyuncs.com（S3 兼容域名）'
    regionPlaceholder.value = '留空自动推断，如 oss-cn-hangzhou'
  } else if (vendor === 'aws') {
    if (applyDefaults) form.pathStyle = false
    endpointPlaceholder.value = '例如 s3.us-east-1.amazonaws.com'
    regionPlaceholder.value = '留空自动推断，如 us-east-1'
  } else if (vendor === 'minio') {
    if (applyDefaults) form.pathStyle = true
    endpointPlaceholder.value = '例如 127.0.0.1:9000'
    regionPlaceholder.value = 'MinIO 可留空，默认 us-east-1'
  } else {
    endpointPlaceholder.value = '例如 s3.example.com；OSS 接入点填 *.oss-accesspoint.aliyuncs.com'
    regionPlaceholder.value = '留空自动推断，推断不出时按 us-east-1'
  }
}

// 接入点域名自动切到「Endpoint 已绑定 Bucket」寻址，避免桶名被当成对象键
watch(() => form.endpoint, (v) => {
  if (String(v || '').toLowerCase().includes('.oss-accesspoint.aliyuncs.com')) form.bucketInEndpoint = true
})

async function load() {
  items.value = (await App.ListS3Storages()) || []
}

function resetForm() {
  Object.assign(form, blankForm())
  editing.value = false
  originalAlias.value = ''
  endpointPlaceholder.value = '例如 s3.oss-cn-hangzhou.aliyuncs.com 或 127.0.0.1:9000'
  regionPlaceholder.value = '留空自动推断，如 oss-cn-hangzhou'
}

function openCreate() {
  resetForm()
  applyVendorPreset(form.vendor)
  dialogOpen.value = true
}

function openEdit(row) {
  const hasSecretKey = !!row.hasSecretKey
  Object.assign(form, blankForm(), {
    alias: row.alias || '',
    vendor: row.vendor || 'custom',
    endpoint: row.endpoint || '',
    region: row.region || '',
    bucket: row.bucket || '',
    accessKeyId: row.accessKeyId || '',
    secretKey: displaySecret(hasSecretKey),
    pathStyle: !!row.pathStyle,
    bucketInEndpoint: !!row.bucketInEndpoint,
    useSSL: row.useSSL !== false,
    name: row.name || '',
    hasSecretKey,
  })
  applyVendorPreset(form.vendor, false)
  editing.value = true
  originalAlias.value = row.alias || ''
  dialogOpen.value = true
}

function payload() {
  return {
    alias: form.alias.trim(),
    previousAlias: editing.value ? originalAlias.value : '',
    vendor: form.vendor,
    endpoint: form.endpoint.trim(),
    region: form.region.trim(),
    bucket: form.bucket.trim(),
    accessKeyId: form.accessKeyId.trim(),
    secretKey: secretForSave(form.secretKey),
    pathStyle: !!form.pathStyle,
    bucketInEndpoint: !!form.bucketInEndpoint,
    useSSL: !!form.useSSL,
    name: form.name.trim(),
  }
}

// 必填校验：Endpoint 已绑定桶时 Bucket 可不填
function validateForm() {
  if (!form.alias.trim() || !form.endpoint.trim() || !form.accessKeyId.trim()) {
    return '请填写别名、Endpoint 与 AccessKeyId'
  }
  if (!form.bucketInEndpoint && !form.bucket.trim()) {
    return '请填写 Bucket，或勾选「Endpoint 已绑定 Bucket」'
  }
  if (!form.hasSecretKey && !secretForSave(form.secretKey)) {
    return '请填写 SecretKey'
  }
  return ''
}

async function save() {
  const issue = validateForm()
  if (issue) {
    ElMessage.warning(issue)
    return
  }
  saving.value = true
  try {
    await App.SaveS3Storage(payload())
    dialogOpen.value = false
    await load()
    ElMessage.success('已保存')
  } catch (e) {
    ElMessage.error(friendlyError(e, '保存失败'))
  } finally {
    saving.value = false
  }
}

// 弹窗内测连：先保存再探测，避免测到旧配置
async function testForm() {
  const issue = validateForm()
  if (issue) {
    ElMessage.warning(issue)
    return
  }
  const alias = form.alias.trim()
  testingAlias.value = alias
  try {
    await App.SaveS3Storage(payload())
    editing.value = true
    originalAlias.value = alias
    form.hasSecretKey = true
    form.secretKey = displaySecret(true)
    await load()
    await testRow(alias)
  } catch (e) {
    ElMessage.error(friendlyError(e, '测连失败'))
    testingAlias.value = ''
  }
}

// 测连成功后若后端发现 Endpoint 已绑定桶，自动改配置，避免流水线执行时仍拼桶名
async function applyBucketInEndpoint(alias) {
  const row = items.value.find((x) => x.alias === alias)
  if (!row) return false
  try {
    await App.SaveS3Storage({
      alias: row.alias,
      previousAlias: row.alias,
      vendor: row.vendor,
      endpoint: row.endpoint,
      region: row.region,
      bucket: row.bucket,
      accessKeyId: row.accessKeyId,
      secretKey: '',
      pathStyle: !!row.pathStyle,
      bucketInEndpoint: true,
      useSSL: row.useSSL !== false,
      name: row.name || '',
    })
    form.bucketInEndpoint = true
    await load()
    return true
  } catch (e) {
    ElMessage.error(friendlyError(e, '自动切换接入点寻址失败'))
    return false
  }
}

async function testRow(alias) {
  testingAlias.value = alias
  try {
    const res = await App.TestS3Storage(alias)
    if (res?.ok === false) {
      // 带上实际请求方式与错误码，便于判断是签名、寻址还是账号权限问题
      const meta = [
        res?.status ? `HTTP ${res.status}` : '',
        res?.code ? `Code=${res.code}` : '',
        res?.ec ? `EC=${res.ec}` : '',
        res?.region ? `Region=${res.region}${res.regionDerived ? '（推断）' : ''}` : '',
        res?.addressing ? `寻址：${res.addressing}` : '',
      ].filter(Boolean).join(' · ')
      ElMessage.error({
        message: `${friendlyError(res?.error, '测连失败')}${meta ? `\n${meta}` : ''}`,
        duration: 12000,
        showClose: true,
      })
      return
    }
    if (res?.switched) {
      await applyBucketInEndpoint(alias)
      ElMessage.success({
        message: res?.hint || '已自动切换为接入点寻址并保存',
        duration: 6000,
      })
      return
    }
    if (res?.hint) {
      ElMessage.warning({ message: res.hint, duration: 8000, showClose: true })
    }
    ElMessage.success(`连接成功 · ${res?.bucket || ''}（${res?.costMs || 0} ms）`)
  } catch (e) {
    ElMessage.error(friendlyError(e, '测连失败'))
  } finally {
    testingAlias.value = ''
  }
}

async function remove(alias) {
  try {
    await ElMessageBox.confirm(`删除 S3 配置「${alias}」？引用它的流水线任务将无法运行。`, '确认删除', { type: 'warning' })
  } catch {
    return
  }
  try {
    await App.DeleteS3Storage(alias)
    await load()
  } catch (e) {
    ElMessage.error(friendlyError(e, '删除失败'))
  }
}

// 预签名：只签 URL，不读写对象内容；PUT 链接等于临时写权限
const linkOpen = ref(false)
const linkLoading = ref(false)
const linkTarget = ref('')
const linkResult = ref(null)
const linkForm = reactive({ key: '', method: 'GET', expires: 900 })

function openLink(row) {
  linkTarget.value = row.alias
  linkForm.key = ''
  linkForm.method = 'GET'
  linkForm.expires = 900
  linkResult.value = null
  linkOpen.value = true
}

async function generateLink() {
  const key = linkForm.key.trim()
  if (!key) return
  linkLoading.value = true
  try {
    linkResult.value = await App.PresignS3URL(linkTarget.value, key, linkForm.method, Number(linkForm.expires) || 900)
  } catch (e) {
    ElMessage.error(friendlyError(e, '生成链接失败'))
  } finally {
    linkLoading.value = false
  }
}

async function copyLink() {
  const url = linkResult.value?.url || ''
  if (!url) return
  try {
    await navigator.clipboard.writeText(url)
    ElMessage.success('链接已复制')
  } catch {
    ElMessage.warning('复制失败，请手动选择')
  }
}

watch(() => props.active, (v) => { if (v) load() }, { immediate: true })
</script>

<style scoped>
.link-row { display: flex; gap: 16px; flex-wrap: wrap; }
.link-actions { display: flex; align-items: center; gap: 10px; margin-top: 6px; }
.link-expire { font-size: 12px; color: var(--app-text-secondary); }
.view-page { height: 100%; display: flex; flex-direction: column; min-height: 0; background: transparent; color: var(--app-text); }
.page-scroll { flex: 1; overflow: auto; padding: var(--app-space-panel-body); }
.form-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 4px 12px; }
.form-grid :deep(.full-row) { grid-column: 1 / -1; }
/* 说明默认收起：点「?」才展开，避免新增表单被一堆解释性文字撑满 */
.label-help {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
}
.label-help :deep(.el-input) { flex: 1; }
.label-help-inline {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.help-btn {
  width: 15px;
  height: 15px;
  padding: 0;
  flex-shrink: 0;
  border: 1px solid var(--app-border);
  border-radius: 50%;
  background: transparent;
  color: var(--app-text-muted);
  font-size: 10px;
  line-height: 1;
  cursor: pointer;
}
.help-btn:hover {
  color: var(--app-accent-color);
  border-color: var(--app-accent-color);
}
.help-body {
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--app-text-secondary);
}
.help-body p { margin: 0 0 7px; }
.help-body p:last-child { margin-bottom: 0; }
.help-body code {
  background: var(--app-inset-bg);
  padding: 0 3px;
  border-radius: 3px;
  font-size: 11px;
}
.addr-block { display: flex; flex-direction: column; gap: 4px; width: 100%; }
.addr-block code {
  font-family: var(--app-font-mono, ui-monospace, Menlo, monospace);
  font-size: 11.5px;
  background: var(--app-inset-bg);
  padding: 0 3px;
  border-radius: 3px;
}
@media (max-width: 640px) {
  .form-grid { grid-template-columns: 1fr; }
}
</style>
