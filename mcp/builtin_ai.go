package mcp

import "TNexus/mcp/builtinai"

type builtinAIRuntime = builtinai.Runtime

func (s *Service) ensureBuiltinAIRuntime() {
	s.lifeMu.Lock()
	defer s.lifeMu.Unlock()
	if s.builtinAI == nil {
		s.builtinAI = builtinai.NewRuntime()
	}
}
