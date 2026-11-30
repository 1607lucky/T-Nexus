// 前端访问后端的统一门面。
//
// 分层约定：
//   api/bindings.js   —— 唯一允许 import wailsjs 的地方
//   api/*.js          —— 领域模块，把绑定包成「语义化方法 + 统一错误处理」
//   组件              —— 只调领域模块或 api/app，不直接碰生成产物
//
// `app` 是兼容出口：存量调用 `App.SaveServer(...)` 无需逐个改写；
// 新代码优先用下面的领域模块。
export * as App from './bindings'
export * as servers from './servers'
export * as databases from './databases'
export * as s3 from './s3'
