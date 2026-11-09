import {
  ListDatabases,
  SaveDatabase,
  DeleteDatabase,
  TestDatabaseConnection,
  ApplyDatabasePolicyTemplate,
} from '@/api/bindings'

// 数据库条目：列表 / 保存 / 删除 / 连通性测试 / 策略模板
export function list() {
  return ListDatabases()
}

export function save(database) {
  return SaveDatabase(database)
}

export function remove(alias) {
  return DeleteDatabase(alias)
}

export function test(database) {
  return TestDatabaseConnection(database)
}

export function applyPolicyTemplate(id) {
  return ApplyDatabasePolicyTemplate(id)
}
