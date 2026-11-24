package clients

import (
	"os"
	"path/filepath"
	"strings"
)

// QoderTarget 一个 Qoder 产品族的配置根目录
type QoderTarget struct {
	ID    string
	Label string
	Root  string
}

// QoderConfigDir Qoder 用户配置目录（可被 QODER_CONFIG_DIR 覆盖）
func QoderConfigDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("QODER_CONFIG_DIR")); dir != "" {
		return dir, nil
	}
	return HomeJoin(".qoder")
}

// QoderTargets 列出需要接入的 Qoder 产品目录
func QoderTargets() []QoderTarget {
	if dir := strings.TrimSpace(os.Getenv("QODER_CONFIG_DIR")); dir != "" {
		return []QoderTarget{{ID: "qoder", Label: "Qoder", Root: dir}}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	candidates := []QoderTarget{
		{ID: "qoder", Label: "Qoder", Root: filepath.Join(home, ".qoder")},
		{ID: "qoder-cn", Label: "Qoder CN", Root: filepath.Join(home, ".qoder-cn")},
	}
	out := make([]QoderTarget, 0, len(candidates))
	for _, t := range candidates {
		if DirExists(t.Root) {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		out = append(out, candidates[0])
	}
	return out
}

// QoderConfigFiles 一个目录下需写入的配置文件（IDE mcp.json + CLI settings.json）
func QoderConfigFiles(root string) []string {
	return []string{
		filepath.Join(root, "mcp.json"),
		filepath.Join(root, "settings.json"),
	}
}

// QoderSettingsPath 默认产品目录下的 settings.json
func QoderSettingsPath() (string, error) {
	dir, err := QoderConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// QoderPrimaryConfigPath 界面展示的主配置路径
func QoderPrimaryConfigPath() string {
	targets := QoderTargets()
	if len(targets) == 0 {
		return ""
	}
	return filepath.Join(targets[0].Root, "mcp.json")
}

// QoderInstalled 本机是否装过任意 Qoder 产品
func QoderInstalled() bool {
	for _, t := range QoderTargets() {
		if DirExists(t.Root) {
			return true
		}
	}
	return false
}

// QoderLinked 所有已存在产品目录均已写入 t-nexus
func QoderLinked() bool {
	targets := QoderTargets()
	if len(targets) == 0 {
		return false
	}
	for _, t := range targets {
		for _, path := range QoderConfigFiles(t.Root) {
			if !HasServer(path) {
				return false
			}
		}
	}
	return true
}

// FindQoderEntry 从现有配置取一份 t-nexus 条目作补写模板
func FindQoderEntry() map[string]any {
	for _, t := range QoderTargets() {
		for _, path := range QoderConfigFiles(t.Root) {
			root, err := ReadJSON(path)
			if err != nil {
				continue
			}
			servers, _ := root["mcpServers"].(map[string]any)
			if servers == nil {
				continue
			}
			if entry, ok := servers[ServerKey].(map[string]any); ok {
				return entry
			}
		}
	}
	return nil
}
