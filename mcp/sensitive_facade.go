package mcp

import "TNexus/mcp/sensitive"

type (
	SensitiveEntry      = sensitive.SensitiveEntry
	FalsePositiveSample = sensitive.FalsePositiveSample
	SensitiveVault      = sensitive.Vault
)

const (
	SensitiveStatusActive    = sensitive.StatusActive
	SensitiveStatusExpired   = sensitive.StatusExpired
	SensitiveStatusDiscarded = sensitive.StatusDiscarded
)

func loadSensitiveVault() *SensitiveVault { return sensitive.Load() }
