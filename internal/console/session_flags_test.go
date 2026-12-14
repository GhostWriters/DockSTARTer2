package console

import (
	"context"
	"testing"
)

// TestSessionFlags checks a session's flags start as the process's, change
// on their own, and reach code through a context; with none, the process's
// flags are read.
func TestSessionFlags(t *testing.T) {
	was := GlobalForce
	t.Cleanup(func() { GlobalForce = was })
	GlobalForce = true

	f := NewSessionFlags()
	if !f.Force() {
		t.Fatal("session flags didn't start as the process's")
	}
	f.Set(true, false, true, 2)
	if !GlobalForce {
		t.Error("changing a session's flags changed the process's")
	}
	ctx := WithSessionFlags(context.Background(), f)
	if ForceFor(ctx) || !AssumeYesFor(ctx) || !SessionFlagsFrom(ctx).Debug() || VerboseLevelFor(ctx) != 2 {
		t.Error("a context doesn't carry its session's flags")
	}
	if !ForceFor(context.Background()) {
		t.Error("with no session, the process's flags aren't read")
	}
	c := f.Copy()
	c.Set(false, true, false, 0)
	if f.Force() || !f.AssumeYes() {
		t.Error("changing a copy changed the session's flags")
	}
}

// TestExpandFlagsMark checks a command line's mark becomes the flags it
// runs with.
func TestExpandFlagsMark(t *testing.T) {
	f := NewSessionFlags()
	f.Set(true, true, false, 2)
	if got := ExpandFlagsMark("ds2"+FlagsMark+" --prune", f); got != "ds2 --verbose=2 --force --yes --prune" {
		t.Errorf("got %q", got)
	}
	f.Set(false, false, false, 0)
	if got := ExpandFlagsMark("ds2"+FlagsMark+" --prune", f); got != "ds2 --prune" {
		t.Errorf("with no flags, got %q", got)
	}
}
