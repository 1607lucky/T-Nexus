package mcp

import (
	"fmt"

	"TNexus/mcp/knowledge"
)

// SkillMarketItem 技能市场条目
type SkillMarketItem = knowledge.MarketItem

// SkillMarketInstallResult 安装结果
type SkillMarketInstallResult = knowledge.MarketInstallResult

func skillMarketCatalog() []SkillMarketItem { return knowledge.MarketCatalog() }

// ListSkillMarket 市场目录（附带是否已安装）
func (s *Service) ListSkillMarket() []SkillMarketItem {
	if s.knowledge == nil {
		return nil
	}
	return s.knowledge.ListMarket()
}

// InstallSkillMarketItem 从策展目录安装
func (s *Service) InstallSkillMarketItem(id string, overwrite bool) (SkillMarketInstallResult, error) {
	if s.knowledge == nil {
		return SkillMarketInstallResult{}, fmt.Errorf("技能库未初始化")
	}
	return s.knowledge.InstallMarketItem(id, overwrite)
}

// InstallSkillFromURL 从 URL 下载技能包并安装
func (s *Service) InstallSkillFromURL(rawURL, expectedSHA256 string, overwrite bool) (SkillMarketInstallResult, error) {
	if s.knowledge == nil {
		return SkillMarketInstallResult{}, fmt.Errorf("技能库未初始化")
	}
	return s.knowledge.InstallSkillFromURL(rawURL, expectedSHA256, overwrite)
}
