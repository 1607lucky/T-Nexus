//go:build !darwin

package app

func bindAppRef(a *App) {}

func installMacAppTerminateHook() {}
