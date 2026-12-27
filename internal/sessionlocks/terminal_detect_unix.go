//go:build !windows

package sessionlocks

import (
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/term"

	"DockSTARTer2/internal/basicterm"
)

// deviceAttributes matches the answer to the question every terminal answers.
var deviceAttributes = regexp.MustCompile("\x1b\\[\\?[0-9;]*c")

// queryXTVersion asks the terminal for its name and version (XTVERSION), such
// as "WezTerm 20240203". It returns "" for one that doesn't say, or if stdout
// isn't a terminal.
func queryXTVersion() string {
	fd := int(os.Stdout.Fd())
	if !term.IsTerminal(fd) {
		return ""
	}

	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return ""
	}
	defer func() { _ = term.Restore(fd, oldState) }()

	// Closing it on timeout ends the goroutine's Read, so it doesn't linger and
	// consume keystrokes from later prompts.
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return ""
	}
	defer tty.Close()

	// Terminals answer in order, so the device attributes tell that no name is
	// coming without waiting for it.
	if _, err := os.Stdout.WriteString("\x1b[>q\x1b[c"); err != nil {
		return ""
	}

	answer := make(chan string, 1)
	go func() {
		var got []byte
		buf := make([]byte, 128)
		for !deviceAttributes.Match(got) {
			n, err := tty.Read(buf)
			got = append(got, buf[:n]...)
			if err != nil {
				break
			}
		}
		answer <- string(got)
	}()

	select {
	case a := <-answer:
		return parseXTVersion(a)
	case <-time.After(250 * time.Millisecond):
		return ""
	}
}

// parseXTVersion extracts the terminal name from a DCS response.
// Input: \033P>|TerminalName Version\033\\ → "TerminalName Version"
func parseXTVersion(response string) string {
	_, s, ok := strings.Cut(response, ">|")
	if !ok {
		return ""
	}
	if i := strings.IndexAny(s, "\x1b\a"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// detectTerminal returns a terminal identifier string in the form
// "TerminalName/TERM" using XTVERSION query, TERM_PROGRAM, and TERM env vars.
func detectTerminal() string {
	if basicterm.Active() {
		return joinTerminal(basicterm.Own().String())
	}
	if name := queryXTVersion(); name != "" {
		return joinTerminal(name)
	}
	return joinTerminal(os.Getenv("TERM_PROGRAM"))
}
