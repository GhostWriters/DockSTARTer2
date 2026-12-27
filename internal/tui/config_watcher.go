package tui

import (
	"context"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/fsnotify/fsnotify"

	"DockSTARTer2/internal/config"
	"DockSTARTer2/internal/displayengine"
	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/paths"
)

// startConfigWatcher watches the config file until ctx is done, for changes that
// other processes and sessions make. send gets a ConfigChangedMsg with each. A file
// that can't be read is left alone: it may be half written.
//
// It watches the folder: a file replaced by another one would drop out of sight.
func startConfigWatcher(ctx context.Context, send func(tea.Msg)) {
	dir, name := filepath.Split(paths.GetConfigFilePath())
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		logger.Debug(ctx, "config watcher unavailable: %v", err)
		return
	}
	if err := watcher.Add(dir); err != nil {
		logger.Debug(ctx, "config watcher: cannot watch %s: %v", dir, err)
		watcher.Close()
		return
	}

	go func() {
		defer logger.Recover(ctx)
		defer watcher.Close()

		// One save can be several events.
		const settle = 500 * time.Millisecond
		var changed <-chan time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if filepath.Base(event.Name) == name &&
					(event.Has(fsnotify.Write) || event.Has(fsnotify.Create) || event.Has(fsnotify.Rename)) {
					changed = time.After(settle)
				}
			case <-changed:
				changed = nil
				if conf, err := config.TryLoadAppConfig(); err == nil {
					send(displayengine.ConfigChangedMsg{Config: conf})
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				logger.Debug(ctx, "config watcher error: %v", err)
			}
		}
	}()
}
