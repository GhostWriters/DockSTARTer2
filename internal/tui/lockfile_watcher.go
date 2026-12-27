package tui

import (
	"context"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/fsnotify/fsnotify"

	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
	"DockSTARTer2/internal/sessionlocks"
)

// editLockMsg tells whether someone holds the edit lock.
type editLockMsg struct{ locked bool }

// startLockFileWatcher watches the edit lock until ctx is done. send gets an
// editLockMsg now and on each change.
func startLockFileWatcher(ctx context.Context, send func(tea.Msg)) {
	dir := paths.GetLocksDir()
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		logger.Debug(ctx, "lockfile watcher unavailable: %v", err)
		return
	}
	if err := watcher.Add(dir); err != nil {
		logger.Debug(ctx, "lockfile watcher: cannot watch %s: %v", dir, err)
		watcher.Close()
		return
	}

	go func() {
		defer logger.Recover(ctx)
		defer watcher.Close()
		send(editLockMsg{locked: sessionlocks.Sessions.IsEditLocked()})
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if filepath.Base(event.Name) == "edit.lock" {
					send(editLockMsg{locked: sessionlocks.Sessions.IsEditLocked()})
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				logger.Debug(ctx, "lockfile watcher error: %v", err)
			}
		}
	}()
}
