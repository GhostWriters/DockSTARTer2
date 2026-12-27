package console

import (
	"fmt"
	"slices"
	"testing"
)

func TestViewportKeep(t *testing.T) {
	vp := &Viewport{}
	vp.add([]string{"before"})
	if len(vp.history) != 0 {
		t.Errorf("a viewport that isn't started kept %q", vp.history)
	}

	vp.started = true
	vp.add([]string{"one", "", "two"})
	if want := []string{"one", "", "two"}; !slices.Equal(vp.history, want) {
		t.Errorf("kept %q, want %q", vp.history, want)
	}

	// Lines dropped from the front take what the view starts at along.
	vp.dumpFrom = 3
	var many []string
	for i := range historyMax - 1 {
		many = append(many, fmt.Sprint(i))
	}
	vp.add(many)
	if len(vp.history) != historyMax || vp.dumpFrom != 1 || vp.history[vp.dumpFrom] != "0" {
		t.Errorf("%d lines, the view's from %d (%q); want %d from 1", len(vp.history), vp.dumpFrom, vp.history[vp.dumpFrom], historyMax)
	}
	vp.add(many)
	if vp.dumpFrom != 0 {
		t.Errorf("the view's lines start at %d once some are dropped, want 0", vp.dumpFrom)
	}
}
