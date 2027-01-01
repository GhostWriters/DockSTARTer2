//go:build windows

package sessionlocks

import "os"

// detectTerminal returns a terminal identifier string.
// XTVERSION detection is not supported on Windows; it uses TERM_PROGRAM/TERM.
func detectTerminal() (name string, conPTY bool) {
	return joinTerminal(os.Getenv("TERM_PROGRAM")), false
}
