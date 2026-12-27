// Package selection provides shared text-selection utilities for single-line and
// multi-line inputs: a multi-click tracker and a word-boundary helper.
package selection

import (
	"slices"
	"time"
	"unicode"
)

// MultiClickWindow is the longest time between the clicks of a double-click.
const MultiClickWindow = 400 * time.Millisecond

// ClickTracker detects multi-click sequences (double-click, triple-click, etc.)
// based on position proximity and timing.
type ClickTracker[Position comparable] struct {
	lastTime time.Time
	last     Position
	count    int
}

// Track records a click at the given position and returns the click count
// (1 = single, 2 = double, 3 = triple, …). Resets to 1 when the position changes
// or when the time since the last click exceeds MultiClickWindow.
func (t *ClickTracker[Position]) Track(at Position) int {
	now := time.Now()
	if t.count > 0 && at == t.last && now.Sub(t.lastTime) <= MultiClickWindow {
		t.count++
	} else {
		t.count = 1
	}
	t.lastTime = now
	t.last = at
	return t.count
}

// Reset clears the click sequence.
func (t *ClickTracker[Position]) Reset() { t.count = 0 }

// WordBoundsAt returns the [start, end) of the word at col in line, words being separated
// by whitespace and separators. Returns (col, col) if col is on one of those.
func WordBoundsAt(line []rune, col int, separators ...rune) (start, end int) {
	n := len(line)
	if n == 0 || col >= n {
		return col, col
	}
	between := func(r rune) bool { return unicode.IsSpace(r) || slices.Contains(separators, r) }
	if between(line[col]) {
		return col, col
	}
	start = col
	for start > 0 && !between(line[start-1]) {
		start--
	}
	end = col
	for end < n && !between(line[end]) {
		end++
	}
	return start, end
}
