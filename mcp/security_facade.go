package mcp

import "TNexus/mcp/security"

type provenanceBuf = security.Provenance

func newProvenance() *provenanceBuf { return security.NewProvenance() }

func severeNeedsApproval(cmd string) (bool, string) {
	if hit, why := security.SevereNeedsApproval(cmd); hit {
		return true, why
	}
	if why := matchCustomDangerDetail(cmd); why != "" {
		return true, why
	}
	return false, ""
}

func extractOutboundEndpoints(cmd string) []string {
	return security.ExtractOutboundEndpoints(cmd)
}

func hostAllowed(host string, customs []string) bool {
	return security.HostAllowed(host, customs)
}

func (s *Service) checkOutbound(cmd string) (ok bool, reason string, bad []string) {
	st := s.GetSettings()
	return security.CheckOutbound(cmd, st.OutboundAllowlistDisabled, st.OutboundHosts)
}
