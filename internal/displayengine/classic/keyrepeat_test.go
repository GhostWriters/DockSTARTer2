package classic

import (
	"testing"
	"time"
)

func TestKeyRepeatGuard(t *testing.T) {
	var g KeyRepeatGuard
	if !g.Fresh("delete") {
		t.Fatal("first event = repeat; want fresh")
	}
	if g.Fresh("delete") {
		t.Error("event right after = fresh; want a repeat")
	}
	if !g.Fresh("other") {
		t.Error("another key's first event = repeat; want fresh")
	}
	// A quiet gap makes the next event fresh again.
	g.last["delete"] = time.Now().Add(-KeyRepeatGap)
	if !g.Fresh("delete") {
		t.Error("event after the gap = repeat; want fresh")
	}
}
