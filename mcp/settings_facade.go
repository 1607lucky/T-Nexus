package mcp

import "TNexus/mcp/settings"

type Settings = settings.Settings

const (
	AIModeNormal    = settings.AIModeNormal
	AIModeArmed     = settings.AIModeArmed
	AIModeEmergency = settings.AIModeEmergency
)

func loadSettings() Settings        { return settings.Load() }
func saveSettings(s Settings) error { return settings.Save(s) }
func defaultSettings() Settings     { return settings.Default() }
