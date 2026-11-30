package clients

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const ServerKey = "t-nexus"

// ReadJSON 读 JSON 对象；文件不存在返回空 map
func ReadJSON(path string) (map[string]any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	var m map[string]any
	if len(strings.TrimSpace(string(b))) == 0 {
		return map[string]any{}, nil
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("解析 JSON 失败: %w", err)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// WriteJSON 缩进写入 JSON（自动建目录）
func WriteJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0644)
}

// ServersMap 取/建顶层 mcpServers
func ServersMap(root map[string]any) map[string]any {
	raw, ok := root["mcpServers"]
	if !ok {
		m := map[string]any{}
		root["mcpServers"] = m
		return m
	}
	if m, ok := raw.(map[string]any); ok {
		return m
	}
	m := map[string]any{}
	root["mcpServers"] = m
	return m
}

// HasServer 配置文件顶层 mcpServers 是否含 t-nexus
func HasServer(path string) bool {
	root, err := ReadJSON(path)
	if err != nil {
		return false
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		return false
	}
	_, ok := servers[ServerKey]
	return ok
}

// UpsertServer 合并写入 t-nexus 条目
func UpsertServer(path string, entry map[string]any) error {
	root, err := ReadJSON(path)
	if err != nil {
		return err
	}
	ServersMap(root)[ServerKey] = entry
	return WriteJSON(path, root)
}

// RemoveServer 删除 t-nexus 条目
func RemoveServer(path string) error {
	if !PathExists(path) {
		return nil
	}
	root, err := ReadJSON(path)
	if err != nil {
		return err
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		return nil
	}
	delete(servers, ServerKey)
	return WriteJSON(path, root)
}
