//go:build !windows

package sessionlocks

import (
	"os"
	"syscall"

	"github.com/gofrs/flock"

	"DockSTARTer2/internal/process"
)

// ProcessExists reports whether a process with the given PID is running.
func ProcessExists(pid int) bool {
	return process.Exists(pid)
}

// signalProcess on Unix sends SIGTERM for a graceful stop of the session TUI.
func signalProcess(proc *os.Process) error {
	return proc.Signal(syscall.SIGTERM)
}

// removeLocked removes the file f has locked, then gives up the lock, so
// nobody can lock the file while it is on its way out.
func removeLocked(f *flock.Flock) {
	_ = os.Remove(f.Path())
	_ = f.Unlock()
}

// saveProcLocked writes this process's record and has it locked before there
// is anything to read: an unlocked record counts as left behind. Caller must
// already hold m.mu.
func (m *SessionManager) saveProcLocked() error {
	if m.procFlock == nil {
		m.procFlock = lockShared(procPath(m.proc.PID))
	}
	return writeTomlFile(procPath(m.proc.PID), m.proc)
}
