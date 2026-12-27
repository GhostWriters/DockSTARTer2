package tui

import (
	"testing"
	"time"
)

// TestWaitForActiveSessions checks it waits until every session's cleanup is done.
func TestWaitForActiveSessions(t *testing.T) {
	sessionsWG.Add(2)
	waited := make(chan struct{})
	go func() {
		WaitForActiveSessions()
		close(waited)
	}()
	for running := 2; running > 0; running-- {
		select {
		case <-waited:
			t.Fatalf("returned with %d sessions left", running)
		case <-time.After(50 * time.Millisecond):
		}
		sessionsWG.Done()
	}
	select {
	case <-waited:
	case <-time.After(time.Second):
		t.Fatal("still waiting after the last session")
	}
}
