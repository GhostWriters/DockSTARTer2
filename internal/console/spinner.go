package console

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"charm.land/lipgloss/v2"
	semstyle "github.com/GhostWriters/semstyle/lg"
)

var (
	// SpinnerColor is the ANSI color used for spinner frames in both CLI and TUI contexts.
	SpinnerColor = lipgloss.Color("2") // green

	SpinnerFramesASCII        = []string{"|", "/", "-", "\\"}
	SpinnerFramesTitleASCII   = []string{"|", "/", "-", "\\"}
	SpinnerFramesUnicode      = []string{"⣷", "⣯", "⣟", "⡿", "⢿", "⣻", "⣽", "⣾"}
	SpinnerFramesTitleUnicode = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	cliSpinnerFPS             = time.Second / 4 // fallback; StartSpinner uses SpinnerSpeed if set
	cliSpinnerStyle           = lipgloss.NewStyle().Foreground(SpinnerColor)
)

// termMu serialises all terminal writes (spinner goroutine + log output path).
// Every caller that writes to stderr must hold this while doing clear+write+show
// as a single atomic unit, preventing the goroutine from interleaving.
var termMu sync.Mutex

var activeSpinner struct {
	mu      sync.Mutex
	paused  bool
	visible bool // true if a spinner frame is currently on the line
	active  bool // true while the spinner is running
	frame   int
}

// TitleSpinnerFrames returns the left (clockwise) and right (counter-clockwise) frame
// characters for the current spinner position, using the title spinner frame set.
// The right frame mirrors the left so both appear to spin toward the center.
func TitleSpinnerFrames(frame int, lineCharacters bool) (left, right string) {
	if lineCharacters {
		frames := SpinnerFramesTitleUnicode
		n := len(frames)
		left = frames[frame%n]
		right = frames[(n-frame%n)%n]
	} else {
		frames := SpinnerFramesTitleASCII
		n := len(frames)
		left = frames[frame%n]
		right = frames[(n-frame%n)%n]
	}
	return
}

// tallSpinnerGap is how many of the ring's dots the tall spinner leaves
// unlit, as the title spinner does of its 6: one fewer while the head
// waits at a corner for the tail.
const tallSpinnerGap = 3

// SpinnerFrameCycle is a multiple of every title spinner's frame count, for
// a frame counter that wraps without jumping any of them.
const SpinnerFrameCycle = 140

// tallSpinners holds the tall spinner's frames by cell count.
var tallSpinners sync.Map

// TallSpinnerFrames returns the title spinner cells braille cells tall: a
// trail going clockwise round the edge of the stacked cells, top cell first.
// As in the title spinner, the head turns each corner a frame before the
// tail follows.
func TallSpinnerFrames(cells int) [][]string {
	if f, ok := tallSpinners.Load(cells); ok {
		return f.([][]string)
	}
	f, _ := tallSpinners.LoadOrStore(cells, tallSpinnerFrames(cells))
	return f.([][]string)
}

func tallSpinnerFrames(cells int) [][]string {
	// Braille dot bits by column and row within a cell.
	bits := [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}
	type dot struct{ x, y int }
	h := cells * 4
	ring := []dot{{0, 0}, {1, 0}}
	for y := 1; y < h; y++ {
		ring = append(ring, dot{1, y})
	}
	ring = append(ring, dot{0, h - 1})
	for y := h - 2; y > 0; y-- {
		ring = append(ring, dot{0, y})
	}
	trail := len(ring) - tallSpinnerGap
	frame := func(head, n int) []string {
		lit := make([]rune, cells)
		for i := range n {
			d := ring[(head-i+len(ring))%len(ring)]
			lit[d.y/4] |= bits[d.x][d.y%4]
		}
		f := make([]string, cells)
		for c, l := range lit {
			f[c] = string(0x2800 + l)
		}
		return f
	}
	var frames [][]string
	for head, d := range ring {
		// The top and bottom rows' dots are the corners: two dots wide.
		if d.y == 0 || d.y == h-1 {
			frames = append(frames, frame(head, trail+1))
		}
		frames = append(frames, frame(head, trail))
	}
	return frames
}

// TallTitleSpinnerFrames returns the cells-tall title spinner's left
// (clockwise) and right columns, top cell first. The right is the left
// mirrored, so the two trails move together.
func TallTitleSpinnerFrames(frame, cells int) (left, right []string) {
	frames := TallSpinnerFrames(cells)
	left = frames[frame%len(frames)]
	right = make([]string, len(left))
	for i, c := range left {
		right[i] = mirrorBraille(c)
	}
	return left, right
}

// mirrorBraille returns braille cell c flipped left to right.
func mirrorBraille(c string) string {
	r := []rune(c)
	if len(r) != 1 || r[0] < 0x2800 || r[0] > 0x28FF {
		return c
	}
	d := r[0] - 0x2800
	// Each row's left dot bit and its right dot bit.
	pairs := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	var m rune
	for _, p := range pairs {
		if d&p[0] != 0 {
			m |= p[1]
		}
		if d&p[1] != 0 {
			m |= p[0]
		}
	}
	return string(0x2800 + m)
}

// AdvanceTitleSpinnerFrame returns the next spinner frame index and whether
// enough time has elapsed to advance, given the current frame, last-advance
// timestamp, current time, and whether line-drawing characters are enabled.
// Callers gate this on their own "is a spinner active" condition; this only
// computes the shared cadence/frame-set math for title-style spinners
// (MenuModel, TabbedVarsEditorModel, PanelModel).
func AdvanceTitleSpinnerFrame(frame int, lastSpinner, now time.Time, lineCharacters bool) (newFrame int, newLastSpinner time.Time, advanced bool) {
	if !SpinnerEnabled() {
		return frame, lastSpinner, false
	}
	fps := time.Duration(SpinnerSpeed()) * time.Millisecond
	if fps <= 0 || now.Sub(lastSpinner) < fps {
		return frame, lastSpinner, false
	}
	frames := SpinnerFramesTitleUnicode
	if !lineCharacters {
		frames = SpinnerFramesTitleASCII
	}
	return (frame + 1) % len(frames), now, true
}

// spinnerFrames returns the correct frame set based on config.
func spinnerFrames() []string {
	if LineCharacters() {
		return SpinnerFramesUnicode
	}
	return SpinnerFramesASCII
}

// LockTerminal acquires the terminal write lock. The caller must write to
// stderr and then call UnlockTerminal. This prevents the spinner goroutine
// from interleaving with log output.
func LockTerminal() {
	termMu.Lock()
}

// UnlockTerminal releases the terminal write lock.
func UnlockTerminal() {
	termMu.Unlock()
}

// PauseSpinner stops the spinner from drawing and clears the current line.
// Call before writing output or prompting for input. Resume with ResumeSpinner.
func PauseSpinner() {
	termMu.Lock()
	defer termMu.Unlock()
	activeSpinner.mu.Lock()
	defer activeSpinner.mu.Unlock()
	activeSpinner.paused = true
	if activeSpinner.visible {
		fmt.Fprintf(os.Stderr, "\r\033[K\033[?25h") // clear line and restore cursor
		activeSpinner.visible = false
	}
}

// ResumeSpinner re-enables spinner drawing after a PauseSpinner call.
func ResumeSpinner() {
	activeSpinner.mu.Lock()
	defer activeSpinner.mu.Unlock()
	activeSpinner.paused = false
}

// RestoreCursor unconditionally shows the terminal cursor. Call on exit or
// signal to ensure the cursor is never left hidden.
func RestoreCursor() {
	fmt.Fprintf(os.Stderr, "\033[?25h")
}

// ClearSpinnerLine erases the spinner character from the current line if one
// is visible. Must be called while holding termMu (via LockTerminal).
func ClearSpinnerLine() {
	activeSpinner.mu.Lock()
	defer activeSpinner.mu.Unlock()
	if activeSpinner.visible {
		fmt.Fprintf(os.Stderr, "\r\033[K\033[?25h") // clear line and restore cursor
		activeSpinner.visible = false
	}
}

// Println renders semantic/direct tags in a and prints the line, routing to the active
// viewport when present and otherwise writing to the terminal around the spinner. This is
// the app-level I/O wrapper over the styling engine (semstyle owns the rendering).
func Println(a ...any) {
	msg := ForTerminal(semstyle.ToANSI(fmt.Sprint(a...)))
	if GlobalViewport != nil && GlobalViewport.active {
		GlobalViewport.Append(msg)
		return
	}
	LockTerminal()
	ClearSpinnerLine()
	fmt.Println(msg)
	ShowSpinnerFrame()
	UnlockTerminal()
}

// ShowSpinnerFrame draws the current spinner frame. Must be called while
// holding termMu (via LockTerminal), after the log line has been written.
func ShowSpinnerFrame() {
	if !isTTYGlobal || TUIMode || IsTUIEnabled() || !SpinnerEnabled() {
		return
	}
	activeSpinner.mu.Lock()
	defer activeSpinner.mu.Unlock()
	if !activeSpinner.active || activeSpinner.paused {
		return
	}
	frames := spinnerFrames()
	fmt.Fprintf(os.Stderr, "\033[?25l\r%s", cliSpinnerStyle.Render(frames[activeSpinner.frame%len(frames)]))
	activeSpinner.visible = true
	activeSpinner.frame++
}

// spinnerSafeWriter wraps an io.Writer so each Write clears the spinner
// frame first and redraws it after, the same clear/write/show sequence
// Println already uses -- for callers that stream raw, line-unaware output
// (e.g. a piped docker logs stream) directly to stdout/stderr alongside an
// active spinner, where interleaved writes would otherwise garble the line.
type spinnerSafeWriter struct {
	w io.Writer
}

func (s spinnerSafeWriter) Write(p []byte) (int, error) {
	LockTerminal()
	ClearSpinnerLine()
	n, err := s.w.Write(p)
	ShowSpinnerFrame()
	UnlockTerminal()
	return n, err
}

// SpinnerSafeWriter returns an io.Writer wrapping w so its writes never
// interleave with the CLI spinner's frame redraws. Safe to use even when no
// spinner is currently active (ClearSpinnerLine/ShowSpinnerFrame are no-ops
// in that case).
func SpinnerSafeWriter(w io.Writer) io.Writer {
	return spinnerSafeWriter{w: w}
}

// StartSpinner marks the spinner as active and starts the background tick.
// When the viewport is active the spinner renders inside the viewport's
// reserved region (bottom row) using the same spinnerLine pattern as streamvp.
// Otherwise it writes directly to stderr on the current line.
// Returns a stop function that clears the spinner.
func StartSpinner() func() {
	if !isTTYGlobal || TUIMode || IsTUIEnabled() || !SpinnerEnabled() {
		return func() {}
	}

	activeSpinner.mu.Lock()
	activeSpinner.active = true
	activeSpinner.frame = 0
	activeSpinner.paused = false
	activeSpinner.visible = false
	activeSpinner.mu.Unlock()

	fps := cliSpinnerFPS
	if ms := SpinnerSpeed(); ms > 0 {
		fps = time.Duration(ms) * time.Millisecond
	}

	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(fps):
				activeSpinner.mu.Lock()
				if !activeSpinner.active || activeSpinner.paused {
					activeSpinner.mu.Unlock()
					continue
				}
				frames := spinnerFrames()
				frame := cliSpinnerStyle.Render(frames[activeSpinner.frame%len(frames)])
				activeSpinner.frame++
				activeSpinner.mu.Unlock()

				if vp := GlobalViewport; vp != nil && vp.IsActive() {
					vp.SetSpinnerLine(frame)
				} else if !TUIMode && !IsTUIEnabled() {
					termMu.Lock()
					fmt.Fprintf(os.Stderr, "\033[?25l\r%s", frame)
					activeSpinner.mu.Lock()
					activeSpinner.visible = true
					activeSpinner.mu.Unlock()
					termMu.Unlock()
				}
			}
		}
	}()

	return func() {
		close(done)
		activeSpinner.mu.Lock()
		activeSpinner.active = false
		activeSpinner.visible = false
		activeSpinner.paused = false
		activeSpinner.mu.Unlock()

		if vp := GlobalViewport; vp != nil && vp.IsActive() {
			vp.ClearSpinnerLine()
		} else if !TUIMode {
			termMu.Lock()
			fmt.Fprintf(os.Stderr, "\r\033[K\033[?25h") // clear line and restore cursor
			termMu.Unlock()
		}
	}
}
