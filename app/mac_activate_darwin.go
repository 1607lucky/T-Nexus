//go:build darwin

package app

/*
#cgo LDFLAGS: -framework Cocoa
void tnexusActivateMainWindow(void);
*/
import "C"

func nativeActivateMainWindow() {
	C.tnexusActivateMainWindow()
}
