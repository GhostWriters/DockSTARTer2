// Package basicterm fits output to two terminals that can do little: vncterm,
// the one behind Proxmox's VNC console for a container or a node, and the text
// console of a Linux machine, which is also what the screen of a VM shows.
//
// Both have 8 background and 16 text colors, where bright is the same as bold,
// and report clicks only in mouse mode 1000. vncterm prints the rest of an
// escape sequence it doesn't know as text, and answers no question but a
// secondary device attributes request, so waiting for an answer only costs
// time. A Linux console has a font of at most 512 characters.
package basicterm

import (
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

// Kind is one of the terminals, or None for any other.
type Kind int

const (
	None Kind = iota
	Vncterm
	LinuxConsole
)

// String returns what the terminal is called in logs and session lists.
func (k Kind) String() string {
	switch k {
	case Vncterm:
		return "vncterm"
	case LinuxConsole:
		return "Linux console"
	}
	return ""
}

// terminal is this process's own.
type terminal struct {
	kind Kind
	// font holds the characters a Linux console can show, or is nil if that
	// isn't known.
	font map[rune]bool
}

var own atomic.Pointer[terminal]

func current() terminal {
	if t := own.Load(); t != nil {
		return *t
	}
	return terminal{}
}

// SetOwn records that this process's own terminal, open as fd, is a k.
func SetOwn(k Kind, fd uintptr) {
	t := terminal{kind: k}
	if k == LinuxConsole {
		t.font = readFont(fd)
	}
	own.Store(&t)
}

// Own returns what this process's own terminal is.
func Own() Kind { return current().kind }

// Active reports whether this process's own terminal is one of them.
func Active() bool { return Own() != None }

// Convert fits s, text that is complete in itself, to this process's own
// terminal.
func Convert(s string) string {
	f := filter{terminal: current()}
	return string(f.convert([]byte(s)))
}

// Lines is this process's own terminal for whole lines. They're converted if
// it's one of the terminals here.
type Lines struct{ To io.Writer }

// Write implements io.Writer.
func (l Lines) Write(p []byte) (int, error) {
	if !Active() {
		return l.To.Write(p)
	}
	if _, err := io.WriteString(l.To, Convert(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// File is a terminal in raw mode that everything written to it is converted
// for. It has what Bubble Tea takes for a terminal (x/term's File).
type File struct {
	to *os.File
	mu sync.Mutex
	f  filter
}

// NewFile returns to as a File.
func NewFile(to *os.File) *File { return &File{to: to, f: filter{terminal: current(), raw: true}} }

// Write implements io.Writer.
func (f *File) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.to.Write(f.f.convert(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Read implements io.Reader.
func (f *File) Read(p []byte) (int, error) { return f.to.Read(p) }

// Close implements io.Closer.
func (f *File) Close() error { return f.to.Close() }

// Fd returns the terminal's file descriptor.
func (f *File) Fd() uintptr { return f.to.Fd() }

// Environ returns env with the TERM whose cursor movements both terminals know.
// vncterm's own, "xterm", stands for more than it can do.
func Environ(env []string) []string {
	out := make([]string, 0, len(env)+1)
	for _, e := range env {
		if !strings.HasPrefix(e, "TERM=") {
			out = append(out, e)
		}
	}
	return append(out, "TERM=linux")
}
