import { describe, expect, it } from 'vitest'
import {
  DEFAULT_ENDPOINT_PLACEHOLDER,
  DEFAULT_REGION_PLACEHOLDER,
  LINK_EXPIRES,
  LINK_METHODS,
  VENDOR_OPTIONS,
  accessPointAlias,
  addressingLabel,
  blankS3Form,
  derivedRegion,
  endpointHost,
  formFromRow,
  isAccessPointEndpoint,
  s3Payload,
  testFailureMeta,
  validateS3Form,
  vendorLabel,
  vendorPreset,
} from './s3Storage'

describe('endpointHost', () => {
  it('去协议、去路径、转小写', () => {
    expect(endpointHost('https://S3.OSS-CN-Hangzhou.aliyuncs.com/foo')).toBe('s3.oss-cn-hangzhou.aliyuncs.com')
  })
  it('保留端口', () => {
    expect(endpointHost(' 127.0.0.1:9000 ')).toBe('127.0.0.1:9000')
  })
  it('空值给空串', () => {
    expect(endpointHost()).toBe('')
  })
})

describe('derivedRegion', () => {
  it('OSS S3 兼容域名抽 oss-<region>', () => {
    expect(derivedRegion('s3.oss-cn-hangzhou.aliyuncs.com')).toBe('oss-cn-hangzhou')
  })
  it('OSS 多段 region', () => {
    expect(derivedRegion('s3.oss-cn-shanghai-finance-1.aliyuncs.com')).toBe('oss-cn-shanghai-finance-1')
  })
  it('AWS 区域端点抽 region', () => {
    expect(derivedRegion('s3.us-west-2.amazonaws.com')).toBe('us-west-2')
    expect(derivedRegion('s3-us-west-2.amazonaws.com')).toBe('us-west-2')
  })
  it('AWS 全球端点给 us-east-1', () => {
    expect(derivedRegion('s3.amazonaws.com')).toBe('us-east-1')
  })
  it('MinIO 等推断不出给空串', () => {
    expect(derivedRegion('127.0.0.1:9000')).toBe('')
    expect(derivedRegion('')).toBe('')
  })
  it('带协议也能推断', () => {
    expect(derivedRegion('https://s3.oss-cn-hangzhou.aliyuncs.com')).toBe('oss-cn-hangzhou')
  })
})

describe('accessPointAlias / isAccessPointEndpoint', () => {
  it('接入点域名取别名', () => {
    expect(accessPointAlias('myap.oss-cn-hangzhou.oss-accesspoint.aliyuncs.com')).toBe('myap')
  })
  it('非接入点域名返回空串', () => {
    expect(accessPointAlias('s3.oss-cn-hangzhou.aliyuncs.com')).toBe('')
    expect(accessPointAlias('')).toBe('')
  })
  it('识别接入点域名：带协议、大小写都行', () => {
    expect(isAccessPointEndpoint('https://MyAP.oss-cn-hangzhou.oss-accesspoint.aliyuncs.com')).toBe(true)
    expect(isAccessPointEndpoint('myap.oss-cn-hangzhou.oss-accesspoint.aliyuncs.com/obj')).toBe(true)
  })
  it('普通域名不识别为接入点', () => {
    expect(isAccessPointEndpoint('s3.oss-cn-hangzhou.aliyuncs.com')).toBe(false)
    expect(isAccessPointEndpoint()).toBe(false)
  })
})

describe('vendorLabel / addressingLabel', () => {
  it('厂商短标签', () => {
    expect(vendorLabel('aliyun')).toBe('阿里云')
    expect(vendorLabel('aws')).toBe('AWS')
    expect(vendorLabel('minio')).toBe('MinIO')
  })
  it('未知厂商回落兼容', () => {
    expect(vendorLabel('wasabi')).toBe('兼容')
    expect(vendorLabel()).toBe('兼容')
  })
  it('寻址：接入点优先于路径', () => {
    expect(addressingLabel({ bucketInEndpoint: true, pathStyle: true })).toBe('接入点')
    expect(addressingLabel({ pathStyle: true })).toBe('路径')
    expect(addressingLabel({ pathStyle: false })).toBe('虚拟主机')
    expect(addressingLabel(null)).toBe('虚拟主机')
  })
})

describe('vendorPreset', () => {
  it('OSS / AWS 默认虚拟主机', () => {
    expect(vendorPreset('aliyun').pathStyle).toBe(false)
    expect(vendorPreset('aws').pathStyle).toBe(false)
  })
  it('MinIO 默认路径风格', () => {
    expect(vendorPreset('minio').pathStyle).toBe(true)
  })
  it('未知厂商回落到自定义提示', () => {
    expect(vendorPreset('unknown')).toEqual(vendorPreset('custom'))
  })
  it('厂商选项覆盖四种类型', () => {
    expect(VENDOR_OPTIONS.map((o) => o.value)).toEqual(['aliyun', 'aws', 'minio', 'custom'])
  })
  it('自定义厂商不给 pathStyle（由用户决定）', () => {
    expect(vendorPreset('custom').pathStyle).toBeUndefined()
  })
  it('每个厂商都有输入提示', () => {
    expect(vendorPreset('aliyun').endpointPlaceholder.length).toBeGreaterThan(0)
    expect(vendorPreset('aws').regionPlaceholder.length).toBeGreaterThan(0)
  })
  it('默认提示常量非空', () => {
    expect(DEFAULT_ENDPOINT_PLACEHOLDER).toContain('aliyuncs.com')
    expect(DEFAULT_REGION_PLACEHOLDER).toContain('oss-cn-hangzhou')
  })
})

describe('blankS3Form / formFromRow', () => {
  it('默认阿里云、虚拟主机关闭、HTTPS 开启', () => {
    const f = blankS3Form()
    expect(f.vendor).toBe('aliyun')
    expect(f.pathStyle).toBe(true)
    expect(f.bucketInEndpoint).toBe(false)
    expect(f.useSSL).toBe(true)
    expect(f.hasSecretKey).toBe(false)
  })
  it('每次返回独立对象', () => {
    const a = blankS3Form()
    a.alias = 'x'
    expect(blankS3Form().alias).toBe('')
  })
  it('行数据回填，密文用掩码', () => {
    const f = formFromRow(
      { alias: 'a', vendor: 'minio', endpoint: 'e', bucket: 'b', hasSecretKey: true, useSSL: false },
      { displaySecret: (has) => (has ? '********' : '') },
    )
    expect(f.alias).toBe('a')
    expect(f.secretKey).toBe('********')
    expect(f.hasSecretKey).toBe(true)
    expect(f.useSSL).toBe(false)
  })
  it('useSSL 缺省视为开启', () => {
    expect(formFromRow({}).useSSL).toBe(true)
  })
  it('未知厂商回落 custom', () => {
    expect(formFromRow({ vendor: '' }).vendor).toBe('custom')
  })
})

describe('s3Payload', () => {
  const form = { ...blankS3Form(), alias: ' a ', endpoint: ' e ', bucket: ' b ', accessKeyId: ' k ', name: ' n ' }

  it('去首尾空白', () => {
    const p = s3Payload(form)
    expect(p.alias).toBe('a')
    expect(p.endpoint).toBe('e')
    expect(p.bucket).toBe('b')
    expect(p.accessKeyId).toBe('k')
    expect(p.name).toBe('n')
  })
  it('非编辑态不带 previousAlias', () => {
    expect(s3Payload(form).previousAlias).toBe('')
  })
  it('编辑态带原别名', () => {
    expect(s3Payload(form, { editing: true, originalAlias: 'old' }).previousAlias).toBe('old')
  })
  it('密钥经 secretForSave，掩码不覆盖已存值', () => {
    const p = s3Payload({ ...form, secretKey: '********' }, { secretForSave: (v) => (v === '********' ? '' : v) })
    expect(p.secretKey).toBe('')
  })
  it('布尔字段强制布尔', () => {
    const p = s3Payload({ ...form, pathStyle: 0, bucketInEndpoint: 'x', useSSL: undefined })
    expect(p.pathStyle).toBe(false)
    expect(p.bucketInEndpoint).toBe(true)
    expect(p.useSSL).toBe(false)
  })
})

describe('validateS3Form', () => {
  const ok = { ...blankS3Form(), alias: 'a', endpoint: 'e', accessKeyId: 'k', bucket: 'b', secretKey: 's' }

  it('必填三项', () => {
    expect(validateS3Form({ ...ok, alias: '' })).toBe('请填写别名、Endpoint 与 AccessKeyId')
    expect(validateS3Form({ ...ok, endpoint: ' ' })).toBe('请填写别名、Endpoint 与 AccessKeyId')
    expect(validateS3Form({ ...ok, accessKeyId: '' })).toBe('请填写别名、Endpoint 与 AccessKeyId')
  })
  it('未勾绑定桶时必须填 Bucket', () => {
    expect(validateS3Form({ ...ok, bucket: '' })).toBe('请填写 Bucket，或勾选「Endpoint 已绑定 Bucket」')
  })
  it('勾了绑定桶可不填 Bucket', () => {
    expect(validateS3Form({ ...ok, bucket: '', bucketInEndpoint: true })).toBe('')
  })
  it('已存密钥时不必重填', () => {
    expect(validateS3Form({ ...ok, secretKey: '', hasSecretKey: true })).toBe('')
  })
  it('未存密钥且为空被拦', () => {
    expect(validateS3Form({ ...ok, secretKey: '' })).toBe('请填写 SecretKey')
  })
  it('掩码视为未改动，已存密钥时通过', () => {
    const secretForSave = (v) => (v === '********' ? '' : v)
    expect(validateS3Form({ ...ok, secretKey: '********', hasSecretKey: true }, { secretForSave })).toBe('')
  })
})

describe('testFailureMeta', () => {
  it('拼出请求方式、错误码、Region、寻址', () => {
    const meta = testFailureMeta({ status: 403, code: 'AccessDenied', ec: '0003-00000001', region: 'oss-cn-hangzhou', regionDerived: true, addressing: '虚拟主机' })
    expect(meta).toBe('HTTP 403 · Code=AccessDenied · EC=0003-00000001 · Region=oss-cn-hangzhou（推断） · 寻址：虚拟主机')
  })
  it('只给部分字段时只拼有的', () => {
    expect(testFailureMeta({ status: 403 })).toBe('HTTP 403')
    expect(testFailureMeta({ region: 'us-east-1' })).toBe('Region=us-east-1')
  })
  it('空响应返回空串', () => {
    expect(testFailureMeta({})).toBe('')
    expect(testFailureMeta()).toBe('')
  })
  it('推断标记只加在推断出来的 Region 上', () => {
    expect(testFailureMeta({ region: 'us-east-1', regionDerived: false })).toBe('Region=us-east-1')
  })
})

describe('链接选项', () => {
  it('用途三种', () => {
    expect(LINK_METHODS.map((m) => m.value)).toEqual(['GET', 'PUT', 'HEAD'])
  })
  it('有效期四档且递增', () => {
    const values = LINK_EXPIRES.map((e) => e.value)
    expect(values).toEqual([900, 3600, 86400, 604800])
  })
})
