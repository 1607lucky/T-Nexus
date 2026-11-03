package app

import (
	"fmt"
	"strings"

	"TNexus/mcp"
)

// ListS3Storages 列出已配置的 S3 存储（不含 SecretKey 明文）
func (a *App) ListS3Storages() []mcp.S3Storage {
	if a.mcpSvc == nil {
		return []mcp.S3Storage{}
	}
	return a.mcpSvc.ListS3RecordsPublic()
}

// SaveS3Storage 保存 S3 配置；SecretKey 留空表示沿用已存密文
func (a *App) SaveS3Storage(in mcp.S3Storage) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	err := a.mcpSvc.SaveS3(in)
	a.emitMCPStatusChanged()
	return err
}

// DeleteS3Storage 删除 S3 配置
func (a *App) DeleteS3Storage(alias string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return nil
	}
	err := a.mcpSvc.DeleteS3(strings.TrimSpace(alias))
	a.emitMCPStatusChanged()
	return err
}

// TestS3Storage 用已保存的配置探测 bucket 是否可访问
func (a *App) TestS3Storage(alias string) (map[string]any, error) {
	if err := a.requireUnlocked(); err != nil {
		return nil, err
	}
	if a.mcpSvc == nil {
		return nil, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.TestS3Connection(alias)
}

// PresignS3URL 生成对象临时访问链接（只签发 URL，不读写对象内容）
func (a *App) PresignS3URL(alias, key, method string, expiresSeconds int) (mcp.S3PresignResult, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.S3PresignResult{}, err
	}
	if a.mcpSvc == nil {
		return mcp.S3PresignResult{}, fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.PresignS3(alias, key, method, expiresSeconds)
}
