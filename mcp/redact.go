package mcp

import (
	"context"

	"TNexus/mcp/sensitive"
)

func applyRedact(s string, stash func(plain, rule, kind string)) string {
	return sensitive.Apply(s, stash)
}

func (s *Service) redactText(ctx context.Context, text, server string) string {
	if s == nil || s.sensitive == nil {
		return applyRedact(text, nil)
	}
	days := 30
	if st := s.GetSettings(); st.RedactionTTLDays > 0 {
		days = st.RedactionTTLDays
	}
	return applyRedact(text, func(plain, rule, kind string) {
		ent, err := s.sensitive.Capture(plain, rule, kind, server, days)
		if err == nil {
			noteSensID(ctx, ent.ID)
		}
	})
}
