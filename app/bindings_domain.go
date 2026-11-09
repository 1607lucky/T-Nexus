package app

// 绑定面按领域拆成若干小型 receiver：App 通过嵌入把它们的方法提升到自己的方法集，
// Wails 仍只绑定 App 一个对象，前端 `App.Xxx()` 与生成的绑定路径都保持不变；
// 而各领域的方法实现落在独立类型上，App 不再是一个什么都往里塞的大结构。
//
// 新增领域的步骤：这里声明 receiver、在 App 结构体里嵌入、在 NewApp 里接上反向指针。
// 注意：不同 receiver 之间不能有同名导出方法，否则嵌入后会互相遮蔽、无法编译。

// PipelineAPI 流水线列表、编辑、运行与审批闸门
type PipelineAPI struct{ app *App }

// SkillAPI 技能包的浏览、安装与卸载
type SkillAPI struct{ app *App }

// S3API 对象存储的上传、下载与预览
type S3API struct{ app *App }

// BuiltinAIAPI 内置 AI 的会话、模型设置与工具审批
type BuiltinAIAPI struct{ app *App }

// McpOpsAPI MCP 服务状态、工具清单与安全策略
type McpOpsAPI struct{ app *App }

// UpdateAPI 版本检查、下载与安装
// 与窗口/菜单区分开：更新是可失败、要进度反馈的一整套流程。
type UpdateAPI struct{ app *App }
