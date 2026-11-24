package mcp

import (
	"fmt"

	"TNexus/mcp/guidance"
)

type GuidanceStatus = guidance.Status

const (
	guidanceVersion = guidance.Version
	guidanceBegin   = guidance.Begin
	guidanceEnd     = guidance.End
)

var guidanceAutoRefresh = true // 测试可关，避免改写真实用户规则文件

func guidancePath(clientID string) (string, error) { return guidance.PathFor(clientID) }
func guidanceBody() string                         { return guidance.Body() }
func guidanceMarkdown() string                     { return guidance.Markdown() }
func supportsGuidanceFile(clientID string) bool    { return guidance.SupportsFile(clientID) }
func extractGuidanceBlock(text string) (string, bool) {
	return guidance.ExtractBlock(text)
}
func normalizeGuidance(s string) string { return guidance.Normalize(s) }
func upsertGuidanceBlock(existing, block string) string {
	return guidance.UpsertBlock(existing, block)
}

func (s *Service) guidanceStatus(clientID string) GuidanceStatus {
	return guidance.CheckStatus(clientID)
}

func (s *Service) refreshGuidance() {
	if s == nil || !guidanceAutoRefresh || !guidance.AutoRefresh {
		return
	}
	for _, id := range []string{"claude-code"} {
		if !claudeLinked() {
			continue
		}
		if !s.guidanceStatus(id).Stale {
			continue
		}
		_, _ = s.WriteGuidance(id)
	}
}

func (s *Service) GuidancePreview(clientID string) string {
	if supportsGuidanceFile(clientID) {
		return guidanceBody()
	}
	return guidanceMarkdown()
}

func (s *Service) WriteGuidance(clientID string) (GuidanceStatus, error) {
	if !supportsGuidanceFile(clientID) {
		link := s.clientLinkOf(clientID)
		if link.ID != clientID {
			return GuidanceStatus{}, fmt.Errorf("不支持的客户端: %s", clientID)
		}
		return GuidanceStatus{}, fmt.Errorf("%s 请复制规则文本手动粘贴", link.Name)
	}
	path, err := guidancePath(clientID)
	if err != nil {
		return GuidanceStatus{}, err
	}
	guidance.Mu.Lock()
	defer guidance.Mu.Unlock()
	if err := guidance.WriteFile(path, guidanceBody()); err != nil {
		return GuidanceStatus{}, err
	}
	return s.guidanceStatus(clientID), nil
}
