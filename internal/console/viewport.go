package console

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"

	"DockSTARTer2/internal/basicterm"
)

// historyMax is how many of the printed lines a Viewport keeps.
const historyMax = 10000

// Viewport shows compose's progress on the terminal in a full-screen view that
// scrolls, below the lines printed before it. Once closed, what the view showed since
// it opened is printed to the main screen. It's also the console logger's output
// (Write). Without a terminal it only prints. The zero value is one that isn't started.
type Viewport struct {
	mu      sync.Mutex // taken after termMu where both are
	started bool
	prog    *tea.Program // the view, nil while it's closed

	history  []string // the lines printed, the latest historyMax
	dumpFrom int      // the first of history printed since the view opened
	compose  []string // compose's lines, as last given to UpdateLines
}

// GlobalViewport is this process's viewport.
var GlobalViewport = &Viewport{}

// Start makes vp keep the lines printed from now on, for a view opened later, if
// there's a terminal to open one on. stop closes the view and ends that.
func (vp *Viewport) Start() (stop func()) {
	if w, h := GetTerminalSize(); IsTTY() && w > 0 && h > 0 {
		vp.mu.Lock()
		vp.started = true
		vp.mu.Unlock()
	}
	return func() {
		vp.Deactivate()
		vp.mu.Lock()
		defer vp.mu.Unlock()
		vp.started, vp.history = false, nil
	}
}

// Write prints log lines: in the view while it's open, otherwise on stderr. The caller
// holds the terminal (LockTerminal).
func (vp *Viewport) Write(p []byte) (int, error) {
	if vp.add(strings.Split(strings.TrimSuffix(string(p), "\n"), "\n")) {
		return len(p), nil
	}
	return basicterm.Lines{To: os.Stderr}.Write(p)
}

// add keeps lines that are printed and shows them in the view, reporting whether it's
// open.
func (vp *Viewport) add(lines []string) bool {
	vp.mu.Lock()
	vp.keep(lines)
	prog := vp.prog
	vp.mu.Unlock()
	if prog == nil {
		return false
	}
	prog.Send(cliAppendMsg{lines: lines})
	return true
}

// keep adds lines to the history. The caller holds vp.mu.
func (vp *Viewport) keep(lines []string) {
	if !vp.started {
		return
	}
	vp.history = append(vp.history, lines...)
	if drop := len(vp.history) - historyMax; drop > 0 {
		vp.history = slices.Clone(vp.history[drop:])
		vp.dumpFrom = max(vp.dumpFrom-drop, 0)
	}
}

// Activate opens the view, scrolled to the end of the lines printed so far.
func (vp *Viewport) Activate() {
	vp.mu.Lock()
	defer vp.mu.Unlock()
	if !vp.started || vp.prog != nil {
		return
	}

	// The alternate screen without the cursor position saved: closing it leaves the
	// main screen blank rather than as it was. Bubble Tea isn't told about it, so it
	// doesn't write its own sequences.
	fmt.Fprint(os.Stderr, "\033[?47h\033[H\033[2J")

	model := newCLIViewportModel(vp.history)
	// The detected profile (see ToProfile) rather than Bubble Tea's own guess, so the
	// view's colors are those of what's printed directly.
	opts := []tea.ProgramOption{tea.WithOutput(os.Stderr), tea.WithColorProfile(GetPreferredProfile())}
	if basicterm.Active() {
		opts = append(opts, tea.WithOutput(basicterm.NewFile(os.Stderr)), tea.WithEnvironment(basicterm.Environ(os.Environ())))
	}
	prog := tea.NewProgram(model, opts...)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_, _ = prog.Run()
	}()

	select {
	case <-model.readyCh:
		vp.prog, vp.dumpFrom, vp.compose = prog, len(vp.history), nil
	case <-ended:
		// It can't run here: everything is printed directly.
		vp.started = false
		fmt.Fprint(os.Stderr, "\033[?47l")
	}
}

// Deactivate closes the view and prints what it showed since it opened, compose's
// lines last, to the main screen.
func (vp *Viewport) Deactivate() {
	LockTerminal()
	defer UnlockTerminal()
	vp.mu.Lock()
	defer vp.mu.Unlock()
	if vp.prog == nil {
		return
	}
	vp.prog.Quit()
	vp.prog.Wait()
	vp.prog = nil
	fmt.Fprint(os.Stderr, "\033[?47l")
	for _, line := range slices.Concat(vp.history[vp.dumpFrom:], vp.compose) {
		fmt.Fprint(os.Stderr, ToProfile(line)+"\r\n")
	}
	vp.keep(vp.compose)
}

// UpdateLines replaces compose's lines in the view.
func (vp *Viewport) UpdateLines(lines []string) {
	vp.mu.Lock()
	vp.compose = slices.Clone(lines)
	prog := vp.prog
	vp.mu.Unlock()
	if prog != nil {
		prog.Send(cliSetLinesMsg{lines: lines})
	}
}

// IsStarted reports whether vp opens a view when activated.
func (vp *Viewport) IsStarted() bool {
	vp.mu.Lock()
	defer vp.mu.Unlock()
	return vp.started
}

// IsActive reports whether the view is open.
func (vp *Viewport) IsActive() bool {
	vp.mu.Lock()
	defer vp.mu.Unlock()
	return vp.prog != nil
}
