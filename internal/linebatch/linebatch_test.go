package linebatch

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// drain takes items until done and returns them with the final error.
func drain(t *testing.T, w *Writer) ([]Item, error) {
	t.Helper()
	var all []Item
	for {
		items, done, err := w.Next()
		if done {
			return all, err
		}
		all = append(all, items...)
	}
}

// write writes s to w and fails the test on an error.
func write(t *testing.T, w *Writer, s string) {
	t.Helper()
	if _, err := io.WriteString(w, s); err != nil {
		t.Fatalf("write %q: %v", s, err)
	}
}

// lines flattens the line runs, skipping live output.
func lines(items []Item) []string {
	var out []string
	for _, it := range items {
		if !it.Replace {
			out = append(out, it.Lines...)
		}
	}
	return out
}

// TestConcurrentReadingKeepsEveryLine checks that taking lines while they are
// still being written loses none and keeps their order.
func TestConcurrentReadingKeepsEveryLine(t *testing.T) {
	w := New()
	const n = 500
	go func() {
		for i := range n {
			fmt.Fprintln(w, i)
		}
		w.Close()
	}()
	items, err := drain(t, w)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	got := lines(items)
	if len(got) != n {
		t.Fatalf("got %d lines, want %d", len(got), n)
	}
	for i, line := range got {
		if line != fmt.Sprint(i) {
			t.Fatalf("line %d = %q", i, line)
		}
	}
}

// TestQueuedOutputComesOutInOrder checks one Next returns everything queued,
// line runs joined, live output in its place, and back-to-back live output
// reduced to the newest.
func TestQueuedOutputComesOutInOrder(t *testing.T) {
	w := New()
	write(t, w, "a\nb\n")
	write(t, w, "c\n")
	w.Replace([]string{"live 1"})
	w.Replace([]string{"live 2"})
	write(t, w, "d\n")
	items, done, _ := w.Next()
	want := []Item{
		{Lines: []string{"a", "b", "c"}, Plain: true},
		{Lines: []string{"live 2"}, Replace: true},
		{Lines: []string{"d"}, Plain: true},
	}
	if done || !reflect.DeepEqual(items, want) {
		t.Fatalf("Next = %+v, done %v; want %+v", items, done, want)
	}
}

// TestPartialLinesWaitForTheirEnd checks a line split across writes is queued
// once complete, CRLF endings are trimmed, and Close ends an unterminated tail.
func TestPartialLinesWaitForTheirEnd(t *testing.T) {
	w := New()
	write(t, w, "hel")
	write(t, w, "lo\r\nwor")
	write(t, w, "ld")
	w.Close()
	items, _ := drain(t, w)
	if got := lines(items); !reflect.DeepEqual(got, []string{"hello", "world"}) {
		t.Fatalf("lines = %q", got)
	}
}

// TestCutLineEndsOnce checks that a line ended early at maxLineBytes takes its
// source newline with it, arriving in a later write or not, instead of leaving
// a blank line.
func TestCutLineEndsOnce(t *testing.T) {
	long := strings.Repeat("x", maxLineBytes+1)
	for _, tails := range [][]string{{"\nnext\n"}, {"\r\nnext\n"}, {"\r", "\nnext\n"}} {
		w := New()
		write(t, w, long)
		for _, tail := range tails {
			write(t, w, tail)
		}
		w.Close()
		items, _ := drain(t, w)
		if got := lines(items); !slices.Equal(got, []string{long, "next"}) {
			t.Errorf("tails %q: %d lines, want the long line then next", tails, len(got))
		}
	}
	// A cut line whose \r arrives just before Close leaves no blank line.
	w := New()
	write(t, w, long)
	write(t, w, "\r")
	w.Close()
	if items, _ := drain(t, w); !slices.Equal(lines(items), []string{long}) {
		t.Errorf("cut line, \r, Close: %d lines, want only the long line", len(lines(items)))
	}
	// A long line ended in the same write isn't cut: the blank line after it stays.
	w = New()
	write(t, w, long+"\n\n")
	w.Close()
	if items, _ := drain(t, w); !slices.Equal(lines(items), []string{long, ""}) {
		t.Errorf("long line then a blank one: %d lines, want both", len(lines(items)))
	}
}

// TestErrorComesWithDone checks the close error is reported after the lines,
// and writing after Close fails.
func TestErrorComesWithDone(t *testing.T) {
	w := New()
	want := errors.New("exit status 1")
	write(t, w, "last\n")
	w.CloseWithError(want)
	if _, err := io.WriteString(w, "late\n"); err == nil {
		t.Error("write after close succeeded")
	}
	items, err := drain(t, w)
	if !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
	if got := lines(items); !reflect.DeepEqual(got, []string{"last"}) {
		t.Errorf("lines = %q", got)
	}
}

// TestFullQueueHoldsTheWriter checks the cap: Write blocks until Next makes room.
func TestFullQueueHoldsTheWriter(t *testing.T) {
	w := New()
	wrote := make(chan struct{})
	go func() {
		for i := range maxQueued + 100 {
			fmt.Fprintln(w, i)
		}
		close(wrote)
		w.Close()
	}()
	select {
	case <-wrote:
		t.Fatal("writer finished past the cap without anyone taking lines")
	case <-time.After(100 * time.Millisecond):
	}
	items, _ := drain(t, w)
	if got := len(lines(items)); got != maxQueued+100 {
		t.Errorf("got %d lines, want %d", got, maxQueued+100)
	}
}

// TestDiscardFreesTheWriter checks that a command goes on, its output dropped, once
// nobody takes it any more.
func TestDiscardFreesTheWriter(t *testing.T) {
	w := New()
	wrote := make(chan struct{})
	go func() {
		defer close(wrote)
		for i := range 3 * maxQueued {
			fmt.Fprintln(w, i)
		}
		w.Replace([]string{"live"})
		fmt.Fprint(w, "tail")
		w.CloseWithError(io.ErrUnexpectedEOF)
	}()
	for len(w.queuedLines()) < maxQueued {
		time.Sleep(time.Millisecond)
	}
	w.Discard()
	select {
	case <-wrote:
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting for its lines to be taken")
	}
	if items, err := drain(t, w); len(items) > 0 || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("Next gave %d items and %v, want none and the error it ended with", len(items), err)
	}
}

// queuedLines returns the lines waiting to be taken.
func (w *Writer) queuedLines() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return lines(w.items)
}

// Styled lines keep their place among the plain ones, each run marked, and each
// kind keeps its own unterminated tail.
func TestStyledLinesKeepOrderAndMark(t *testing.T) {
	w := New()
	styled := w.Styled()
	_, _ = w.Write([]byte("a\nb"))
	_, _ = styled.Write([]byte("{{|Var|}}x\n{{y"))
	_, _ = w.Write([]byte("c\n"))
	_, _ = styled.Write([]byte("z\n"))
	_ = w.Close()
	items, _, _ := w.Next()
	type run struct {
		lines string
		plain bool
	}
	var got []run
	for _, it := range items {
		got = append(got, run{strings.Join(it.Lines, "|"), it.Plain})
	}
	want := []run{{"a", true}, {"{{|Var|}}x", false}, {"bc", true}, {"{{yz", false}}
	if !slices.Equal(got, want) {
		t.Errorf("items = %+v, want %+v", got, want)
	}
}
