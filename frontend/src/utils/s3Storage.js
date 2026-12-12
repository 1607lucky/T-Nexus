// S3 存储页的纯逻辑：厂商标签、寻址方式、Region / 接入点推断、表单初值、
// 载荷拼装与必填校验。
// Region 推断必须和后端 deriveS3Region 用同一套规则，写在模板或事件里就无法单测，
// 这里集中一份并覆盖各域名形态。

/** 厂商类型选项 */
export const VENDOR_OPTIONS = [
  { value: 'aliyun', label: '阿里云 OSS（S3 兼容）' },
  { value: 'aws', label: 'AWS S3' },
  { value: 'minio', label: 'MinIO' },
  { value: 'custom', label: '其他 S3 兼容' },
]

/** 各厂商的 Endpoint / Region 输入提示与默认寻址风格 */
const VENDOR_PRESETS = {
  aliyun: {
    pathStyle: false,
    endpointPlaceholder: '例如 s3.oss-cn-hangzhou.aliyuncs.com（S3 兼容域名）',
    regionPlaceholder: '留空自动推断，如 oss-cn-hangzhou',
  },
  aws: {
    pathStyle: false,
    endpointPlaceholder: '例如 s3.us-east-1.amazonaws.com',
    regionPlaceholder: '留空自动推断，如 us-east-1',
  },
  minio: {
    pathStyle: true,
    endpointPlaceholder: '例如 127.0.0.1:9000',
    regionPlaceholder: 'MinIO 可留空，默认 us-east-1',
  },
  custom: {
    endpointPlaceholder: '例如 s3.example.com；OSS 接入点填 *.oss-accesspoint.aliyuncs.com',
    regionPlaceholder: '留空自动推断，推断不出时按 us-east-1',
  },
}

/** 默认输入提示（未选厂商时的初值） */
export const DEFAULT_ENDPOINT_PLACEHOLDER = '例如 s3.oss-cn-hangzhou.aliyuncs.com 或 127.0.0.1:9000'
export const DEFAULT_REGION_PLACEHOLDER = '留空自动推断，如 oss-cn-hangzhou'

/**
 * 厂商短标签
 * @param {string} vendor 厂商值
 * @returns {string}
 */
export function vendorLabel(vendor) {
  switch (vendor) {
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

/**
 * 表格里的寻址方式：接入点 > 路径风格 > 虚拟主机
 * @param {{bucketInEndpoint?: boolean, pathStyle?: boolean}} row 行数据
 * @returns {string}
 */
export function addressingLabel(row) {
  if (row?.bucketInEndpoint) return '接入点'
  return row?.pathStyle ? '路径' : '虚拟主机'
}

/**
 * 取 Endpoint 的主机部分（去协议、去路径、转小写）
 * @param {string} endpoint Endpoint
 * @returns {string}
 */
export function endpointHost(endpoint) {
  return String(endpoint || '')
    .trim()
    .toLowerCase()
    .replace(/^[a-z]+:\/\//, '')
    .split('/')[0]
}

/**
 * 从 Endpoint 推断 Region，推断不出返回空串（由用户或后端兜底）。
 * 与后端 deriveS3Region 同一套规则：OSS 兼容域名、AWS 区域域名、AWS 全球端点。
 * @param {string} endpoint Endpoint
 * @returns {string}
 */
export function derivedRegion(endpoint) {
  const host = endpointHost(endpoint)
  if (!host) return ''
  const oss = host.match(/\boss-([a-z]{2}-[a-z]+(?:-[a-z]+)*(?:-\d+)?)\./)
  if (oss) return 'oss-' + oss[1]
  const aws = host.match(/\bs3[.-]([a-z]{2}-[a-z]+-\d+)\.amazonaws\.com/)
  if (aws) return aws[1]
  if (/^s3\.amazonaws\.com/.test(host)) return 'us-east-1'
  return ''
}

/**
 * OSS 接入点别名：域名形如 <别名>.oss-<region>.oss-accesspoint.aliyuncs.com
 * @param {string} endpoint Endpoint
 * @returns {string} 非接入点域名返回空串
 */
export function accessPointAlias(endpoint) {
  const host = endpointHost(endpoint)
  if (!host.endsWith('.oss-accesspoint.aliyuncs.com')) return ''
  return host.split('.')[0] || ''
}

/**
 * Endpoint 是否指向 OSS 接入点（需要切到「已绑定 Bucket」寻址）
 * @param {string} endpoint Endpoint
 * @returns {boolean}
 */
export function isAccessPointEndpoint(endpoint) {
  return endpointHost(endpoint).includes('.oss-accesspoint.aliyuncs.com')
}

/**
 * 取厂商预设
 * @param {string} vendor 厂商值
 * @returns {{pathStyle?: boolean, endpointPlaceholder: string, regionPlaceholder: string}}
 */
export function vendorPreset(vendor) {
  return VENDOR_PRESETS[vendor] || VENDOR_PRESETS.custom
}

/** 表单初值 */
export function blankS3Form() {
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

/**
 * 行数据 → 表单初值
 * @param {object} row 列表行
 * @param {{displaySecret: Function}} deps 掩码函数（保持 utils 无副作用）
 * @returns {object}
 */
export function formFromRow(row, { displaySecret = () => '' } = {}) {
  const hasSecretKey = !!row?.hasSecretKey
  return {
    ...blankS3Form(),
    alias: row?.alias || '',
    vendor: row?.vendor || 'custom',
    endpoint: row?.endpoint || '',
    region: row?.region || '',
    bucket: row?.bucket || '',
    accessKeyId: row?.accessKeyId || '',
    secretKey: displaySecret(hasSecretKey),
    pathStyle: !!row?.pathStyle,
    bucketInEndpoint: !!row?.bucketInEndpoint,
    useSSL: row?.useSSL !== false,
    name: row?.name || '',
    hasSecretKey,
  }
}

/**
 * 表单 → 后端载荷
 * @param {object} form 表单
 * @param {{editing?: boolean, originalAlias?: string, secretForSave?: Function}} opts 上下文
 * @returns {object}
 */
export function s3Payload(form, { editing = false, originalAlias = '', secretForSave = (v) => v } = {}) {
  return {
    alias: String(form.alias || '').trim(),
    previousAlias: editing ? originalAlias || '' : '',
    vendor: form.vendor,
    endpoint: String(form.endpoint || '').trim(),
    region: String(form.region || '').trim(),
    bucket: String(form.bucket || '').trim(),
    accessKeyId: String(form.accessKeyId || '').trim(),
    secretKey: secretForSave(form.secretKey),
    pathStyle: !!form.pathStyle,
    bucketInEndpoint: !!form.bucketInEndpoint,
    useSSL: !!form.useSSL,
    name: String(form.name || '').trim(),
  }
}

/**
 * 保存前校验。Endpoint 已绑定桶时 Bucket 可不填。
 * @param {object} form 表单
 * @param {{secretForSave?: Function}} opts 上下文
 * @returns {string} 空串表示通过
 */
export function validateS3Form(form, { secretForSave = (v) => v } = {}) {
  if (!String(form.alias || '').trim() || !String(form.endpoint || '').trim() || !String(form.accessKeyId || '').trim()) {
    return '请填写别名、Endpoint 与 AccessKeyId'
  }
  if (!form.bucketInEndpoint && !String(form.bucket || '').trim()) {
    return '请填写 Bucket，或勾选「Endpoint 已绑定 Bucket」'
  }
  if (!form.hasSecretKey && !secretForSave(form.secretKey)) {
    return '请填写 SecretKey'
  }
  return ''
}

/**
 * 测连失败时的附加信息：请求方式、错误码、实际 Region、寻址方式。
 * 这些能让用户自己判断是签名、寻址还是账号权限问题。
 * @param {object} res 测连响应
 * @returns {string} 各段用 · 连接；无信息返回空串
 */
export function testFailureMeta(res) {
  const r = res || {}
  return [
    r.status ? `HTTP ${r.status}` : '',
    r.code ? `Code=${r.code}` : '',
    r.ec ? `EC=${r.ec}` : '',
    r.region ? `Region=${r.region}${r.regionDerived ? '（推断）' : ''}` : '',
    r.addressing ? `寻址：${r.addressing}` : '',
  ]
    .filter(Boolean)
    .join(' · ')
}

/** 预签名链接用途 */
export const LINK_METHODS = [
  { value: 'GET', label: '下载' },
  { value: 'PUT', label: '上传' },
  { value: 'HEAD', label: '探测' },
]

/** 预签名链接有效期 */
export const LINK_EXPIRES = [
  { value: 900, label: '15 分钟' },
  { value: 3600, label: '1 小时' },
  { value: 86400, label: '24 小时' },
  { value: 604800, label: '7 天' },
]
