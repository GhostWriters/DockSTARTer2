// Package linebatch is the queue between a running command and the screen. The
// command writes lines and replaces its live output; the screen takes
// everything queued in one go, in order, so a burst of output reaches it as one
// update instead of one message, and one full redraw, per line.
package linebatch

import (
	"bytes"
	"io"
	"strings"
	"sync"
)

const (
	// maxQueued caps the lines waiting to be taken. Past it Write blocks, as a
	// pipe does, so a stalled screen can't grow memory without limit.
	maxQueued = 10_000
	// maxLineBytes ends an unterminated line that grows past it.
	maxLineBytes = 64 * 1024
)

// Item is one entry taken from the queue: lines to add, or, with Replace set,
// live output replacing the previous live output. Plain lines are shown as they
// are; the others (Styled's, and live output) are read for style tags.
type Item struct {
	Lines   []string
	Replace bool
	Plain   bool
}

// Writer queues a command's output until Next takes it.
type Writer struct {
	mu            sync.Mutex
	cond          *sync.Cond
	items         []Item
	queued        int
	partial       []byte
	styledPartial []byte
	// cut and styledCut report whether each kind's last line was ended early at
	// maxLineBytes, so the newline that ends it in the source isn't a line too.
	cut       bool
	styledCut bool
	closed    bool
	discard   bool // nobody takes the output any more (see Discard)
	err       error
}

// styledWriter is Styled's writer: lines into the same queue, read for style tags.
type styledWriter struct{ w *Writer }

func (s styledWriter) Write(b []byte) (int, error) { return s.w.write(b, false) }

// Styled returns a writer into the same queue for text with style tags to read,
// kept in order with everything else written.
func (w *Writer) Styled() io.Writer { return styledWriter{w} }

// New returns an empty, open Writer.
func New() *Writer {
	w := &Writer{}
	w.cond = sync.NewCond(&w.mu)
	return w
}

// Write queues the complete lines in p together, as plain lines; an unterminated
// tail waits for the rest of its line. It blocks while the queue is full.
func (w *Writer) Write(p []byte) (int, error) { return w.write(p, true) }

// write is Write, for styled lines unless plain is set, each kind keeping its own
// unterminated tail.
func (w *Writer) write(p []byte, plain bool) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for w.queued >= maxQueued && !w.closed && !w.discard {
		w.cond.Wait()
	}
	if w.closed {
		return 0, io.ErrClosedPipe
	}
	if w.discard {
		return len(p), nil
	}
	partial, cut := &w.partial, &w.cut
	if !plain {
		partial, cut = &w.styledPartial, &w.styledCut
	}
	data := append(*partial, p...)
	// A lone \r may be the start of a \r\n split across writes: it waits, still cut.
	if *cut && len(data) > 0 && string(data) != "\r" {
		if bytes.HasPrefix(data, []byte("\r\n")) {
			data = data[2:]
		} else if data[0] == '\n' {
			data = data[1:]
		}
		*cut = false
	}
	var lines []string
	for {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			break
		}
		lines = append(lines, strings.TrimSuffix(string(data[:i]), "\r"))
		data = data[i+1:]
	}
	if len(data) > maxLineBytes {
		lines = append(lines, string(data))
		data, *cut = nil, true
	}
	*partial = append([]byte(nil), data...)
	w.addLines(lines, plain)
	return len(p), nil
}

// Replace queues lines as the new live output. Live output still waiting is
// dropped, since this replaces it anyway. It never blocks.
func (w *Writer) Replace(lines []string) {
	lines = append([]string(nil), lines...)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.discard {
		return
	}
	if n := len(w.items); n > 0 && w.items[n-1].Replace {
		w.items[n-1].Lines = lines
	} else {
		w.items = append(w.items, Item{Lines: lines, Replace: true})
	}
	w.cond.Broadcast()
}

// Discard drops what's queued and everything written from now on, for when nobody
// will take it: the command isn't held up by a full queue.
func (w *Writer) Discard() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.discard = true
	w.items, w.queued, w.partial, w.styledPartial = nil, 0, nil, nil
	w.cond.Broadcast()
}

// Close ends the output; Next reports done once everything queued is taken.
// It always returns nil.
func (w *Writer) Close() error {
	w.CloseWithError(nil)
	return nil
}

// CloseWithError is Close with an error for Next to report with done.
func (w *Writer) CloseWithError(err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	if len(w.partial) > 0 && (!w.cut || string(w.partial) != "\r") {
		w.addLines([]string{strings.TrimSuffix(string(w.partial), "\r")}, true)
		w.partial = nil
	}
	if len(w.styledPartial) > 0 && (!w.styledCut || string(w.styledPartial) != "\r") {
		w.addLines([]string{strings.TrimSuffix(string(w.styledPartial), "\r")}, false)
		w.styledPartial = nil
	}
	w.closed, w.err = true, err
	w.cond.Broadcast()
}

// addLines appends lines to the queue, joining the run of the same kind at its end.
// Callers hold mu.
func (w *Writer) addLines(lines []string, plain bool) {
	if len(lines) == 0 {
		return
	}
	if n := len(w.items); n > 0 && !w.items[n-1].Replace && w.items[n-1].Plain == plain {
		w.items[n-1].Lines = append(w.items[n-1].Lines, lines...)
	} else {
		w.items = append(w.items, Item{Lines: lines, Plain: plain})
	}
	w.queued += len(lines)
	w.cond.Broadcast()
}

// Next blocks until something is queued or the output has ended, then returns
// everything queued, in order. done is true, with no items, once the output
// has ended and everything has been taken; err is CloseWithError's then.
func (w *Writer) Next() (items []Item, done bool, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for len(w.items) == 0 && !w.closed {
		w.cond.Wait()
	}
	items, w.items = w.items, nil
	w.queued = 0
	w.cond.Broadcast()
	if len(items) > 0 {
		return items, false, nil
	}
	return nil, true, w.err
}
