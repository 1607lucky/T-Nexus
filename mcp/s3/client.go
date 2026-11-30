package s3

// Client 域客户端（无全局 Service 状态；配置落盘走 storekit）。
type Client struct{}

// Default 供 mcp 门面委托。
var Default = &Client{}
