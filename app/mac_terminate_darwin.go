//go:build darwin

package app

/*
#cgo LDFLAGS: -framework Cocoa -framework Foundation
void tnexusInstallAppTerminateHook(void);
*/
import "C"

import "sync"

var (
	appRefMu sync.Mutex
	appRef   *App
)

func bindAppRef(a *App) {
	appRefMu.Lock()
	appRef = a
	appRefMu.Unlock()
}

//export tnexusGoMarkAppTerminate
func tnexusGoMarkAppTerminate() {
	markAppTerminateIntent()
}

func installMacAppTerminateHook() {
	C.tnexusInstallAppTerminateHook()
}
