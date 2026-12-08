package logger

import (
	"strconv"
	"testing"
)

func TestLineQueueTakesInBoundedBatches(t *testing.T) {
	q := newLineQueue()
	total := 2*maxTakeLines + 5
	for i := range total {
		q.push(LogLine{Text: strconv.Itoa(i)})
	}
	next := 0
	for _, want := range []int{maxTakeLines, maxTakeLines, 5, 0} {
		lines, _ := q.take()
		if len(lines) != want {
			t.Fatalf("take = %d lines, want %d", len(lines), want)
		}
		for _, l := range lines {
			if l.Text != strconv.Itoa(next) {
				t.Fatalf("line %q, want %d: oldest first, none lost", l.Text, next)
			}
			next++
		}
	}
	// With lines dropped, the notice leading the batch counts toward its cap.
	for i := range maxQueuedLines + 1 {
		q.push(LogLine{Text: strconv.Itoa(i)})
	}
	if lines, _ := q.take(); len(lines) != maxTakeLines || lines[0].Text != "[1 log line dropped]" {
		t.Errorf("take with a drop = %d lines led by %q, want %d led by the notice", len(lines), lines[0].Text, maxTakeLines)
	}
	for { // drain the rest
		if lines, _ := q.take(); len(lines) == 0 {
			break
		}
	}
	q.close()
	if _, finished := q.take(); !finished {
		t.Error("closed and empty queue isn't finished")
	}
}
