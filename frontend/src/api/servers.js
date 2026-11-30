import {
  ListServers,
  SaveServer,
  DeleteServer,
  TestServerConnection,
  ApplyServerPolicyTemplate,
} from '@/api/bindings'

// 服务器条目：列表 / 保存 / 删除 / 连通性测试 / 策略模板
export function list() {
  return ListServers()
}

export function save(server) {
  return SaveServer(server)
}

export function remove(alias) {
  return DeleteServer(alias)
}

export function test(server) {
  return TestServerConnection(server)
}

export function applyPolicyTemplate(id) {
  return ApplyServerPolicyTemplate(id)
}
