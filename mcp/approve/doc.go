// Package approve 人工审批队列：条目、入队/决议、超时与转发、intent 解析、批量结果。
//
// Pipeline 预览载荷以 any 承载，避免与 mcp/pipeline 环依赖；由 mcp 侧写入具体预览结构。
package approve
