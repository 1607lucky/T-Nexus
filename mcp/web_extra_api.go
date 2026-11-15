package mcp

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"TNexus/crypto"

	"github.com/go-webauthn/webauthn/webauthn"
)

func (s *Service) handleWebNotifyTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	if err := s.TestWebUserWebhook(sess.UserID); err != nil {
		writeWebErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeWebJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Service) handleWebNotifyLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	writeWebJSON(w, http.StatusOK, s.ListNotifyDeliveries(sess.UserID))
}

func (s *Service) handleWebAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit <= 0 {
		limit = 40
	}
	if limit > 100 {
		limit = 100
	}
	f := AuditFilter{
		Tool:     strings.TrimSpace(q.Get("tool")),
		Server:   strings.TrimSpace(q.Get("server")),
		Source:   strings.TrimSpace(q.Get("source")),
		Decision: strings.TrimSpace(q.Get("decision")),
		Keyword:  strings.TrimSpace(q.Get("keyword")),
		Limit:    limit,
		Offset:   offset,
	}
	raw, total := s.audit.QueryFilterWithTotal(f)
	rows := make([]WebAuditRow, 0, len(raw))
	for _, e := range raw {
		rows = append(rows, WebAuditRow{
			ID: e.ID, Time: e.Time, Source: e.Source, Tool: e.Tool, Server: e.Server,
			Decision: e.Decision, Reason: clip(e.Reason, 160), Ms: e.Ms,
			Params: clip(e.Params, 200),
		})
	}
	writeWebJSON(w, http.StatusOK, map[string]any{
		"items": rows, "total": total, "limit": limit, "offset": offset,
	})
}

func (s *Service) handleWebPipelineRuns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 40
	}
	if limit > 100 {
		limit = 100
	}
	list := s.ListPipelineRuns("", limit)
	if list == nil {
		list = []PipelineRunSummary{}
	}
	writeWebJSON(w, http.StatusOK, list)
}

func (s *Service) handleWebPipelineRunItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/web/pipeline-runs/"), "/")
	if id == "" {
		writeWebErr(w, http.StatusNotFound, "未找到")
		return
	}
	run, err := s.GetPipelineRun(id)
	if err != nil {
		writeWebErr(w, http.StatusNotFound, "运行不存在")
		return
	}
	writeWebJSON(w, http.StatusOK, sanitizePipelineRunForWeb(run))
}

type webStageBrief struct {
	Name   string         `json:"name"`
	Status string         `json:"status"`
	Tasks  []webTaskBrief `json:"tasks"`
}

type webTaskBrief struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Type   string `json:"type,omitempty"`
}

type webPipelineRunView struct {
	ID           string          `json:"id"`
	PipelineID   string          `json:"pipelineId"`
	PipelineName string          `json:"pipelineName"`
	Status       string          `json:"status"`
	Trigger      string          `json:"trigger,omitempty"`
	Actor        string          `json:"actor,omitempty"`
	StartedAt    string          `json:"startedAt,omitempty"`
	FinishedAt   string          `json:"finishedAt,omitempty"`
	CurrentStage string          `json:"currentStage,omitempty"`
	Error        string          `json:"error,omitempty"`
	Stages       []webStageBrief `json:"stages,omitempty"`
}

func sanitizePipelineRunForWeb(run PipelineRun) webPipelineRunView {
	out := webPipelineRunView{
		ID: run.ID, PipelineID: run.PipelineID, PipelineName: run.PipelineName,
		Status: run.Status, Trigger: run.Trigger, Actor: run.Actor,
		StartedAt: run.StartedAt, FinishedAt: run.FinishedAt,
		CurrentStage: run.CurrentStage, Error: clip(run.Error, 240),
	}
	for _, st := range run.Stages {
		brief := webStageBrief{Name: st.Name, Status: st.Status, Tasks: []webTaskBrief{}}
		for _, t := range st.Tasks {
			brief.Tasks = append(brief.Tasks, webTaskBrief{Name: t.Name, Status: t.Status, Type: t.Type})
		}
		out.Stages = append(out.Stages, brief)
	}
	return out
}

type webGateDetail struct {
	PipelineGateInfo
	Run *webPipelineRunView `json:"run,omitempty"`
}

func (s *Service) enrichGateDetail(g PipelineGateInfo) webGateDetail {
	out := webGateDetail{PipelineGateInfo: g}
	if run, err := s.GetPipelineRun(g.RunID); err == nil {
		v := sanitizePipelineRunForWeb(run)
		out.Run = &v
	}
	return out
}

// WebPasskeyView 通行密钥公开信息
type WebPasskeyView struct {
	ID             string `json:"id"`
	Name           string `json:"name,omitempty"`
	BackupEligible bool   `json:"backupEligible,omitempty"`
}

func passkeyID(c webauthn.Credential) string {
	return base64.RawURLEncoding.EncodeToString(c.ID)
}

func (s *Service) listWebPasskeys(userID string) ([]WebPasskeyView, error) {
	u, ok := s.findWebUserByID(userID)
	if !ok {
		return nil, wrapErr("[notfound]", "用户不存在")
	}
	creds := decodeWebAuthnCreds(u.WebAuthnCreds)
	out := make([]WebPasskeyView, 0, len(creds))
	for i, c := range creds {
		out = append(out, WebPasskeyView{
			ID:             passkeyID(c),
			Name:           "通行密钥 " + strconv.Itoa(i+1),
			BackupEligible: c.Flags.BackupEligible,
		})
	}
	return out, nil
}

func (s *Service) deleteWebPasskey(userID, credID string) error {
	credID = strings.TrimSpace(credID)
	if credID == "" {
		return wrapErr("[denied]", "缺少通行密钥 ID")
	}
	u, ok := s.findWebUserByID(userID)
	if !ok {
		return wrapErr("[notfound]", "用户不存在")
	}
	creds := decodeWebAuthnCreds(u.WebAuthnCreds)
	kept := make([]webauthn.Credential, 0, len(creds))
	found := false
	for _, c := range creds {
		id := passkeyID(c)
		alt := base64.StdEncoding.EncodeToString(c.ID)
		if id == credID || alt == credID {
			found = true
			continue
		}
		kept = append(kept, c)
	}
	if !found {
		return wrapErr("[notfound]", "通行密钥不存在")
	}
	return s.updateWebUserCreds(userID, encodeWebAuthnCreds(kept))
}

func (s *Service) handleWebAuthnCredentials(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	list, err := s.listWebPasskeys(sess.UserID)
	if err != nil {
		writeWebErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if list == nil {
		list = []WebPasskeyView{}
	}
	writeWebJSON(w, http.StatusOK, list)
}

func (s *Service) handleWebAuthnCredentialItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete && r.Method != http.MethodPost {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	sess, ok := s.webSessionFromRequest(r)
	if !ok {
		writeWebErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/web/webauthn/credentials/"), "/")
	if id == "" {
		writeWebErr(w, http.StatusNotFound, "未找到")
		return
	}
	if err := s.deleteWebPasskey(sess.UserID, id); err != nil {
		writeWebErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeWebJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Service) handleWebOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeWebErr(w, http.StatusMethodNotAllowed, "方法不允许")
		return
	}
	ov := s.buildWebOverview()
	st := s.GetWebConsoleSettings()
	writeWebJSON(w, http.StatusOK, map[string]any{
		"vaultLocked":      ov.VaultLocked,
		"digest":           ov.Digest,
		"pendingApprovals": ov.PendingApprovals,
		"pendingGates":     ov.PendingGates,
		"timedOut":         ov.TimedOut,
		"recentFailed":     ov.RecentFailed,
		"recentAudit":      ov.RecentAudit,
		"stats7d":          ov.Stats7d,
		"serverTime":       time.Now().Format(time.RFC3339),
		"requirePasskey":   st.RequirePasskey,
		"webOnline":        true,
		"locked":           crypto.IsLocked(),
		"publicOrigin":     st.PublicOrigin,
		"rpId":             st.RPID,
	})
}
