package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"TNexus/mcp"
)

// ListPolicyTemplates 审批策略模板
func (a *App) ListPolicyTemplates() []mcp.PolicyTemplate {
	return mcp.ListPolicyTemplates()
}

// ApplyServerPolicyTemplate 批量套服务器策略模板
func (a *App) ApplyServerPolicyTemplate(aliases []string, templateID string) (int, error) {
	if err := a.requireUnlocked(); err != nil {
		return 0, err
	}
	if a.mcpSvc == nil {
		return 0, fmt.Errorf("MCP 服务未初始化")
	}
	n, err := a.mcpSvc.ApplyServerPolicyTemplate(aliases, templateID)
	a.emitMCPStatusChanged()
	return n, err
}

// ApplyDatabasePolicyTemplate 批量套数据库策略模板
func (a *App) ApplyDatabasePolicyTemplate(aliases []string, templateID string) (int, error) {
	if err := a.requireUnlocked(); err != nil {
		return 0, err
	}
	if a.mcpSvc == nil {
		return 0, fmt.Errorf("MCP 服务未初始化")
	}
	n, err := a.mcpSvc.ApplyDatabasePolicyTemplate(aliases, templateID)
	a.emitMCPStatusChanged()
	return n, err
}

// SimilarMCPApprovalIDs 同类待审批 id
func (a *App) SimilarMCPApprovalIDs(id string) []string {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.SimilarApprovalIDs(id)
}

// ListTimedOutApprovals 超时钉住列表
func (a *App) ListTimedOutApprovals() []mcp.TimedOutApproval {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListTimedOutApprovals()
}

// ClearTimedOutApprovals 清空超时钉住
func (a *App) ClearTimedOutApprovals() {
	if a.mcpSvc != nil {
		a.mcpSvc.ClearTimedOutApprovals()
	}
}

// GetTodayDigest 概览今日动作
func (a *App) GetTodayDigest() mcp.TodayDigest {
	if a.mcpSvc == nil {
		return mcp.TodayDigest{}
	}
	return a.mcpSvc.TodayDigest()
}

// ListConfigChanges 配置变更时间线
func (a *App) ListConfigChanges(limit int) []mcp.ConfigChangeEntry {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListConfigChanges(limit)
}

// GetBackupStatus 备份提醒状态
func (a *App) GetBackupStatus() mcp.BackupStatus {
	if a.mcpSvc == nil {
		return mcp.BackupStatus{}
	}
	return a.mcpSvc.BackupStatus()
}

// RunAutoBackupNow 立即执行一次自动备份（写入已配置目录）
func (a *App) RunAutoBackupNow() (string, error) {
	if err := a.requireUnlocked(); err != nil {
		return "", err
	}
	if a.mcpSvc == nil {
		return "", fmt.Errorf("MCP 未初始化")
	}
	return a.mcpSvc.RunAutoBackup(true)
}

// ListAutoBackups 列出自动备份目录中的文件
func (a *App) ListAutoBackups() []mcp.AutoBackupFile {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.ListAutoBackups()
}

// RestoreAutoBackupFromS3 从对象存储下载并恢复指定自动备份
func (a *App) RestoreAutoBackupFromS3(pathSpec string) (mcp.ImportBackupResult, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.ImportBackupResult{}, err
	}
	if a.mcpSvc == nil {
		return mcp.ImportBackupResult{}, fmt.Errorf("MCP 未初始化")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return a.mcpSvc.RestoreAutoBackupFromS3(ctx, pathSpec)
}

// CheckMigrationHealth 升级后自检
func (a *App) CheckMigrationHealth() mcp.MigrationHealth {
	if a.mcpSvc == nil {
		return mcp.MigrationHealth{}
	}
	return a.mcpSvc.CheckMigrationHealth()
}

// CommandPaletteItems 全局命令面板
func (a *App) CommandPaletteItems() []mcp.CommandPaletteItem {
	if a.mcpSvc == nil {
		return nil
	}
	return a.mcpSvc.CommandPaletteItems()
}

// SaveBuiltinAIChatAsSkill 把当前会话沉淀为用户 Skill
func (a *App) SaveBuiltinAIChatAsSkill(sessionID, skillName string) (string, error) {
	if err := a.requireUnlocked(); err != nil {
		return "", err
	}
	if a.mcpSvc == nil {
		return "", fmt.Errorf("MCP 服务未初始化")
	}
	sessionID = strings.TrimSpace(sessionID)
	skillName = strings.TrimSpace(skillName)
	if sessionID == "" {
		return "", fmt.Errorf("请先选择会话")
	}
	sess, err := a.mcpSvc.GetBuiltinAISession(sessionID)
	if err != nil {
		return "", err
	}
	if skillName == "" {
		skillName = "from-chat-" + time.Now().Format("01021504")
	}
	body := buildSkillFromChat(sess)
	if err := a.mcpSvc.SaveUserSkill(skillName, body); err != nil {
		return "", err
	}
	return skillName, nil
}

// SaveBuiltinAIChatAsPipelineDraft 把会话意图沉淀为禁用状态的流水线草稿
func (a *App) SaveBuiltinAIChatAsPipelineDraft(sessionID, name string) (mcp.Pipeline, error) {
	if err := a.requireUnlocked(); err != nil {
		return mcp.Pipeline{}, err
	}
	if a.mcpSvc == nil {
		return mcp.Pipeline{}, fmt.Errorf("MCP 服务未初始化")
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return mcp.Pipeline{}, fmt.Errorf("请先选择会话")
	}
	sess, err := a.mcpSvc.GetBuiltinAISession(sessionID)
	if err != nil {
		return mcp.Pipeline{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "对话草稿 " + time.Now().Format("01-02 15:04")
	}
	script := buildPipelineScriptFromChat(sess)
	draft := mcp.Pipeline{
		Name:        name,
		Description: "由内置 AI 对话沉淀，请人工审阅后再启用",
		Enabled:     false,
		AllowAIRun:  false,
		Stages: []mcp.PipelineStage{{
			Name: "草稿",
			Mode: "serial",
			Tasks: []mcp.PipelineTask{{
				Name:   "review-me",
				Type:   mcp.PipelineTaskShell,
				Script: script,
			}},
		}},
	}
	return a.mcpSvc.SavePipeline(draft)
}

func buildSkillFromChat(sess mcp.BuiltinAISession) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("description: 由内置 AI 对话沉淀，请人工修订\n")
	b.WriteString("triggers: [chat-draft]\n")
	b.WriteString("---\n\n")
	b.WriteString("# ")
	b.WriteString(sess.Title)
	b.WriteString("\n\n")
	b.WriteString("> 来源会话 ")
	b.WriteString(sess.ID)
	b.WriteString(" · 请核对步骤与命令后再使用\n\n")
	for _, m := range sess.Messages {
		switch m.Role {
		case "user":
			b.WriteString("## 用户\n\n")
			b.WriteString(strings.TrimSpace(m.Content))
			b.WriteString("\n\n")
		case "assistant":
			b.WriteString("## 助手\n\n")
			b.WriteString(strings.TrimSpace(m.Content))
			b.WriteString("\n\n")
		case "tool":
			b.WriteString("### 工具 · ")
			b.WriteString(m.Tool)
			b.WriteString("\n\n```\n")
			b.WriteString(clipStr(m.Content, 4000))
			b.WriteString("\n```\n\n")
		}
	}
	return b.String()
}

func buildPipelineScriptFromChat(sess mcp.BuiltinAISession) string {
	var b strings.Builder
	b.WriteString("#!/bin/bash\n")
	b.WriteString("# 对话沉淀草稿 — 默认只 echo，人工改成真实步骤后再启用流水线\n")
	b.WriteString("set -euo pipefail\n")
	b.WriteString("echo '=== 对话摘要（草稿）==='\n")
	for _, m := range sess.Messages {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		line := strings.ReplaceAll(strings.TrimSpace(m.Content), "'", `'\''`)
		if line == "" {
			continue
		}
		if len(line) > 200 {
			line = line[:200] + "…"
		}
		b.WriteString("echo '[")
		b.WriteString(m.Role)
		b.WriteString("] ")
		b.WriteString(line)
		b.WriteString("'\n")
	}
	b.WriteString("echo '请编辑本任务脚本或拆成真实阶段'\n")
	return b.String()
}

func clipStr(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
