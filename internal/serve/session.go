package serve

import (
	"context"
	"net"
	"time"

	"DockSTARTer2/internal/logger"
	"DockSTARTer2/internal/sessionlocks"
	"DockSTARTer2/internal/tui"
)

// closeWhenAsked calls closeSession when the server stops, which ends its
// context, or when the session with the given ID has been asked to disconnect.
// name is the session's in the log. It returns when the session is over.
func closeWhenAsked(server, session context.Context, id, name string, closeSession func()) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-session.Done():
			return
		case <-server.Done():
			logger.Info(server, "The server is stopping — closing %s.", name)
			closeSession()
			return
		case <-ticker.C:
			if sessionlocks.Sessions.SessionDisconnectRequested(id) {
				logger.Info(server, "Disconnect requested — closing %s.", name)
				closeSession()
				return
			}
		}
	}
}

// windowSizes returns a channel with a session's size, then with each change
// to it until ctx is done. size returns a change's width and height.
func windowSizes[T any](ctx context.Context, width, height int, changes <-chan T, size func(T) (width, height int)) <-chan tui.WindowSizeEvent {
	sizes := make(chan tui.WindowSizeEvent, 8)
	go func() {
		defer close(sizes)
		for {
			select {
			case <-ctx.Done():
				return
			case sizes <- tui.WindowSizeEvent{Width: width, Height: height}:
			}
			select {
			case <-ctx.Done():
				return
			case change, ok := <-changes:
				if !ok {
					return
				}
				width, height = size(change)
			}
		}
	}()
	return sizes
}

// formatIP strips the port from an addr string like "192.168.1.10:54321"
// and returns just the IP. Falls back to the raw string on parse failure.
func formatIP(addr string) string {
	if addr == "" {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}
