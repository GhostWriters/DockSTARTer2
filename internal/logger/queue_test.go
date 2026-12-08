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
	q.close()
	if _, finished := q.take(); !finished {
		t.Error("closed and empty queue isn't finished")
	}
}
