// Package lockfile has the locks that DS2's processes take on files.
package lockfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
)

// Lock takes an exclusive lock on the file at path, creating it if needed. It
// waits for as long as wait while a process, this one included, holds a lock on it.
// unlock releases the lock; ending the process does so as well.
func Lock(path string, wait time.Duration) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f := flock.New(path)
	for deadline := time.Now().Add(wait); ; time.Sleep(20 * time.Millisecond) {
		locked, err := f.TryLock()
		if locked {
			return func() { _ = f.Close() }, nil
		}
		if err == nil && time.Now().Before(deadline) {
			continue
		}
		_ = f.Close()
		if err == nil {
			err = errors.New("in use by another process")
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
}

// IsLocked reports whether any lock (shared or exclusive) is held on the file at path.
func IsLocked(path string) bool {
	// Trying to lock a file that doesn't exist would create it.
	if _, err := os.Stat(path); err != nil {
		return false
	}
	f := flock.New(path)
	defer f.Close()
	locked, err := f.TryLock()
	if err != nil {
		// A file in use can also refuse to open.
		return !errors.Is(err, fs.ErrNotExist)
	}
	return !locked
}
