// Package sshpool 本机持有的 SSH 客户端缓存：按 alias 复用，断线自动剔除。
//
// 拨号凭据由调用方 Dial 回调提供（mcp.Service 查服务器表并解密）。
package sshpool
