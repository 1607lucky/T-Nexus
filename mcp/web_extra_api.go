package mcp

import (
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/go-webauthn/webauthn/webauthn"
)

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
