package console

import (
	"os"

	"golang.org/x/term"
)

// GetTerminalSize returns the size of the terminal that stdout, or else stderr, is on, 0
// and 0 without one.
func GetTerminalSize() (width, height int) {
	for _, f := range []*os.File{os.Stdout, os.Stderr} {
		if w, h, err := term.GetSize(int(f.Fd())); err == nil {
			return w, h
		}
	}
	return 0, 0
}
