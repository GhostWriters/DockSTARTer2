package logger

import (
	"context"
	"testing"

	"DockSTARTer2/internal/console"
)

// TestSessionLevel checks a task box or console command shows the levels its
// session's flags pick, and the log panels' broadcast stays at Debug.
func TestSessionLevel(t *testing.T) {
	f := console.NewSessionFlags()
	ctx := console.WithSessionFlags(context.Background(), f)
	box := &TUIHandler{level: LevelVar}
	f.Set(false, false, false, 0)
	if box.Enabled(ctx, LevelInfo) || !box.Enabled(ctx, LevelNotice) {
		t.Error("with no flags, Info shows or Notice doesn't")
	}
	f.Set(false, false, false, 1)
	if !box.Enabled(ctx, LevelInfo) || box.Enabled(ctx, LevelDebug) {
		t.Error("with VERBOSE, Info doesn't show or Debug does")
	}
	f.Set(false, false, true, 0)
	if !box.Enabled(ctx, LevelDebug) {
		t.Error("with DEBUG, Debug doesn't show")
	}
	f.Set(false, false, false, 0)
	if panels := (&TUIHandler{level: LevelDebug, global: true}); !panels.Enabled(ctx, LevelDebug) {
		t.Error("the log panels lost Debug lines")
	}
}
