//go:build windows

package serve

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// detached runs the daemon without a console, so it outlives the one it was
// started from.
func detached() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
}
