package mcp

import "strings"

// PolicyTemplate 一键套用的 AI 策略预设（服务器/数据库共用档位名）
type PolicyTemplate struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Hint      string `json:"hint"`
	Policy    string `json:"policy"`
	AllowSudo bool   `json:"allowSudo,omitempty"`
}

// ListPolicyTemplates 策略模板目录
func ListPolicyTemplates() []PolicyTemplate {
	return []PolicyTemplate{
		{ID: "readonly", Label: "只读巡检", Hint: "只允许只读/元工具，改动一律拒绝", Policy: PolicyReadonly},
		{ID: "approval", Label: "改动需审批", Hint: "非元工具一律进人工审批", Policy: PolicyApproval},
		{ID: "allowlist", Label: "白名单放行", Hint: "命中白名单才自动；未命中升审批（需另配白名单）", Policy: PolicyAllowlist},
		{ID: "trusted", Label: "信任放行", Hint: "改动型仍受黑名单约束，一般自动放行", Policy: PolicyTrusted, AllowSudo: true},
		{ID: "disabled", Label: "禁止 AI", Hint: "该目标对 AI 完全不可见/不可用", Policy: PolicyDisabled},
	}
}

func policyTemplateByID(id string) (PolicyTemplate, bool) {
	id = strings.TrimSpace(strings.ToLower(id))
	for _, t := range ListPolicyTemplates() {
		if t.ID == id {
			return t, true
		}
	}
	return PolicyTemplate{}, false
}

// ApplyServerPolicyTemplate 把模板套到多台服务器，返回成功台数
func (s *Service) ApplyServerPolicyTemplate(aliases []string, templateID string) (int, error) {
	tpl, ok := policyTemplateByID(templateID)
	if !ok {
		return 0, wrapErr("[denied]", "未知策略模板")
	}
	n := 0
	for _, alias := range aliases {
		alias = strings.TrimSpace(alias)
		if alias == "" {
			continue
		}
		srv, err := s.serverByAlias(alias)
		if err != nil {
			continue
		}
		srv.AIPolicy = tpl.Policy
		srv.AIAllowSudo = tpl.AllowSudo
		if tpl.Policy != PolicyAllowlist {
			srv.AIAllowlist = nil
		}
		srv.Password = ""
		if err := s.SaveServer(srv); err != nil {
			continue
		}
		s.recordConfigChange("UI", "server.policy", alias, "套用策略模板 "+tpl.Label)
		n++
	}
	if n == 0 {
		return 0, wrapErr("[notfound]", "没有成功更新的服务器")
	}
	return n, nil
}

// ApplyDatabasePolicyTemplate 把模板套到多个数据库
func (s *Service) ApplyDatabasePolicyTemplate(aliases []string, templateID string) (int, error) {
	tpl, ok := policyTemplateByID(templateID)
	if !ok {
		return 0, wrapErr("[denied]", "未知策略模板")
	}
	n := 0
	for _, alias := range aliases {
		alias = strings.TrimSpace(alias)
		if alias == "" {
			continue
		}
		db, err := s.databaseByAlias(alias)
		if err != nil {
			continue
		}
		db.AIPolicy = tpl.Policy
		if tpl.Policy != PolicyAllowlist {
			db.AIAllowlist = nil
		}
		db.Password = ""
		if err := s.SaveDatabase(db); err != nil {
			continue
		}
		s.recordConfigChange("UI", "database.policy", alias, "套用策略模板 "+tpl.Label)
		n++
	}
	if n == 0 {
		return 0, wrapErr("[notfound]", "没有成功更新的数据库")
	}
	return n, nil
}
