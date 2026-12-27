//go:build !windows

package exec

import (
	"os/exec"
	"syscall"
)

// detach has cmd run without a controlling terminal.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
