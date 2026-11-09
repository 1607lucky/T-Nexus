package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"TNexus/mcp"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ListSkillMarket 策展技能市场目录
func (s *SkillAPI) ListSkillMarket() []mcp.SkillMarketItem {
	if s.app.mcpSvc == nil {
		return nil
	}
	return s.app.mcpSvc.ListSkillMarket()
}

// InstallSkillMarketItem 从策展目录安装技能
func (s *SkillAPI) InstallSkillMarketItem(id string, overwrite bool) (mcp.SkillMarketInstallResult, error) {
	empty := mcp.SkillMarketInstallResult{}
	if err := s.app.requireUnlocked(); err != nil {
		return empty, err
	}
	if s.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	return s.app.mcpSvc.InstallSkillMarketItem(id, overwrite)
}

// InstallSkillFromURL 从 URL 下载并安装技能（可选 SHA256 校验）
func (s *SkillAPI) InstallSkillFromURL(rawURL, expectedSHA256 string, overwrite bool) (mcp.SkillMarketInstallResult, error) {
	empty := mcp.SkillMarketInstallResult{}
	if err := s.app.requireUnlocked(); err != nil {
		return empty, err
	}
	if s.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	return s.app.mcpSvc.InstallSkillFromURL(rawURL, expectedSHA256, overwrite)
}

// GetSkillBody 读取技能正文（内置或用户）
func (s *SkillAPI) GetSkillBody(name string) (string, error) {
	if s.app.mcpSvc == nil {
		return "", fmt.Errorf("MCP 服务未初始化")
	}
	return s.app.mcpSvc.GetSkillBody(name)
}

// SaveUserSkill 保存用户技能 Markdown
func (s *SkillAPI) SaveUserSkill(name, body string) error {
	if err := s.app.requireUnlocked(); err != nil {
		return err
	}
	if s.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return s.app.mcpSvc.SaveUserSkill(name, body)
}

// DeleteUserSkill 删除用户技能
func (s *SkillAPI) DeleteUserSkill(name string) error {
	if err := s.app.requireUnlocked(); err != nil {
		return err
	}
	if s.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return s.app.mcpSvc.DeleteUserSkill(name)
}

// SetUserSkillEnabled 启用/停用用户技能（停用后 MCP 不可见）
func (s *SkillAPI) SetUserSkillEnabled(name string, enabled bool) error {
	if err := s.app.requireUnlocked(); err != nil {
		return err
	}
	if s.app.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return s.app.mcpSvc.SetUserSkillEnabled(name, enabled)
}

// ImportSkillsFromFile 选择 .md / .zip（Agent Skills / Cursor / Claude / 本机）并导入
func (s *SkillAPI) ImportSkillsFromFile(overwrite bool) (mcp.SkillImportResult, error) {
	empty := mcp.SkillImportResult{}
	if err := s.app.requireUnlocked(); err != nil {
		return empty, err
	}
	if s.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	if s.app.ctx == nil {
		return empty, fmt.Errorf("应用未就绪")
	}
	path, err := wailsRuntime.OpenFileDialog(s.app.ctx, wailsRuntime.OpenDialogOptions{
		Title: "导入技能（.md / .zip）",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "技能包 / Markdown", Pattern: "*.md;*.zip;*.MD;*.ZIP"},
			{DisplayName: "全部文件", Pattern: "*.*"},
		},
	})
	if err != nil {
		return empty, err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return empty, fmt.Errorf("已取消")
	}
	return s.app.mcpSvc.ImportSkillsFromPath(path, overwrite)
}

// ImportSkillsFromFolder 选择 Agent Skills 目录（含 SKILL.md 或子目录技能包）并导入
func (s *SkillAPI) ImportSkillsFromFolder(overwrite bool) (mcp.SkillImportResult, error) {
	empty := mcp.SkillImportResult{}
	if err := s.app.requireUnlocked(); err != nil {
		return empty, err
	}
	if s.app.mcpSvc == nil {
		return empty, fmt.Errorf("MCP 服务未初始化")
	}
	if s.app.ctx == nil {
		return empty, fmt.Errorf("应用未就绪")
	}
	path, err := wailsRuntime.OpenDirectoryDialog(s.app.ctx, wailsRuntime.OpenDialogOptions{
		Title: "导入技能文件夹（Agent Skills / Cursor / Claude）",
	})
	if err != nil {
		return empty, err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return empty, fmt.Errorf("已取消")
	}
	return s.app.mcpSvc.ImportSkillsFromPath(path, overwrite)
}

// ExportSkillsZip 导出用户技能为 Agent Skills 布局 zip（names 空=全部用户技能）
func (s *SkillAPI) ExportSkillsZip(names []string) (string, error) {
	if err := s.app.requireUnlocked(); err != nil {
		return "", err
	}
	if s.app.mcpSvc == nil {
		return "", fmt.Errorf("MCP 服务未初始化")
	}
	if s.app.ctx == nil {
		return "", fmt.Errorf("应用未就绪")
	}
	def := "t-nexus-skills.zip"
	if len(names) == 1 && strings.TrimSpace(names[0]) != "" {
		def = strings.TrimSpace(names[0]) + ".zip"
	} else if len(names) == 0 {
		def = fmt.Sprintf("t-nexus-skills-%s.zip", time.Now().Format("20060102"))
	}
	path, err := wailsRuntime.SaveFileDialog(s.app.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "导出技能（Agent Skills zip）",
		DefaultFilename: def,
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "Zip", Pattern: "*.zip"},
		},
	})
	if err != nil {
		return "", err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("已取消")
	}
	if !strings.HasSuffix(strings.ToLower(path), ".zip") {
		path += ".zip"
	}
	if err := s.app.mcpSvc.ExportUserSkillsZip(path, names); err != nil {
		return "", err
	}
	return path, nil
}

// ExportSkillMarkdown 导出单个技能为 .md
func (s *SkillAPI) ExportSkillMarkdown(name string) (string, error) {
	if err := s.app.requireUnlocked(); err != nil {
		return "", err
	}
	if s.app.mcpSvc == nil {
		return "", fmt.Errorf("MCP 服务未初始化")
	}
	if s.app.ctx == nil {
		return "", fmt.Errorf("应用未就绪")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("请指定技能名")
	}
	path, err := wailsRuntime.SaveFileDialog(s.app.ctx, wailsRuntime.SaveDialogOptions{
		Title:           "导出技能 Markdown",
		DefaultFilename: name + ".md",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "Markdown", Pattern: "*.md"},
		},
	})
	if err != nil {
		return "", err
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("已取消")
	}
	if filepath.Ext(path) == "" {
		path += ".md"
	}
	if err := s.app.mcpSvc.ExportSkillMarkdown(path, name); err != nil {
		return "", err
	}
	return path, nil
}
