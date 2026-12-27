//go:build !windows

package serve

import "syscall"

// detached puts the daemon in a session of its own, away from the terminal.
func detached() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
