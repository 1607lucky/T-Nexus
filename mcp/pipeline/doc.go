// Package pipeline 流水线域：定义、cron、错过补偿、调度循环（经 SchedulerHost）、
// 完整性基线、卡点类型、运行结果与落盘、本机/等待/HTTP 执行助手、阶段编排、
// 远程命令拼装与传输文案/上限校验。
//
// SSH/SFTP 连接与 S3 客户端调用仍由 mcp 经 pipeline_facade / SchedulerHost 组装。
package pipeline
