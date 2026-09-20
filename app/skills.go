package app

import "fmt"

// GetSkillBody 读取技能正文（内置或用户）
func (a *App) GetSkillBody(name string) (string, error) {
	if a.mcpSvc == nil {
		return "", fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.GetSkillBody(name)
}

// SaveUserSkill 保存用户技能 Markdown
func (a *App) SaveUserSkill(name, body string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.SaveUserSkill(name, body)
}

// DeleteUserSkill 删除用户技能
func (a *App) DeleteUserSkill(name string) error {
	if err := a.requireUnlocked(); err != nil {
		return err
	}
	if a.mcpSvc == nil {
		return fmt.Errorf("MCP 服务未初始化")
	}
	return a.mcpSvc.DeleteUserSkill(name)
}
