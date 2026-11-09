import { ListS3Storages, SaveS3Storage, DeleteS3Storage, TestS3Storage, PresignS3URL } from '@/api/bindings'

// S3 / 对象存储条目：列表 / 保存 / 删除 / 连通性测试 / 预签名地址
export function list() {
  return ListS3Storages()
}

export function save(storage) {
  return SaveS3Storage(storage)
}

export function remove(alias) {
  return DeleteS3Storage(alias)
}

export function test(storage) {
  return TestS3Storage(storage)
}

export function presign(alias, key, expiresSecs) {
  return PresignS3URL(alias, key, expiresSecs)
}
