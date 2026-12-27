//go:build windows

package sessionlocks

import (
	"os"

	"github.com/gofrs/flock"

	"DockSTARTer2/internal/process"
)

// ProcessExists reports whether a process with the given PID is running.
func ProcessExists(pid int) bool {
	return process.Exists(pid)
}

// signalProcess on Windows uses a forceful Kill since there is no native SIGTERM.
func signalProcess(proc *os.Process) error {
	return proc.Kill()
}

// removeLocked gives up f's lock and removes the file. An open file can't be
// removed on Windows, by its holder or after somebody else has opened it.
func removeLocked(f *flock.Flock) {
	_ = f.Unlock()
	_ = os.Remove(f.Path())
}

// saveProcLocked writes this process's record. Nobody can write to a locked
// file on Windows, so the lock is taken again afterward. Caller must already
// hold m.mu.
func (m *SessionManager) saveProcLocked() error {
	if m.procFlock != nil {
		_ = m.procFlock.Unlock()
	}
	err := writeTomlFile(procPath(m.proc.PID), m.proc)
	m.procFlock = lockShared(procPath(m.proc.PID))
	return err
}
