package lockfile

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "locks", "test.lock")
	if IsLocked(path) {
		t.Error("a file that doesn't exist is locked")
	}
	unlock, err := Lock(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !IsLocked(path) {
		t.Error("not locked while the lock is held")
	}
	if _, err := Lock(path, 50*time.Millisecond); err == nil {
		t.Error("got the lock twice")
	}

	time.AfterFunc(50*time.Millisecond, unlock)
	again, err := Lock(path, 10*time.Second)
	if err != nil {
		t.Fatalf("no lock after its release: %v", err)
	}
	again()
	if IsLocked(path) {
		t.Error("still locked after the release")
	}
}
