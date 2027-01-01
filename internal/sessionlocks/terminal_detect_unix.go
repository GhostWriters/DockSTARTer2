//go:build !windows

package sessionlocks

import (
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"golang.org/x/term"

	"DockSTARTer2/internal/basicterm"
	"DockSTARTer2/internal/terminals"
)

// deviceAttributes matches the answer to the question every terminal answers.
var deviceAttributes = regexp.MustCompile("\x1b\\[\\?([0-9;]*)c")

// answerTimeout is how long a terminal gets to answer.
const answerTimeout = 250 * time.Millisecond

// terminalAnswers is what the terminal said about itself.
type terminalAnswers struct {
	name   string // its name and version, such as "WezTerm 20240203"
	conPTY bool   // it's behind Windows' ConPTY, which can't draw images
}

// askTerminal asks the terminal for its name and version (XTVERSION) and its
// device attributes. Both are empty for one that doesn't say, or if stdout isn't
// a terminal.
func askTerminal() terminalAnswers {
	fd := int(os.Stdout.Fd())
	if !term.IsTerminal(fd) {
		return terminalAnswers{}
	}

	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return terminalAnswers{}
	}
	defer func() { _ = term.Restore(fd, oldState) }()

	// Closing it on timeout ends the goroutine's Read, so it doesn't linger and
	// consume keystrokes from later prompts.
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return terminalAnswers{}
	}
	defer tty.Close()

	// Terminals answer in order, so the device attributes tell that no name is
	// coming without waiting for it.
	if _, err := os.Stdout.WriteString("\x1b[>q\x1b[c"); err != nil {
		return terminalAnswers{}
	}

	return collectAnswers(tty, answerTimeout)
}

// collectAnswers reads the answers to askTerminal's questions, and nothing after
// them. Windows' ConPTY answers the second one itself, before the name comes from the
// terminal around it. Left unread, that would be input for what reads next.
func collectAnswers(tty io.Reader, timeout time.Duration) terminalAnswers {
	answers := make(chan terminalAnswers, 1)
	go func() {
		defer close(answers)
		var got []byte
		buf := make([]byte, 128)
		for {
			n, err := tty.Read(buf)
			got = append(got, buf[:n]...)
			a, complete := parseAnswers(string(got))
			select {
			case <-answers: // the one before, if it wasn't read
			default:
			}
			answers <- a
			if err != nil || complete && (!a.conPTY || a.name != "") {
				return
			}
		}
	}()

	var last terminalAnswers
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case a, ok := <-answers:
			if !ok {
				return last
			}
			last = a
		case <-timer.C:
			select {
			case a, ok := <-answers:
				if ok {
					last = a
				}
			default:
			}
			return last
		}
	}
}

// parseAnswers returns what response says, and whether the device attributes,
// which come last, are in it.
func parseAnswers(response string) (a terminalAnswers, complete bool) {
	a.name = parseXTVersion(response)
	m := deviceAttributes.FindStringSubmatch(response)
	if m == nil {
		return a, false
	}
	info, ok := terminals.LookupDA1(m[1])
	a.conPTY = ok && info.Name == terminals.ConPTY
	return a, true
}

// parseXTVersion extracts the terminal name from a DCS response.
// Input: \033P>|TerminalName Version\033\\ → "TerminalName Version"
func parseXTVersion(response string) string {
	_, s, ok := strings.Cut(response, ">|")
	if !ok {
		return ""
	}
	for _, end := range []string{"\x1b\\", "\a"} {
		if name, _, ok := strings.Cut(s, end); ok {
			return strings.TrimSpace(name)
		}
	}
	return "" // the rest is still to come
}

// detectTerminal returns a terminal identifier string in the form
// "TerminalName/TERM" using XTVERSION query, TERM_PROGRAM, and TERM env vars, and
// whether the terminal is behind Windows' ConPTY.
func detectTerminal() (name string, conPTY bool) {
	if basicterm.Active() {
		return joinTerminal(basicterm.Own().String()), false
	}
	a := askTerminal()
	if a.name == "" {
		a.name = os.Getenv("TERM_PROGRAM")
	}
	return joinTerminal(a.name), a.conPTY
}
