package mcp

import (
	"os"
	"time"

	"TNexus/mcp/gate"
)

type (
	gateVerdict   = gate.Verdict
	approvalNeeds = gate.Needs
)

func isPipelineTool(tool string) bool    { return gate.IsPipelineTool(tool) }
func isDBTool(tool string) bool          { return gate.IsDBTool(tool) }
func classifyDecision(msg string) string { return gate.ClassifyDecision(msg) }
func joinWhy(a, b string) string         { return gate.JoinWhy(a, b) }

func (s *Service) evaluateGlobalAI() (ok bool, decision, reason string) {
	return gate.EvaluateGlobalAI(s.GetSettings(), os.Getenv("TNEXUS_AI_MODE"), time.Now())
}

func (s *Service) armedBypassActive() bool {
	return gate.ArmedBypassActive(s.GetSettings(), time.Now())
}

func (s *Service) approvalTimeout() time.Duration {
	return gate.ApprovalTimeout(s.GetSettings().ApprovalTimeoutSecs)
}

func assessRisk(sub gateSubject, tool, preview string, pipePreview *PipelineApprovalPreview) bool {
	pipeRisky := pipePreview != nil && pipePreview.Risky()
	return gate.AssessRisk(sub.DBTool, sub.Engine, tool, preview, pipeRisky)
}
