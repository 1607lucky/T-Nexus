// 兼容出口：让 `import * as App from '@/api/app'` 保持原有调用形态（App.SaveServer(...)）。
// 新代码请直接用领域模块（@/api/servers 等）或 @/api 里的具名导出。
export * from './bindings'
